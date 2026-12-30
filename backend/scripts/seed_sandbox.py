"""Build a local development world once. Never drop or reset an existing save."""
import argparse
import asyncio
from datetime import datetime

from alembic import command
from alembic.config import Config
from sqlalchemy import select, text
from app.services.game_clock_state import GameClockStateService
from scripts.sandbox_support import deterministic, require_local, use_calendar

from app.dependencies import engine
from app.models import LeagueSystem, Season, Team, User
from scripts import init_season, init_system


async def seed(args) -> None:
    use_calendar(args.calendar)
    try:
        async with init_system.AsyncSessionLocal() as db:
            for model in (LeagueSystem, User, Team, Season):
                if await db.scalar(select(model.id).limit(1)) is not None:
                    raise SystemExit("Sandbox already contains game data. Resume it without seed.")
            from scripts.sandbox_storage import compress_tables
            await compress_tables(db)
            await db.execute(text("CREATE TABLE sandbox_run (seed BIGINT NOT NULL, "
                                  "calendar VARCHAR(16) NOT NULL, all_ai BOOLEAN NOT NULL)"))
            await db.execute(text("INSERT INTO sandbox_run VALUES (:seed,:calendar,:all_ai)"),
                             dict(seed=args.seed, calendar=args.calendar, all_ai=args.all_ai))
            await GameClockStateService(db).freeze_at(args.start)
            systems = await init_system.init_league_systems(db)
            leagues = await init_system.init_leagues(db, systems)
            await init_system.init_wage_configs()
            _, teams = await init_system.init_teams_and_users(db, leagues, all_ai=args.all_ai)
            await init_system.init_players(db, teams)
        season = await init_season.init_season(args.start)
        if not season:
            raise RuntimeError("Season creation failed")
        print(f"Sandbox initialized with seed {args.seed}, season {season.id}")
    finally:
        await engine.dispose()
        await init_system.engine.dispose()
        await init_season.engine.dispose()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--seed", type=int, default=1222)
    parser.add_argument("--calendar", choices=["current", "draft28"], default="current")
    parser.add_argument("--start", type=lambda date: datetime.strptime(date, "%Y-%m-%d"),
                        default="2026-12-28")
    parser.add_argument("--all-ai", action="store_true")
    args = parser.parse_args()
    require_local()
    command.upgrade(Config("alembic.ini"), "head")
    with deterministic(args.seed, "opening"):
        asyncio.run(seed(args))
