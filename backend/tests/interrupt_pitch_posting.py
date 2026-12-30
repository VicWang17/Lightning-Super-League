"""Local fault-injection child only. Never imported by the service.

Run inside a check_fault… sandbox freshly restored at kickoff lock.
An exit status of 86 means InnoDB must now roll back the uncommitted day.
"""
import asyncio
import os
from pathlib import Path
import re
from types import SimpleNamespace

from sqlalchemy import text

from app.dependencies import AsyncSessionLocal
from scripts import pitch_settle


async def interrupt():
    pitch_settle.require_local()
    world = os.getenv("LSL_WORLD", "")
    if not re.fullmatch("check_fault[a-z0-9_]+", world):
        raise SystemExit("Use a new check_fault sandbox")
    async with AsyncSessionLocal() as session:
        if await session.scalar(text("SELECT COUNT(*) FROM match_results")):
            raise SystemExit("Requires an empty opening-round archive")
    apply = pitch_settle.MatchSimulator.apply_result
    calls = 0

    async def apply_then_stop(fixture, result, db):
        nonlocal calls
        await apply(fixture, result, db)
        calls += 1
        if calls == 64:
            await db.flush()
            n = await db.scalar(text("SELECT COUNT(*) FROM match_results"))
            if n != calls:
                raise RuntimeError(f"Unexpected number of results {n}")
            print(f"Uncommitted results visible in worker: {n}. Interrupting child.", flush=True)
            os._exit(86)

    pitch_settle.MatchSimulator.apply_result = staticmethod(apply_then_stop)
    await pitch_settle.main(SimpleNamespace(binary=Path(os.environ["CHECK_REPORT"]),
                            directory=Path(os.environ["CHECK_ROUND"]), group=os.environ["CHECK_GROUP"],
                            out=Path(os.environ["CHECK_OUT"])))
    raise RuntimeError("Fault did not trigger")


if __name__ == "__main__":
    asyncio.run(interrupt())
