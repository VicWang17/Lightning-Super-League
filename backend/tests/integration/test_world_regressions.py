"""Executable checks for the original ten isolated probes (QA-03).

Opening rosters and failed fees are additionally covered by test_contract_settlement.
"""
from datetime import datetime
from decimal import Decimal
from types import SimpleNamespace

import pytest
from sqlalchemy import func, select

from app.models import PlayerStatus, Season, SeasonStatus
from app.models.finance import BudgetPolicy, FinanceTransaction, TransactionSourceType
from app.models.player_contract import ContractStatus, PlayerContract
from app.models.training import TrainingCreatedBy, TrainingPlanStatus, TrainingResult
from app.models.transfer import TransferListing, TransferListingStatus, TransferRecord
from app.routers import transfers
from app.services.contract_service import ContractService
from app.services.finance_service import FinanceService
from app.services.player_generator import PlayerGenerator
from app.services.season_service import SeasonService
from app.services.training_service import TrainingService
from app.services.transfer_service import TransferService
from test_transfer_market import transfer_setup  # noqa: F401

pytestmark = pytest.mark.asyncio


async def test_player_training_survives_batch_and_retry(db, transfer_setup):
    data = transfer_setup
    team, season = data["team_a"], data["season"]
    service = TrainingService(db)
    groups = [
        dict(group_id="attack", name="A", training_item_id="rondo_4v2",
             player_ids=[p.id for p in data["players_a"][:6]]),
        dict(group_id="defense", name="B", training_item_id="mobility_session",
             player_ids=[p.id for p in data["players_a"][6:]]),
    ]
    item = dict(season_day=10, slot="morning", mode="groups_2", training_item_id=None, groups=groups)
    plan, = await service.save_training_plan(team.id, season.id, [item])
    await db.commit()
    event = SimpleNamespace(payload={"season_id": season.id, "day": 10})
    await SeasonService(db)._handle_training_day(event)
    await db.refresh(plan)
    assert plan.created_by == TrainingCreatedBy.PLAYER
    assert plan.groups == groups and plan.status == TrainingPlanStatus.COMPLETED
    expected = {pid: g['training_item_id'] for g in groups for pid in g['player_ids']}
    query = select(TrainingResult).where(TrainingResult.plan_id == plan.id)
    records = (await db.scalars(query)).all()
    assert len(records) == 12
    assert {r.player_id: r.training_item_id for r in records} == expected
    with pytest.raises(ValueError):
        await service.save_training_plan(team.id, season.id, [item])
    assert (await service.bulk_complete_training_day(season.id, 10, 1, [team.id]))['sessions_completed'] == 0
    assert len((await db.scalars(query)).all()) == 12


async def test_injury_once_per_day(db, transfer_setup):
    player = transfer_setup["players_a"][0]
    player.status = PlayerStatus.INJURED
    player.current_injury = {"remaining_days": 5, "severity": 2}
    await db.flush()
    service = SeasonService(db)
    season = transfer_setup["season"]
    event = SimpleNamespace(payload={"season_id": season.id, "day": 10})
    await service._process_match_day(event, season.id, 10)
    await service._handle_training_day(event)
    await db.refresh(player)
    assert player.current_injury['remaining_days'] == 4
    await service._handle_training_day(event)
    await db.refresh(player)
    assert player.current_injury['remaining_days'] == 4


async def test_renewal_only_at_expiry_once(db, transfer_setup):
    player = transfer_setup["players_a"][0]
    service = ContractService(db)
    original = player.wage
    assert player.contract_end_season == 3
    with pytest.raises(ValueError):
        await service.renew_contract(player.id, player.team_id, 1, Decimal(150000))
    assert player.contract_end_season == 3 and player.wage == original
    player.contract_end_season = 1
    await db.flush()
    contract = await service.renew_contract(player.id, player.team_id, 1, Decimal(150000))
    assert contract.end_season_number == player.contract_end_season == 2
    assert contract.wage == player.wage == Decimal(150000)
    with pytest.raises(ValueError):
        await service.renew_contract(player.id, player.team_id, 2, Decimal(200000))
    await db.commit()
    assert await db.scalar(select(func.count()).select_from(TransferRecord)) == 1
    assert (await db.scalars(select(PlayerContract).where(PlayerContract.status == ContractStatus.ACTIVE))).one() == contract
    assert player.wage == Decimal(150000)


