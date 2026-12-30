"""Contract between final scorecards, the season database, and manager actions."""
from decimal import Decimal
from types import SimpleNamespace

import httpx
import pytest
from fastapi import FastAPI
from sqlalchemy import select

from app.dependencies import get_current_user, get_db
from app.models.player_season_stats import PlayerSeasonStats
from app.models.season import FixtureStatus
from app.models.team import TeamFinance
from app.models.finance import TransactionDirection, TransactionSourceType
from app.routers import players, transfers, youth_academy
from app.services.finance_service import FinanceService
from app.services.match_simulator import MatchSimulator, MatchResult
from test_transfer_market import transfer_setup  # noqa: F401
from test_live_matches import game  # noqa: F401

pytestmark = pytest.mark.asyncio


async def test_actual_minutes_and_counters(db, game, transfer_setup):
    keeper = transfer_setup["players_a"][-1]
    line = dict(team="home", player_id=keeper.id, position="GK", minutes_played=15,
                conceded_on_pitch=0, passes=100, pass_accuracy=1, passes_succ=1,
                headers=1, headers_succ=1, tackles=2, tackles_succ=2,
                dribbles=1, dribbles_succ=1, crosses=3, crosses_succ=1)
    result = MatchResult(fixture_id=game.id, home_score=0, away_score=2, player_stats=[line])
    await MatchSimulator._update_player_stats_from_engine(game, result, db)
    db.expire_all()
    stats = (await db.scalars(select(PlayerSeasonStats))).one()
    assert (stats.minutes_played, stats.clean_sheets, stats.passes_succ, stats.headers_succ,
            stats.tackles_succ, stats.dribbles_succ, stats.crosses_succ) == (15, 1, 1, 1, 2, 1, 1)


async def test_result_identity_and_once(game):
    other = MatchResult(fixture_id="other", home_score=1, away_score=0)
    with pytest.raises(ValueError):
        await MatchSimulator.apply_result(game, other)
    assert game.status == FixtureStatus.SCHEDULED
    result = MatchResult(fixture_id=game.id, home_score=2, away_score=1)
    await MatchSimulator.apply_result(game, result)
    assert game.status == FixtureStatus.FINISHED
    with pytest.raises(ValueError):
        await MatchSimulator.apply_result(game, result)
    with pytest.raises(ValueError):
        MatchSimulator.from_engine_result(game, {"match_id": "other", "score": {"home": 1, "away": 2}})


async def test_actor_cannot_spend_other_clubs_money(db, transfer_setup):
    app = FastAPI()
    for mod in (players, transfers, youth_academy):
        app.include_router(mod.router)
    app.dependency_overrides[get_db] = lambda: db
    a, b = transfer_setup["team_a"], transfer_setup["team_b"]
    pid = transfer_setup["players_a"][0].id
    requests = [
        ("/transfers/offers", dict(player_id=pid, buyer_team_id=a.id, amount=10000)),
        (f"/transfers/players/{pid}/list", dict(team_id=a.id, list_price=50000)),
        (f"/transfers/listings/fake/cancel?team_id={a.id}", None),
        (f"/transfers/offers/fake/accept?actor_team_id={a.id}", None),
        (f"/transfers/offers/fake/reject?actor_team_id={a.id}", None),
        (f"/transfers/players/{pid}/release?team_id={a.id}", None),
        (f"/players/{pid}/contract/release?team_id={a.id}", None),
        (f"/players/{pid}/contract/renew", dict(team_id=a.id, contract_type="NORMAL", years=1, wage=10000, squad_role="rotation")),
        (f"/players/{pid}/contract/sign", dict(team_id=a.id, contract_type="NORMAL", years=1, wage=10000, squad_role="rotation")),
        ("/youth/academy/fake/sign", dict(team_id=a.id, years=1, wage=10000)),
    ]
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://test") as web:
        for expected in [401, 403]:
            if expected == 403:
                app.dependency_overrides[get_current_user] = lambda: SimpleNamespace(id=b.user_id)
            for path, body in requests:
                response = await web.post(path, json=body)
                assert response.status_code == expected, (path, response.text)
        assert (await web.post("/transfers/admin/ai-scan")).status_code == 403
        app.dependency_overrides[get_current_user] = lambda: SimpleNamespace(id=a.user_id)
        assert (await web.post(requests[-2][0], json=requests[-2][1])).status_code == 409
        assert (await web.post(f"/transfers/players/{pid}/release/preview?team_id={a.id}")).status_code == 200


