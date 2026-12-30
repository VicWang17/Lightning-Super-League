"""Read-only benchmark on the independently restored 2027-01-25 test copy."""
import asyncio
import hashlib
import json
import os
import time

from sqlalchemy import bindparam, text

from app.dependencies import AsyncSessionLocal, engine
from scripts.sandbox_support import require_local


async def measure(db, sql, sid, ids):
    def statement(prefix=""):
        return text(prefix + sql).bindparams(bindparam("ids", expanding=True))

    params = {"sid": sid, "ids": ids}
    plan = (await db.execute(statement("EXPLAIN "), params)).mappings().first()
    start = time.perf_counter()
    rows = (await db.execute(statement(), params)).all()
    elapsed = time.perf_counter() - start
    return {
        "key": plan["key"], "estimate": plan["rows"], "extra": plan["Extra"],
        "seconds": round(elapsed, 4), "rows": len(rows),
        "sha256": hashlib.sha256(json.dumps(sorted(tuple(r) for r in rows)).encode()).hexdigest(),
    }


async def main():
    require_local()
    if os.environ.get("LSL_WORLD") != "replay28":
        raise SystemExit("Use the isolated replay28 copy")
    try:
        async with AsyncSessionLocal() as db:
            await db.execute(text("SET TRANSACTION READ ONLY"))
            sid = await db.scalar(text("SELECT id FROM seasons WHERE season_number=1"))
            teams = list(await db.scalars(text("SELECT id FROM teams ORDER BY id")))
            players = list(await db.scalars(text("SELECT id FROM players WHERE team_id IS NOT NULL "
                                                 "AND status='ACTIVE' ORDER BY id")))
            result = {
                "clubs": len(teams), "players": len(players),
                "rev": await db.scalar(text("SELECT version_num FROM alembic_version")),
                "attendance": await measure(db, """
                    SELECT player_id,training_item_id FROM training_results
                    WHERE season_id=:sid AND season_day=16 AND team_id IN :ids
                    """, sid, teams),
                "weekly": await measure(db, """
                    SELECT player_id,training_item_id,COUNT(*) FROM training_results
                    WHERE season_id=:sid AND season_day>=9 AND season_day<16
                    AND plan_id IS NOT NULL AND player_id IN :ids
                    GROUP BY player_id,training_item_id
                    """, sid, players),
            }
            print(json.dumps(result))
    finally:
        await engine.dispose()


if __name__ == "__main__":
    asyncio.run(main())