@pytest.mark.parametrize("season", [1, 10, 39])
async def test_academy_generation_age(transfer_setup, season):
    player = PlayerGenerator().generate_youth_player(transfer_setup["team_a"], season_number=season)
    assert player.age_at(season) in (17, 18)
    assert player.age_at(season + 1) == player.age_at(season) + 1


async def test_youth_commitment_carries_to_next_opening(db, transfer_setup):
    data = transfer_setup
    team, season = data['team_a'], data['season']
    finance = FinanceService(db)
    current = await finance.initialize_season_finance(team.id, season.id)
    before = current.youth_budget
    await finance.confirm_budget_plan(team.id, season.id, BudgetPolicy.YOUTH_FOCUS, 20, 25, 45, 10)
    await finance.close_budget_window(season.id)
    assert current.youth_budget == before
    season.status = SeasonStatus.FINISHED
    second = Season(season_number=2, zone_id=season.zone_id, start_date=datetime(2026, 1, 1),
                    status=SeasonStatus.ONGOING, current_day=1, total_days=28)
    db.add(second)
    await db.flush()
    team.current_season_id = second.id
    new = await finance.initialize_season_finance(team.id, second.id)
    assert new.youth_budget == new.locked_budget_total * Decimal("0.25")
    await finance.initialize_season_finance(team.id, second.id)
    fees = await db.scalars(select(FinanceTransaction).where(
        FinanceTransaction.season_id == second.id,
        FinanceTransaction.source_type == TransactionSourceType.YOUTH))
    assert fees.one().amount == new.youth_budget


@pytest.mark.parametrize("transfer_setup", [15], indirect=True)
async def test_listing_is_unique_and_filtered_before_pagination(db, transfer_setup):
    team = transfer_setup["team_a"]
    player = transfer_setup["players_a"][0]
    player.sho = player.dri = player.spd = player.sta = player.pas = 1
    await db.flush()
    service = TransferService(db)
    price = await service.calculate_market_value(player.id, team.id)
    listing = await service.list_player(player.id, team.id, price)
    first = (await transfers.get_transfer_market(None,None,None,None,None,True,1,10,db)).data
    assert first.total == 1 and [r["listing_id"] for r in first.items] == [listing.id]
    other = []
    for page in range(1, 4):
        result = (await transfers.get_transfer_market(None,None,None,None,None,False,page,10,db)).data
        assert result.total == 29
        other.extend(row["player_id"] for row in result.items)
    assert player.id not in other and len(set(other)) == len(other) == 29


@pytest.mark.parametrize("transfer_setup", [15], indirect=True)
async def test_duplicate_listing_rejected(db, transfer_setup):
    player = transfer_setup["players_a"][1]
    service = TransferService(db)
    price = await service.calculate_market_value(player.id, player.team_id)
    await service.list_player(player.id, player.team_id, price)
    with pytest.raises(ValueError):
        await service.list_player(player.id, player.team_id, price)
    assert await db.scalar(select(func.count()).select_from(TransferListing).where(
        TransferListing.status == TransferListingStatus.ACTIVE)) == 1


async def test_received_offer_next_action(db, transfer_setup):
    player = transfer_setup["players_a"][1]
    buyer, seller = transfer_setup["team_b"].id, player.team_id
    service = TransferService(db)
    price = await service.calculate_market_value(player.id, seller)
    await service.create_offer(player.id, buyer, price)
    initial, = (await transfers.get_received_offers(seller,None,1,10,db)).data.items
    assert initial['offer_kind'] == 'initial' and initial['status'] == 'pending_response'
    assert initial['can_counter'] is True


async def test_training_event_retries_the_whole_transaction(db, transfer_setup, monkeypatch):
    from datetime import timedelta
    from app.core.events import EventQueue, EventType
    from app.models.events import EventQueue as StoredEvent
    from app.models.training import TrainingDaySettlement

    season_id = transfer_setup["season"].id
    when = datetime(2035, 1, 10, 22)
    evt = await EventQueue.push(db, EventType.TRAINING_DAY, {"season_id": season_id, "day": 10},
                                scheduled_at=when)
    key = evt.id
    await db.commit()

    async def interrupt(*args, **kwargs):
        raise RuntimeError("power loss before ack")

    service = SeasonService(db)
    with monkeypatch.context() as scoped:
        scoped.setattr(EventQueue, 'complete', interrupt)
        with pytest.raises(RuntimeError, match="power loss"):
            await service.process_next_event(now=when)
        await db.commit()
    row = await db.get(StoredEvent, key)
    assert row.status == "pending" and row.retry_count == 1
    assert row.scheduled_at == when + timedelta(seconds=5)
    assert await db.scalar(select(func.count()).select_from(TrainingDaySettlement)) == 0
    assert await db.scalar(select(func.count()).select_from(TrainingResult)) == 0
    assert await service.process_next_event(now=when) is None
    assert (await service.process_next_event(now=row.scheduled_at))["sessions_completed"] == 6
    await db.commit()
    await db.refresh(row)
    assert row.status == "completed" and row.error_msg is None
    assert await db.scalar(select(func.count()).select_from(TrainingDaySettlement)) == 1
    assert await db.scalar(select(func.count()).select_from(TrainingResult)) > 0