async def test_ledger_replay_and_conflicting_amount(db, transfer_setup):
    a = transfer_setup["team_a"]
    svc = FinanceService(db)
    args = (a.id, transfer_setup["season"].id, TransactionSourceType.MATCH_BONUS, TransactionDirection.INCOME)
    balance = await db.scalar(select(TeamFinance.balance).where(TeamFinance.team_id == a.id))
    first = await svc.apply_transaction(*args, Decimal(10), "比赛奖金", idempotency_key="first")
    again = await svc.apply_transaction(*args, Decimal(10), "比赛奖金", idempotency_key="first")
    assert first.id == again.id
    with pytest.raises(ValueError):
        await svc.apply_transaction(*args, Decimal(12), "比赛奖金", idempotency_key="first")
    assert await db.scalar(select(TeamFinance.balance).where(TeamFinance.team_id == a.id)) == balance + Decimal(10)


async def test_closed_season_retry_never_reenters_roster(db, transfer_setup, monkeypatch):
    from app.models.season import Season, SeasonStatus
    from app.services.ai_team_management_service import AITeamManagementService
    from app.services.season_service import SeasonService

    current = transfer_setup["season"]
    current.status = SeasonStatus.FINISHED
    successor = Season(season_number=current.season_number+1, zone_id=current.zone_id,
                       status=SeasonStatus.ONGOING, start_date=current.start_date)
    db.add(successor)
    await db.flush()

    async def must_not_run(*args, **kwargs):
        pytest.fail("重复进入赛季结算")

    monkeypatch.setattr(AITeamManagementService, "run_season_end_roster_decisions", must_not_run)
    answer = await SeasonService(db)._handle_season_end(SimpleNamespace(payload={"season_id": current.id}))
    assert answer["already_finished"] and answer["next_season_id"] == successor.id


async def test_concurrent_postings_against_stale_balance(db_engine):
    """Two distinct transactions start from the same read view in real InnoDB."""
    import asyncio
    import uuid
    from datetime import datetime
    from sqlalchemy import delete
    from sqlalchemy.ext.asyncio import async_sessionmaker
    from app.models.finance import FinanceTransaction, TeamSeasonFinance
    from app.models.season import Season, SeasonStatus
    from app.models.team import Team
    from app.models.user import User
    if db_engine.dialect.name != "mysql":
        pytest.skip("requires scripts/sandbox test with independent InnoDB connections")
    session = async_sessionmaker(db_engine, expire_on_commit=False)
    key = uuid.uuid4().hex[:12]
    async with session.begin() as setup:
        owner = User(username=key, email=key+"@example.com", hashed_password="unused")
        season = Season(season_number=1, zone_id=int(key[:7],16), status=SeasonStatus.PENDING,
                        start_date=datetime(2026,12,28))
        setup.add_all([owner, season])
        await setup.flush()
        club = Team(user_id=owner.id, name="Ledger"+key)
        setup.add(club)
        await setup.flush()
        setup.add(TeamFinance(team_id=club.id, balance=Decimal(100)))
    try:
        barrier = asyncio.Barrier(3)
        async def post(receipt):
            async with session.begin() as tx:
                cached = await tx.scalar(select(TeamFinance).filter_by(team_id=club.id))
                assert cached.balance == 100
                await asyncio.wait_for(barrier.wait(), timeout=15)
                result = await FinanceService(tx).apply_transaction(
                    club.id, season.id, TransactionSourceType.MATCH_BONUS, TransactionDirection.INCOME,
                    Decimal(10), "比赛奖金", idempotency_key=receipt)
                return result.id
        ids = await asyncio.gather(post("a"), post("a"), post("b"))
        assert ids[0] == ids[1] != ids[2]
        async with session() as audit:
            assert (await audit.scalar(select(TeamFinance).filter_by(team_id=club.id))).balance == 120
            lines = (await audit.scalars(select(FinanceTransaction).filter_by(team_id=club.id))).all()
            assert sorted(row.balance_after for row in lines) == [110,120]
            totals = await audit.scalar(select(TeamSeasonFinance).filter_by(team_id=club.id))
            assert totals.current_balance == 120 and totals.opening_balance == 100
    finally:
        async with session.begin() as tx:
            for model in (FinanceTransaction,TeamSeasonFinance,TeamFinance):
                await tx.execute(delete(model).filter_by(team_id=club.id))
            for obj in (club, season, owner):
                await tx.execute(delete(type(obj)).filter_by(id=obj.id))



