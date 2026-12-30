"""Opening rosters and free transfers must balance after a request commits."""
from decimal import Decimal

import pytest
from sqlalchemy import func, select

from app.models import (
    ContractType, FreeAgentListing, FreeAgentOrigin, ListingStatus, PlayerStatus,
)
from app.models.finance import FinanceTransaction, TransactionDirection
from app.models.player_contract import ContractStatus, PlayerContract
from app.models.team import TeamFinance
from app.models.transfer import TransferRecord
from app.routers.free_market import (
    FreeMarketSignRequest, preview_free_market_signing, sign_free_market_player,
)
from app.services.ai_team_management_service import AITeamManagementService
from app.services.roster_lifecycle_service import RosterLifecycleService
from scripts.init_system import init_players
from test_transfer_market import transfer_setup  # noqa: F401

pytestmark = pytest.mark.asyncio


async def test_opening_contracts_expire_once(db, transfer_setup):
    team = transfer_setup["team_a"]
    season = transfer_setup["season"]
    squad = await init_players(db, [team])
    contracts = (await db.scalars(select(PlayerContract))).all()
    assert len(contracts) == len(squad) == 15
    by_id = {c.player_id: c for c in contracts}
    for player in squad:
        contract = by_id[player.id]
        assert contract.status == ContractStatus.ACTIVE
        assert contract.start_season_number == 1
        assert contract.end_season_number == player.contract_end_season
        assert 1 <= contract.end_season_number <= 4
        assert contract.team_id == player.team_id == team.id
        for field in ("wage", "recommended_wage", "wage_ratio", "wage_satisfaction",
                      "release_clause", "contract_type", "squad_role"):
            assert getattr(contract, field) == getattr(player, field)
    lifecycle = RosterLifecycleService(db)
    for year in range(1, 5):
        await lifecycle._process_contract_expirations(year, season.id)
        for p in squad:
            assert (p.team_id is None) == (by_id[p.id].end_season_number <= year)
    await lifecycle._process_contract_expirations(4, season.id)
    assert await db.scalar(select(func.count()).select_from(FreeAgentListing)) == 15
    assert all(c.status == ContractStatus.EXPIRED for c in contracts)
    assert all(p.team_id is None and p.wage == 0 and p.release_clause is None for p in squad)


async def make_offer(db, setup, balance):
    team = setup["team_a"]
    player = setup["players_b"][0]
    player.team_id = None
    player.contract_type = ContractType.FREE
    player.wage = Decimal(0)
    finance = await db.scalar(select(TeamFinance).where(TeamFinance.team_id == team.id))
    finance.balance = Decimal(balance)
    listing = FreeAgentListing(
        player_id=player.id, season_id=setup["season"].id,
        origin=FreeAgentOrigin.CONTRACT_EXPIRED,
        signing_fee=Decimal(3000), recommended_wage=Decimal(20000),
    )
    db.add(listing)
    await db.flush()
    req = FreeMarketSignRequest(team_id=team.id, years=2, wage=20000, squad_role="rotation")
    return player, finance, listing, req


@pytest.mark.parametrize("balance", [2999, 12000, 12999])
async def test_rejected_offer_is_free(db, transfer_setup, balance):
    player, finance, listing, req = await make_offer(db, transfer_setup, balance)
    preview = await preview_free_market_signing(listing.id, req, db)
    outcome = await sign_free_market_player(listing.id, req, db)
    await db.commit()
    await db.refresh(finance)
    assert not outcome.success
    assert finance.balance == balance
    assert player.team_id is None and listing.status == ListingStatus.ACTIVE
    assert preview.success and not preview.data["can_submit"] and preview.data["warnings"]
    for model in (FinanceTransaction, TransferRecord, PlayerContract):
        assert await db.scalar(select(func.count()).select_from(model)) == 0


@pytest.mark.parametrize("ai", [False, True])
async def test_one_fee_one_contract_on_retry(db, transfer_setup, ai):
    player, finance, listing, req = await make_offer(db, transfer_setup, 13000)
    if ai:
        service = AITeamManagementService(db)
        for expected in (1, 0):
            assert await service._ai_sign_free_market(
                transfer_setup["team_a"], transfer_setup["season"]
            ) == expected
    else:
        preview = await preview_free_market_signing(listing.id, req, db)
        assert preview.data["can_submit"] and preview.data["balance_after_fee"] == 10000
        assert (await sign_free_market_player(listing.id, req, db)).success
        assert not (await sign_free_market_player(listing.id, req, db)).success
    await db.commit()
    await db.refresh(finance)
    assert finance.balance == 10000
    assert listing.status == ListingStatus.SIGNED
    assert player.team_id == listing.signed_team_id == req.team_id
    fee = (await db.scalars(select(FinanceTransaction))).one()
    assert fee.direction == TransactionDirection.EXPENSE
    assert fee.amount == (await db.scalars(select(TransferRecord))).one().amount == 3000
    contract = (await db.scalars(select(PlayerContract))).one()
    assert contract.team_id == req.team_id and contract.player_id == player.id
