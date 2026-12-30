"""Run the real web/API flow in a disposable, migrated sandbox."""
import asyncio
import os
import random
import socket
from datetime import datetime
from decimal import Decimal
from pathlib import Path

import uvicorn
from sqlalchemy import func, select

from app.dependencies import AsyncSessionLocal, engine
from app.main import app
from app.models import (
    ContractType, FreeAgentListing, FreeAgentOrigin, League, LeagueSystem,
    ListingStatus, Player, Season, SeasonStatus, Team, TeamFinance, User, UserStatus,
)
from app.models.finance import FinanceTransaction, TeamSeasonFinance
from app.models.player_contract import ContractStatus, PlayerContract
from app.models.transfer import TransferRecord
from app.services.player_generator import PlayerGenerator
from scripts.init_system import hash_password, init_players


async def prepare():
    random.seed(1222)
    async with AsyncSessionLocal() as db:
        if await db.scalar(select(User.id).limit(1)):
            raise RuntimeError("Expected a fresh browser test database")
        user = User(username="manager", email="manager@example.com", is_verified=True,
                    nickname="闪电杰尼", status=UserStatus.ACTIVE, hashed_password=hash_password("browser-test"))
        system = LeagueSystem(name="东部", code="EAST")
        season = Season(season_number=1, start_date=datetime.utcnow(), status=SeasonStatus.ONGOING)
        db.add_all([user, system, season])
        await db.flush()
        league = League(system_id=system.id, level=1, name="超级联赛")
        db.add(league)
        await db.flush()
        team = Team(name="闪电杰尼", user_id=user.id, current_league_id=league.id, current_season_id=season.id)
        db.add(team)
        await db.flush()
        db.add(TeamFinance(team_id=team.id, balance=Decimal(13000)))
        db.add(TeamSeasonFinance(team_id=team.id, season_id=season.id, wage_cap=Decimal(3000000)))
        await init_players(db, [team])
        generator = PlayerGenerator()
        for name, fee in (("林远", 4000), ("陈星", 3000)):
            player = generator.generate_player(team)
            player.name = name
            player.team_id = player.release_clause = player.contract_end_season = None
            player.contract_type = ContractType.FREE
            player.wage = Decimal(0)
            db.add(FreeAgentListing(player=player, season_id=season.id, listed_at_day=1,
                                    origin=FreeAgentOrigin.CONTRACT_EXPIRED,
                                    signing_fee=Decimal(fee), recommended_wage=Decimal(30000)))
        await db.commit()
        return team.id


async def main():
    if not os.getenv("TEST_DATABASE_URL") or os.environ["DATABASE_URL"] != os.environ["TEST_DATABASE_URL"]:
        raise RuntimeError("Use scripts/sandbox browser")
    team_id = await prepare()
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        url = f"http://127.0.0.1:{sock.getsockname()[1]}/api/v1"
        server = uvicorn.Server(uvicorn.Config(app, log_level="warning"))
        task = asyncio.create_task(server.serve(sockets=[sock]))
        try:
            while not server.started:
                if task.done():
                    await task
                    raise RuntimeError("API failed to start")
                await asyncio.sleep(0.05)
            browser = await asyncio.create_subprocess_exec(
                "node", "tests/market.mjs", cwd=Path(__file__).resolve().parents[2] / "frontend",
                env={**os.environ, "VITE_API_URL": url},
            )
            if await browser.wait():
                raise AssertionError("Browser verification failed")
            async with AsyncSessionLocal() as db:
                assert await db.scalar(select(TeamFinance.balance)) == 10000
                assert (await db.scalars(select(FinanceTransaction.amount))).one() == 3000
                assert (await db.scalars(select(TransferRecord.amount))).one() == 3000
                assert await db.scalar(select(func.count()).select_from(PlayerContract).where(
                    PlayerContract.status == ContractStatus.ACTIVE, PlayerContract.team_id == team_id
                )) == 16
                rows = await db.execute(select(Player.name, Player.team_id, FreeAgentListing.status)
                                        .join(FreeAgentListing, Player.id == FreeAgentListing.player_id))
                assert set(rows) == {("陈星", team_id, ListingStatus.SIGNED), ("林远", None, ListingStatus.ACTIVE)}
                print("Browser and database verified: roster 15 -> 16, balance 13000 -> 10000, one fee.")
        finally:
            server.should_exit = True
            await task


if __name__ == "__main__":
    asyncio.run(main())