async def test_legacy_sign_requires_real_listing_and_confirmed_price(db, transfer_setup):
    from test_contract_settlement import make_offer
    from app.models.free_agent_listing import ListingStatus
    player, finance, listing, req = await make_offer(db, transfer_setup, 13000)
    owner = transfer_setup["team_a"]
    app = FastAPI()
    app.include_router(players.router)
    app.dependency_overrides[get_db] = lambda: db
    app.dependency_overrides[get_current_user] = lambda: SimpleNamespace(id=owner.user_id)
    body = dict(team_id=owner.id, contract_type="NORMAL", years=2, wage=20000,
                squad_role="rotation", listing_id=listing.id, signing_fee=3000)
    path = f"/players/{player.id}/contract/sign"
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://test") as web:
        for change in ({"signing_fee": 0}, {"contract_type": "ROOKIE"}, {"listing_id": "wrong"}):
            assert (await web.post(path, json={**body, **change})).status_code == 409
            assert finance.balance == 13000 and listing.status == ListingStatus.ACTIVE
        response = await web.post(path, json=body)
        assert response.status_code == 200 and response.json()["data"]["player_id"] == player.id
        assert (await web.post(path, json=body)).status_code == 409
        assert listing.status == ListingStatus.SIGNED and player.team_id == owner.id
        assert finance.balance == 10000


async def test_recent_archives_are_paged_newest_first(db, game):
    from datetime import timedelta
    from app.models.season import Fixture
    from app.routers import matches
    app = FastAPI()
    app.include_router(matches.router)
    app.dependency_overrides[get_db] = lambda: db
    game.status = FixtureStatus.FINISHED
    later = Fixture(season_id=game.season_id, home_team_id=game.away_team_id, away_team_id=game.home_team_id,
                    scheduled_at=game.scheduled_at+timedelta(days=1), season_day=2, round_number=2,
                    fixture_type=game.fixture_type, league_id=game.league_id, status=FixtureStatus.FINISHED)
    db.add(later)
    await db.flush()
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://test") as web:
        for page, expected in enumerate([later, game, None], 1):
            response = await web.get("/matches/", params=dict(team_id=game.home_team_id,
                                     status="finished", page_size=1, page=page))
            assert response.status_code == 200
            data = response.json()["data"]
            assert data["total"] == data["total_pages"] == 2
            assert [row["id"] for row in data["items"]] == ([expected.id] if expected else [])
        assert (await web.get("/matches/?status=typo")).status_code == 422


async def test_academy_signing_cannot_cross_teams_or_assign_twice(db, transfer_setup, monkeypatch):
    from app.models import AcademyPlayerStatus, YouthAcademyPlayer, ContractType
    from app.models.player_contract import PlayerContract
    from app.services.player_generator import PlayerGenerator
    from app.services import contract_service, youth_academy_service
    owner, other = transfer_setup["team_a"], transfer_setup["team_b"]
    season = transfer_setup["season"]
    rookie = PlayerGenerator().generate_youth_player(owner, season_number=season.season_number)
    db.add(rookie)
    await db.flush()
    kid = YouthAcademyPlayer(player_id=rookie.id, team_id=owner.id, season_id=season.id,
                             joined_day=1, joined_season_number=season.season_number)
    db.add(kid)
    await db.flush()
    calls = []
    assign = contract_service.assign_squad_number
    async def count_assign(*args):
        calls.append(args[1].id)
        return await assign(*args)
    monkeypatch.setattr(contract_service, "assign_squad_number", count_assign)
    if hasattr(youth_academy_service, "assign_squad_number"):
        monkeypatch.setattr(youth_academy_service, "assign_squad_number", count_assign)
    app = FastAPI()
    app.include_router(youth_academy.router)
    app.dependency_overrides[get_db] = lambda: db
    path = f"/youth/academy/{kid.id}"
    body = dict(team_id=other.id, wage=20000, years=1, squad_role="youngster")
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://test") as web:
        app.dependency_overrides[get_current_user] = lambda: SimpleNamespace(id=other.user_id)
        assert (await web.post(path+"/release")).status_code == 403
        for url in ("/preview-signing", "/sign"):
            assert not (await web.post(path+url, json=body)).json()["success"]
        assert kid.status == AcademyPlayerStatus.IN_ACADEMY
        app.dependency_overrides[get_current_user] = lambda: SimpleNamespace(id=owner.user_id)
        body["team_id"] = owner.id
        for url in ("/preview-signing", "/sign"):
            assert (await web.post(path+url, json={**body, "wage": -10000})).status_code == 422
        preview = (await web.post(path+"/preview-signing", json=body)).json()
        assert preview["data"]["can_submit"] and preview["data"]["signing_fee"] == 0
        outcome = (await web.post(path+"/sign", json=body)).json()
        assert outcome["success"] and outcome["data"]["player_id"] == rookie.id
        assert not (await web.post(path+"/sign", json=body)).json()["success"]
    assert kid.status == AcademyPlayerStatus.SIGNED and rookie.team_id == owner.id
    contract = (await db.scalars(select(PlayerContract).filter_by(player_id=rookie.id))).one()
    assert contract.contract_type == ContractType.ROOKIE and contract.wage == 20000
    assert calls == [rookie.id] and rookie.squad_number is not None


