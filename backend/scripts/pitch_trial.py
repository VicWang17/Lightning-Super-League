"""Launch a local, no-settlement trial from a real lineup. Never write to the world."""
import argparse
import asyncio
from datetime import timedelta
import json
import os
from pathlib import Path
import re
import time
from uuid import uuid4

import httpx
from sqlalchemy import select, text

from app.core.cache import cache_redis
from app.dependencies import AsyncSessionLocal, engine
from app.models.season import Fixture, FixtureStatus
from app.services.game_clock_state import GameClockStateService
from app.services.match_engine_client import MatchEngineClient
from scripts.sandbox_support import require_local


def spec(payload):
    def side(team):
        players = team["players"] + team["bench"]
        numbers = {p["number"] for p in players}
        if len(numbers) != len(players) or any(not 1 <= x <= 99 for x in numbers):
            raise ValueError(f"{team['name']} 的参赛球员缺少有效且唯一的号码")
        return {k: team[k] for k in ("team_id", "name", "formation_id", "players", "bench", "tactics")}

    # The old Python client uses all unsigned 64 bits, the trial engine
    # accepts a signed int64. Preserve all bits including the sign bit.
    seed = payload["seed"]
    return dict(match_id=payload["match_id"], seed=seed if seed < 2**63 else seed-2**64,
                requires_winner=payload["requires_winner"], home_team=side(payload["home_team"]),
                away_team=side(payload["away_team"]))


async def lineups(args):
    async with AsyncSessionLocal() as db:
        await db.execute(text("SET TRANSACTION READ ONLY"))
        fixture = await db.get(Fixture, args.fixture)
        if fixture is None or fixture.status != FixtureStatus.SCHEDULED:
            raise ValueError("请选择一场尚未结算的比赛")
        now = await GameClockStateService(db).now()
        if not fixture.scheduled_at-timedelta(minutes=15) <= now <= fixture.scheduled_at:
            raise ValueError("请先把隔离世界推进到锁阵后的 15 分钟内")
        fixtures = [fixture]
        if args.round:
            fixtures = (await db.scalars(select(Fixture).where(
                Fixture.scheduled_at == fixture.scheduled_at,
                Fixture.status == FixtureStatus.SCHEDULED,
                Fixture.season_id == fixture.season_id,
            ).order_by(Fixture.id))).all()
        client = MatchEngineClient(read_only=True)
        out = []
        for f in fixtures:
            payload = await client._build_request(db, f)
            out.append(spec(payload))
        await db.rollback()
        return out


async def launch(args):
    require_local()
    if args.round and args.plans:
        raise ValueError("每场的预设必须独立指定")
    if args.delay < 0 or args.delay > 3600 or not 1 <= args.speed <= 600:
        raise ValueError("试赛倍率或准备时间错误")
    group = args.name or uuid4().hex[:12]
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_-]{0,42}", group):
        raise ValueError("试赛编号格式错误")
    sock = os.environ["LSL_PITCH_SOCKET"]
    if not Path(sock).is_socket():
        raise SystemExit("Run scripts/sandbox pitch in a separate terminal first.")
    async with httpx.AsyncClient(transport=httpx.AsyncHTTPTransport(uds=sock),
                                 base_url="http://pitch", timeout=10, trust_env=False) as local:
        (await local.get("/health")).raise_for_status()
        games = await lineups(args)
        if args.plans:
            games[0]["plans"] = json.loads(args.plans.read_text())
        delay = max(args.delay, 12 if args.round else 0)
        stamp = int(time.time() * 1000) + 1000 * delay if delay else 0
        root = f"http://127.0.0.1:{os.environ['FRONTEND_PORT']}/match/live"
        for i, game in enumerate(games):
            trial = f"{group}-{i+1:03}" if args.round else group
            body = dict(spec=game, speed=args.speed, start_ms=stamp)
            response = await local.post("/games/" + trial, json=body)
            if response.status_code != 201:
                raise SystemExit(f"{i}/{len(games)} started, {trial} failed ({response.status_code}) {response.text}")
            print(json.dumps({**response.json(), "world": os.environ["LSL_WORLD"], "fixture": game["match_id"],
                              "url": f"{root}?id={game['match_id']}&trial={trial}"}), flush=True)


async def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fixture", required=True)
    parser.add_argument("--speed", type=int, default=1)
    parser.add_argument("--name")
    parser.add_argument("--round", action="store_true", help="本轮同时开球的所有比赛")
    parser.add_argument("--delay", type=int, default=0, help="启动准备秒数，全轮至少 12 秒")
    parser.add_argument("--plans", type=Path, help="两队各一组条件计划的 JSON 数组")
    try:
        await launch(parser.parse_args())
    finally:
        await cache_redis.aclose()
        await engine.dispose()


if __name__ == "__main__":
    asyncio.run(main())