async def test_playoff_bracket_survives_service_restart_and_penalties(db):
    from app.models import LeagueStanding, Team, User, FixtureStatus
    from app.models.match_result import MatchResult
    from scripts.init_system import init_leagues, init_league_systems

    leagues = await init_leagues(db, await init_league_systems(db))
    season = Season(season_number=1, start_date=datetime(2026, 12, 28), status=SeasonStatus.ONGOING)
    db.add(season)
    await db.flush()
    for key, league in leagues.items():
        for pos in range(1, 9):
            name = f"{key}_{pos}"
            user = User(username=name, email=f"{name}@test.local", hashed_password="unused")
            db.add(user)
            await db.flush()
            team = Team(user_id=user.id, name=name, current_season_id=season.id, current_league_id=league.id)
            db.add(team)
            await db.flush()
            db.add(LeagueStanding(season_id=season.id, league_id=league.id, team_id=team.id, position=pos,
                                  played=14, points=30-pos))
    await db.commit()
    service = SeasonService(db).promotion_service
    data = await service.process_season_end(season)
    prelim = await service.create_playoff_fixtures(season, data["playoff_teams"])
    assert len(prelim) == 12

    async def penalty_win_for_visitors(games):
        for f in games:
            f.status = FixtureStatus.FINISHED
            f.home_score = f.away_score = 1
            db.add(MatchResult(fixture_id=f.id, engine_match_id=f.id, home_score=1, away_score=1,
                               winner_team_id=f.away_team_id, resolution="penalties",
                               penalty_score={"home": 4, "away": 5}))
        await db.commit()

    await penalty_win_for_visitors(prelim)
    finals = await SeasonService(db)._create_playoff_finals(season)
    assert len(finals) == 16
    assert {f.away_team_id for f in prelim}.issubset({f.away_team_id for f in finals})
    assert len({t for f in finals for t in (f.home_team_id, f.away_team_id)}) == 32
    await penalty_win_for_visitors(finals)
    result = await SeasonService(db)._process_playoff_results(season, data)
    assert len(result["final_promotions"]) == len(result["final_relegations"]) == 44
    assert {x[0] for x in result["playoff_promotions"]} == {f.away_team_id for f in finals}
    assert {x[0] for x in result["playoff_relegations"]} == {f.home_team_id for f in finals}


async def test_manager_briefing_is_owned_and_sorted_without_writing(db, transfer_setup):
    from datetime import timedelta
    from app.models import Fixture, FixtureType
    from app.models.team_tactics import TeamTactics
    from app.services.manager_briefing import briefing
    a, b, season = (transfer_setup[k] for k in ("team_a", "team_b", "season"))
    for day in (17, 1):
        db.add(Fixture(home_team_id=a.id if day == 17 else b.id, away_team_id=b.id if day == 17 else a.id,
                       scheduled_at=season.start_date + timedelta(days=day-1), season_id=season.id,
                       season_day=day, round_number=day, fixture_type=FixtureType.LEAGUE, league_id=a.current_league_id))
    await db.flush()
    one, two = await briefing(db, a.user_id), await briefing(db, b.user_id)
    assert [f["day"] for f in one["fixtures"]] == [1, 17]
    assert one["fixtures"][0]["away"]["id"] == a.id
    assert one["starters"] and set(one["starters"]).isdisjoint(two["starters"])
    assert {p["id"] for p in one["players"]} == {p.id for p in transfer_setup["players_a"]}
    assert "wage" not in one["players"][0] and "potential_max" not in one["players"][0]
    assert not one["saved"] and await briefing(db, "not-a-user") is None
    assert not await db.scalar(select(func.count()).select_from(TeamTactics))