async def test_academy_notification_failure_rolls_back_ownership(db, transfer_setup, monkeypatch):
    from app.models import AcademyPlayerStatus, YouthAcademyPlayer, SquadRole
    from app.models.player_contract import PlayerContract
    from app.services.player_generator import PlayerGenerator
    from app.services.contract_service import ContractService
    from app.services.notification_service import NotificationService

    owner, season = transfer_setup["team_a"], transfer_setup["season"]
    rookie = PlayerGenerator().generate_youth_player(owner, season_number=season.season_number)
    db.add(rookie)
    await db.flush()
    kid = YouthAcademyPlayer(player_id=rookie.id, team_id=owner.id, season_id=season.id,
                             joined_day=1, joined_season_number=season.season_number)
    db.add(kid)
    await db.flush()
    number, args = rookie.squad_number, (kid.id, owner.id, 1, Decimal(20000), SquadRole.YOUNGSTER)
    svc = ContractService(db)
    async def fail_notification(*args, **kwargs):
        raise ValueError("fault injected after signing")
    with monkeypatch.context() as mp:
        mp.setattr(NotificationService, "send_youth_signed", fail_notification)
        with pytest.raises(ValueError, match="fault injected"):
            await svc.sign_academy_player(*args)
    await db.commit()
    await db.refresh(rookie)
    await db.refresh(kid)
    assert kid.status == AcademyPlayerStatus.IN_ACADEMY and kid.signed_at_season is None
    assert rookie.team_id is None and rookie.squad_number == number
    assert not await db.scalar(select(PlayerContract).filter_by(player_id=rookie.id))
    contract = await svc.sign_academy_player(*args)
    assert contract.player_id == rookie.id and contract.team_id == rookie.team_id == owner.id
    assert kid.status == AcademyPlayerStatus.SIGNED


