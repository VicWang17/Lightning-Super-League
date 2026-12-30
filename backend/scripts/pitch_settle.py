"""Verify a finished round and post it once to a NEW isolated copy only.

Called by scripts/check-pitch-world. No HTTP endpoint and no simulation
fallback. An interrupted or rejected run leaves its clone for inspection.
"""
import argparse
import asyncio
from datetime import timedelta
import json
import os
from pathlib import Path
import re
import tempfile
from types import SimpleNamespace

from sqlalchemy import select, func

from app.core.cache import cache_redis
from app.dependencies import AsyncSessionLocal, engine
from app.models.match_result import MatchResult
from app.models.season import Fixture, FixtureStatus
from app.services.game_clock_state import GameClockStateService
from app.services.match_engine_client import MatchEngineClient
from app.services.match_simulator import MatchSimulator
from scripts.pitch_trial import spec
from scripts.sandbox_support import require_local
from scripts.world_runner import operate


def report_line(line):
    # MySQL JSON does not round-trip every 17-digit double through text.
    # Set the export precision before posting, never round the SQL result.
    # Tick counters, amounts, IDs and all discrete statistics are untouched.
    return json.loads(line, parse_float=lambda x: float(format(float(x), ".12g")))


class FinalRound:
    def __init__(self, binary, directory, group, stream):
        self.binary = binary
        self.directory = directory
        self.group = group
        self.stream = stream
        self.ids = []

    async def results(self, db, fixtures):
        if self.ids or not fixtures:
            raise ValueError("每次只允许验收同一开球时间的一轮比赛")
        client = MatchEngineClient(read_only=True)
        setup = {}
        inputs = bytearray()
        for fixture in fixtures:
            payload = await client._build_request(db, fixture)
            self.ids.append(fixture.id)
            setup[fixture.id] = client._match_setup_summary(payload)
            inputs.extend(json.dumps(spec(payload), ensure_ascii=False, allow_nan=False).encode() + b"\n")
        process = await asyncio.create_subprocess_exec(
            self.binary, "--dir", self.directory, "--group", self.group,
            stdin=asyncio.subprocess.PIPE, stdout=self.stream, stderr=asyncio.subprocess.PIPE)
        try:
            _, errors = await process.communicate(inputs)
        except BaseException:
            if process.returncode is None:
                process.kill()
                await process.wait()
            raise
        if process.returncode:
            raise ValueError(errors.decode().strip() or "终场记录转换失败")
        # Only after the entire group passed the Go validator can the caller
        # begin to consume any rows. Reading one fixture at a time bounds RSS.
        self.stream.seek(0)

        def read():
            for fixture, line in zip(fixtures, self.stream, strict=True):
                raw = report_line(line)
                if raw["match_id"] != fixture.id or raw["simulation"] not in ("pitch/2", "pitch/3", "pitch/4", "pitch/5", "pitch/6", "pitch/7", "pitch/8", "pitch/9", "pitch/10", "pitch/11", "pitch/12", "pitch/13", "pitch/14", "pitch/15", "pitch/16", "pitch/17", "pitch/18", "pitch/19", "pitch/20", "pitch/21"):
                    raise ValueError("比赛身份或模拟版本不符")
                raw["match_setup"] = setup[fixture.id]
                yield MatchSimulator.from_engine_result(fixture, raw)
        return read()

    async def verify(self):
        if not self.ids:
            raise ValueError("未消费比赛日")
        self.stream.seek(0)
        async with AsyncSessionLocal() as db:
            for fid, line in zip(self.ids, self.stream, strict=True):
                expected = report_line(line)
                fixture = await db.get(Fixture, fid)
                row = await db.scalar(select(MatchResult).filter_by(fixture_id=fid))
                if not (row and fixture.status == FixtureStatus.FINISHED and
                        fixture.home_score == row.home_score == expected["score"]["home"] and
                        fixture.away_score == row.away_score == expected["score"]["away"] and
                        (row.winner_team_id or "") == expected.get("winner_team_id", "") and
                        row.events == expected["events"] and row.match_stats == expected["stats"] and
                        row.player_stats == expected["player_stats"] and
                        row.raw_result["input_digest"] == expected["input_digest"]):
                    fields = {"events": row.events, "stats": row.match_stats,
                              "player_stats": row.player_stats} if row else {}
                    failures = [key for key, value in fields.items() if value != expected[key]]
                    raise ValueError(f"赛果落库不一致 {fid} {failures}")
                db.expunge_all()
        print(f"已逐场核对 {len(self.ids)} 份赛果、完整事件、球队与个人统计", flush=True)


async def main(args):
    require_local()
    if not re.fullmatch(r"check_[a-z0-9_]+", os.environ["LSL_WORLD"]):
        raise SystemExit("请使用 scripts/check-pitch-world 创建空白副本")
    try:
        async with AsyncSessionLocal() as db:
            now = await GameClockStateService(db).now()
            start = await db.scalar(select(func.min(Fixture.scheduled_at)).where(
                Fixture.status == FixtureStatus.SCHEDULED))
            if not start or not start - timedelta(minutes=15) <= now <= start:
                raise ValueError("需要锁阵后、开赛前的存档")
        with tempfile.TemporaryFile() as stream:
            source = FinalRound(args.binary, args.directory, args.group, stream)
            options = SimpleNamespace(action="advance", until=start, seasons=None, events=None, out=args.out)
            await operate(options, source=source)
            await source.verify()
    finally:
        await cache_redis.aclose()
        await engine.dispose()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("binary", "directory", "out"):
        parser.add_argument("--"+key, type=Path, required=True)
    parser.add_argument("--group", required=True)
    asyncio.run(main(parser.parse_args()))