async def test_manager_access_to_training(db, transfer_setup):
    from fastapi import FastAPI
    from httpx import ASGITransport, AsyncClient
    from app.dependencies import get_current_user, get_db
    from app.routers import training

    app = FastAPI()
    app.include_router(training.router)
    team, other = transfer_setup['team_a'], transfer_setup['team_b']
    season = transfer_setup['season']
    app.dependency_overrides[get_db] = lambda: db
    app.dependency_overrides[get_current_user] = lambda: SimpleNamespace(id=team.user_id)
    base = '/training/teams/'
    params = {'season_id': season.id, 'start_day': 10}
    async with AsyncClient(transport=ASGITransport(app=app), base_url='http://local') as client:
        assert (await client.get(base + team.id + '/plan', params=params)).status_code == 200
        assert (await client.get(base + other.id + '/plan', params=params)).status_code == 403
        assert (await client.get(base + other.id + '/results', params=params)).status_code == 403
        assert (await client.put(base + other.id + '/plan', json={
            'season_id': season.id, 'items': [{'season_day': 11, 'slot': 'morning', 'mode': 'team',
                                             'training_item_id': 'rondo_4v2'}],
        })).status_code == 403
        assert (await client.post(base + team.id + '/plan/complete', params={
            'season_id': season.id, 'season_day': 11, 'slot': 'morning',
        })).status_code == 403


async def test_league_season_no_lazy_io(db, transfer_setup):
    from app.services.leaderboard_service import LeaderboardService
    team = transfer_setup['team_a']
    season_id, league_id = transfer_setup['season'].id, team.current_league_id
    from app.models.league import League, LeagueSystem
    league = await db.get(League, league_id)
    system = await db.get(LeagueSystem, league.system_id)
    system.zone_id = transfer_setup['season'].zone_id
    await db.flush()
    db.expire_all()
    assert await LeaderboardService(db)._resolve_season_for_league(league_id) == season_id


async def test_ai_market_reads_candidates_in_bulk(db, transfer_setup, monkeypatch):
    from unittest.mock import AsyncMock
    from app.services import ai_transfer_service as module
    from app.models import PlayerPosition
    service = module.AITransferService(db)
    rivals = transfer_setup['players_b']
    buyer = transfer_setup['team_a']
    rivals[1].birth_offset = -18
    rivals[1].position = PlayerPosition.GK
    rivals[2].birth_offset = -33
    await db.flush()
    values = [await service._evaluate_player_for_ai(buyer.id, p.id) for p in rivals]
    offers = [SimpleNamespace(player_id=p.id, list_price=v, id=str(i),
                              seller_team_id=transfer_setup['team_b'].id)
              for i, (p, v) in enumerate(zip(rivals, values))]
    monkeypatch.setattr(module, '_random_decimal', lambda *_: Decimal("0.1"))
    monkeypatch.setattr(service, '_get_active_listings', AsyncMock(return_value=offers))
    monkeypatch.setattr(service.transfer_service, '_can_send_offer', AsyncMock(return_value=(True, '')))
    execute = AsyncMock(wraps=db.execute)
    monkeypatch.setattr(db, 'execute', execute)
    assert await service._scan_market_for_targets(buyer.id) == 0
    assert execute.await_count <= 10
    offers[1].list_price = values[1]*Decimal('0.98')
    send = AsyncMock()
    monkeypatch.setattr(service.transfer_service, 'create_offer', send)
    assert await service._scan_market_for_targets(buyer.id) == 1
    assert send.await_args.kwargs['player_id'] == rivals[1].id
    assert send.await_args.kwargs['amount'] == offers[1].list_price.quantize(Decimal('0.01'))


async def test_prize_follows_season_entry_after_movement(db, transfer_setup):
    from app.models.league import League, LeagueStanding
    service=FinanceService(db)
    team, old, s = (transfer_setup[k] for k in ('team_a', 'league', 'season'))
    db.add(LeagueStanding(team_id=team.id,league_id=old.id,season_id=s.id,position=1))
    new = League(system_id=old.system_id,name="Lower",level=2)
    db.add(new)
    await db.flush()
    team.current_league_id=new.id
    await db.flush()
    assert await service._calculate_league_prize(team.id,s.id)==service.economy.league_prize.prize_by_level[old.level][0]