@pytest.mark.parametrize("mode", ["old_snapshot", "busy"])
async def test_single_entry_during_match_day(db_engine, mode):
    """Replay the race with a second InnoDB connection, not a stubbed match reader."""
    import uuid
    from datetime import datetime

    from fastapi import HTTPException
    from sqlalchemy import delete, text
    from sqlalchemy.ext.asyncio import async_sessionmaker

    from app.models.match_result import MatchResult as Archive
    from app.models.season import Fixture, FixtureType, Season, SeasonStatus
    from app.models.team import Team
    from app.models.user import User
    from app.routers.matches import simulate_match

    if db_engine.dialect.name != "mysql":
        pytest.skip("requires independent InnoDB transactions")

    session = async_sessionmaker(db_engine, expire_on_commit=False)
    key = uuid.uuid4().hex[:12]
    start = datetime(2026, 12, 28, 20)
    async with session.begin() as setup:
        owners = [User(username=key+i, email=f"{key}{i}@example.com", hashed_password="unused")
                  for i in "ab"]
        season = Season(season_number=1, zone_id=int(key[:7], 16), status=SeasonStatus.ONGOING,
                        start_date=start)
        setup.add_all([*owners, season])
        await setup.flush()
        clubs = [Team(user_id=owner.id, name="Match"+owner.username) for owner in owners]
        setup.add_all(clubs)
        await setup.flush()
        fixture = Fixture(season_id=season.id, home_team_id=clubs[0].id, away_team_id=clubs[1].id,
                          scheduled_at=start, season_day=1, round_number=1, fixture_type=FixtureType.LEAGUE)
        setup.add(fixture)
        await setup.flush()

    try:
        async with session() as reader, session() as writer:
            if mode == "busy":
                await writer.scalar(select(Season.id).filter_by(id=season.id).with_for_update())
                await reader.execute(text("SET SESSION innodb_lock_wait_timeout=1"))
                try:
                    with pytest.raises(HTTPException) as info:
                        await simulate_match(fixture.id, reader)
                    assert info.value.status_code == 409
                finally:
                    await reader.rollback()
                    await reader.execute(text("SET SESSION innodb_lock_wait_timeout=DEFAULT"))
                await writer.rollback()

            # The request has an earlier REPEATABLE READ snapshot. Match day
            # commits the score and its archive atomically before our locking read.
            previous = await reader.get(Fixture, fixture.id)
            assert previous.status == FixtureStatus.SCHEDULED
            assert not await reader.scalar(select(Archive).filter_by(fixture_id=fixture.id))
            played = await writer.get(Fixture, fixture.id, with_for_update=True)
            played.status, played.home_score, played.away_score = FixtureStatus.FINISHED, 0, 0
            writer.add(Archive(fixture_id=played.id, engine_match_id=played.id, home_score=0,
                               away_score=0, events=[{"type": "final_whistle"}]))
            await writer.commit()

            reply = await simulate_match(fixture.id, reader)
            assert reply.data["already_finished"]
            assert reply.data["result"] is not None
            assert reply.data["result"]["events"] == [{"type": "final_whistle"}]
            await reader.rollback()
            assert len((await reader.scalars(select(Archive).filter_by(fixture_id=fixture.id))).all()) == 1
    finally:
        async with session.begin() as tx:
            await tx.execute(delete(Archive).filter_by(fixture_id=fixture.id))
            for obj in (fixture, *clubs, season, *owners):
                await tx.execute(delete(type(obj)).filter_by(id=obj.id))


async def test_rollover_catches_offsetting_errors_and_missing_clubs(db, transfer_setup):
    from datetime import timedelta

    from app.models.finance import TeamSeasonFinance
    from app.models.season import Season
    from scripts.verify_world import check_balance_rollover

    first = transfer_setup["season"]
    next_season = Season(zone_id=first.zone_id, season_number=2,
                         start_date=first.start_date + timedelta(days=28))
    db.add(next_season)
    await db.flush()
    clubs = [transfer_setup["team_a"].id, transfer_setup["team_b"].id]

    async def inspect():
        await db.flush()
        return await check_balance_rollover(db, first.id, next_season.id, clubs)

    for club in clubs:
        db.add(TeamSeasonFinance(team_id=club, season_id=first.id, current_balance=Decimal("100")))
    amounts = [Decimal("100.01"), Decimal("99.99")]
    opening = [TeamSeasonFinance(team_id=club, season_id=next_season.id, opening_balance=amount)
               for club, amount in zip(clubs, amounts)]
    db.add(opening[0])
    assert (await inspect())["missing"] == 1
    db.add(opening[1])
    assert (await inspect())["mismatches"] == 2
    for row in opening:
        row.opening_balance = Decimal("100")
    assert await inspect() == {"clubs": 2, "missing": 0, "unexpected": 0,
                               "duplicates": 0, "mismatches": 0}


async def test_record_retry_uses_persisted_precision(db, transfer_setup):
    from app.models.record import Record, RecordCategory, RecordScope, RecordType
    from app.services.record_service import RecordService

    first, second = transfer_setup["players_a"][:2]
    kind = RecordType.CAREER_RATING

    async def submit(player, rating):
        return await RecordService._update_record(
            scope=RecordScope.WORLD, scope_target_id=None, record_type=kind,
            category=RecordCategory.PLAYER, value_str=f"{rating:.1f}分",
            value_num=rating, holder_player_id=player.id, db=db,
        )

    assert await submit(first, 8.773)
    row = await db.scalar(select(Record).filter_by(scope=RecordScope.WORLD, record_type=kind))
    await db.refresh(row)
    assert row.record_value_numeric == Decimal("8.77")
    assert not await submit(first, 8.773)
    assert not await submit(second, 8.774)
    await db.refresh(row)
    assert row.holder_player_id == first.id
    assert await submit(second, 8.775)
    await db.refresh(row)
    assert row.holder_player_id == second.id
    assert row.record_value_numeric == Decimal("8.78")
