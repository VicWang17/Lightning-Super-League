"""PLR-09. Recheck the actual squad at settlement, including automatic sales."""
from datetime import timedelta

import pytest
from sqlalchemy import func, select

from app.models import Player, PlayerPosition, PlayerStatus
from app.models.finance import FinanceTransaction
from app.models.transfer import TransferRecord, OfferStatus
from app.services.contract_service import ContractService
from app.services.roster_lifecycle_service import RosterLifecycleService
from app.services.transfer_service import TransferService
from test_transfer_market import transfer_setup  # noqa: F401

pytestmark = pytest.mark.asyncio


@pytest.mark.parametrize("transfer_setup", [12, 13], indirect=True)
async def test_last_member_or_keeper_blocked_across_sale_and_release(db, transfer_setup):
    a, b = transfer_setup["team_a"], transfer_setup["team_b"]
    members = transfer_setup["players_a"]
    player = members[0] if len(members) == 12 else members[-1]
    service = TransferService(db)
    price = await service.calculate_market_value(player.id, a.id)
    reason = "12" if len(members) == 12 else "门将"
    assert not (await service.preview_release_penalty(player.id, a.id))["can_release"]
    with pytest.raises(ValueError, match=reason):
        await service.list_player(player.id, a.id, price)
    with pytest.raises(ValueError, match=reason):
        await service.release_player_with_penalty(player.id, a.id)
    with pytest.raises(ValueError, match=reason):
        await ContractService(db).release_player(player.id, a.id)
    # A solicitation does not reserve or remove the player.
    offer = await service.create_offer(player.id, b.id, price)
    with pytest.raises(ValueError, match=reason):
        await service.accept_offer(offer.id, a.id)
    await db.flush()
    await db.refresh(player)
    await db.refresh(offer)
    assert player.team_id == a.id
    assert offer.status == OfferStatus.PENDING_RESPONSE
    assert not await db.scalar(select(func.count()).select_from(TransferRecord))
    assert not await db.scalar(select(func.count()).select_from(FinanceTransaction))


@pytest.mark.parametrize("transfer_setup", [13], indirect=True)
async def test_two_eligible_listings_only_one_can_settle(db, transfer_setup):
    a, b = transfer_setup["team_a"], transfer_setup["team_b"]
    members = transfer_setup["players_a"]
    service = TransferService(db)
    members[3].status = PlayerStatus.INJURED
    members[4].status = PlayerStatus.SUSPENDED
    await db.flush()
    for p in members[:2]:
        price = await service.calculate_market_value(p.id, a.id)
        listing = await service.list_player(p.id, a.id, price)
        await service.create_offer(p.id, b.id, price, listing_id=listing.id)
    now = await service.clock_service.now() + timedelta(days=4)
    stats = await service.process_expired_offers(now)
    assert stats["auto_accepted"] == 1
    await service.process_expired_offers(now)
    await service.process_listing_deadlines(now)
    await db.flush()
    assert await service._get_team_roster_count(a.id) == 12
    assert await service._get_team_roster_count(b.id) == 14
    assert await db.scalar(select(func.count()).select_from(TransferRecord)) == 1
    assert await db.scalar(select(func.count()).select_from(FinanceTransaction)) == 2


async def test_close_replenishes_keeper_at_twelve(db, transfer_setup):
    players = transfer_setup["players_a"]
    players[-1].position = PlayerPosition.DF
    await db.flush()
    season = transfer_setup["season"]
    assert await RosterLifecycleService(db)._process_auto_fill(season.season_number,season.id) == 1
    assert await RosterLifecycleService(db)._process_auto_fill(season.season_number,season.id) == 0
    assert await db.scalar(select(func.count()).select_from(Player).where(
        Player.team_id == transfer_setup["team_a"].id,Player.position == PlayerPosition.GK)) == 1