async def test_private_finances_and_breakdown(db, transfer_setup):
    from fastapi import FastAPI
    from httpx import ASGITransport, AsyncClient
    from app.dependencies import get_current_user, get_db
    from app.routers import finance, teams
    from app.models.finance import TransactionDirection

    app = FastAPI()
    app.include_router(finance.router)
    app.include_router(teams.router)
    a, b, s=(transfer_setup[k] for k in ('team_a','team_b','season'))
    app.dependency_overrides[get_db]=lambda: db
    app.dependency_overrides[get_current_user]=lambda: SimpleNamespace(id=a.user_id)
    async with AsyncClient(transport=ASGITransport(app=app), base_url='http://local') as client:
        for path in ('finance/transactions','finance/overview','finances','finance/sponsor-options'):
            resp=await client.get('/teams/'+b.id+'/'+path, params={'season_id':s.id})
            assert resp.status_code == 403
        public = (await client.get('/teams/'+b.id)).json()['data']
        assert not public.get('financials')
        assert (await client.get('/teams/'+a.id+'/finance/transactions')).status_code==200
    service=FinanceService(db)
    await service.apply_transaction(a.id,s.id,TransactionSourceType.MANUAL_ADJUSTMENT,TransactionDirection.INCOME,
        Decimal('300.12'),'season tickets', extra_data={'income_type':'season_ticket'})
    rows=await service._aggregate_season_transactions(a.id,s.id)
    assert rows['income_breakdown']['season_ticket']==Decimal('300.12')
    assert sum(rows['income_breakdown'].values())==rows['total_income']


async def test_closing_budget_is_not_cash_income(db,transfer_setup):
    from app.models.team import TeamFinance
    a,s=transfer_setup["team_a"],transfer_setup["season"]
    service=FinanceService(db)
    snapshot=await service.initialize_season_finance(a.id,s.id)
    assert snapshot.reserve_budget > 0
    actual=await db.scalar(select(TeamFinance).where(TeamFinance.team_id==a.id))
    before=actual.balance
    for _ in range(2):
        await service.close_season_finance(s.id)
        await db.flush()
        assert actual.balance==snapshot.current_balance==before
    assert not await db.scalar(select(FinanceTransaction.id).where(
        FinanceTransaction.team_id==a.id, FinanceTransaction.source_type==TransactionSourceType.RESERVE_SETTLEMENT))


async def test_cash_required_for_treatment(db,transfer_setup):
    from app.models.team import TeamFinance
    from app.models.injury_treatment import TreatmentPlan
    from app.services.injury_treatment_service import InjuryTreatmentService
    a,s,p=transfer_setup['team_a'],transfer_setup['season'],transfer_setup['players_a'][0]
    snapshot=await FinanceService(db).initialize_season_finance(a.id,s.id)
    f=await db.scalar(select(TeamFinance).where(TeamFinance.team_id==a.id))
    assert snapshot.reserve_budget>0
    f.balance=Decimal("0")
    token='2026-12-28T20:16:20'
    p.status=PlayerStatus.INJURED
    p.current_injury={'severity':2,'body_part':'hamstring','remaining_days':8,'original_total_days':10,
                      'season_id':s.id,'created_at':token}
    await db.flush()
    service=InjuryTreatmentService(db)
    with pytest.raises(ValueError,match="余额不足"):
        await service.apply_treatment(a.id,p.id,token,TreatmentPlan.ENHANCED)
    assert not p.current_injury.get('treatment_applied') and f.balance==0
    assert not await db.scalar(select(FinanceTransaction.id).where(
        FinanceTransaction.team_id==a.id,FinanceTransaction.source_type==TransactionSourceType.MEDICAL))



@pytest.mark.parametrize(("direction", "amount"), [("INCOME", "9712125.51"), ("EXPENSE", "10223290.01")])
async def test_deal_before_season_finance_opening(db, transfer_setup, direction, amount):
    """D28 23:30 sale after rollover, before D1 09:00 budget initialization."""
    from app.models.finance import TransactionDirection
    team, season = transfer_setup["team_a"], transfer_setup["season"]
    service = FinanceService(db)
    cash = await service._get_team_finance(team.id)
    before = cash.balance
    receipt = await service.apply_transaction(
        team.id, season.id, TransactionSourceType.TRANSFER,
        TransactionDirection[direction], Decimal(amount), "跨季转会",
    )
    after = before + (Decimal(amount) if direction == "INCOME" else -Decimal(amount))
    assert receipt.balance_after == cash.balance == after
    snapshot = await service.initialize_season_finance(team.id, season.id)
    assert snapshot.opening_balance == before
    final = cash.balance
    assert snapshot.current_balance == final
    await service.initialize_season_finance(team.id, season.id)
    await service.recalculate_team_finance(team.id, season.id)
    assert snapshot.current_balance == cash.balance == final

