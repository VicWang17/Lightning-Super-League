"""
Match API routes backed by fixtures and Go engine results.
"""
from secrets import compare_digest

from fastapi import APIRouter, Depends, Header, HTTPException, Query
from typing import Optional
from datetime import date, timedelta

from sqlalchemy import and_, or_, select, func
from sqlalchemy.exc import DBAPIError
from sqlalchemy.ext.asyncio import AsyncSession

from app.config import get_settings
from app.dependencies import get_db
from app.services.game_clock_state import GameClockStateService
from app.core.cache import KEY_PREFIX, acquire_lock, release_lock
from app.models.match_result import MatchResult
from app.models.season import Fixture, FixtureStatus
from app.models.team import Team
from app.schemas import ResponseSchema, PaginatedResponse
from app.services.match_engine_client import MatchEngineClient, get_match_engine_client
from app.services.match_simulator import MatchSimulator

router = APIRouter(prefix="/matches", tags=["比赛"])


@router.get("/", response_model=ResponseSchema[PaginatedResponse[dict]])
async def list_matches(
    page: int = Query(1, ge=1),
    page_size: int = Query(20, ge=1, le=100),
    league_id: Optional[str] = Query(None),
    team_id: Optional[str] = Query(None),
    season_id: Optional[str] = Query(None),
    matchday: Optional[int] = Query(None),
    status: Optional[str] = Query(None),
    from_date: Optional[date] = Query(None),
    to_date: Optional[date] = Query(None),
    db: AsyncSession = Depends(get_db),
):
    query = select(Fixture)
    conditions = []
    if league_id:
        conditions.append(Fixture.league_id == league_id)
    if team_id:
        conditions.append(or_(Fixture.home_team_id == team_id, Fixture.away_team_id == team_id))
    if season_id:
        conditions.append(Fixture.season_id == season_id)
    if matchday:
        conditions.append(Fixture.round_number == matchday)
    if status:
        try:
            conditions.append(Fixture.status == FixtureStatus(status.lower()))
        except ValueError:
            raise HTTPException(422, "比赛状态无效")
    if from_date:
        conditions.append(Fixture.scheduled_at >= from_date)
    if to_date:
        conditions.append(Fixture.scheduled_at <= to_date)
    if conditions:
        query = query.where(and_(*conditions))

    total = await db.scalar(select(func.count()).select_from(query.subquery()))
    kickoff = Fixture.scheduled_at.desc() if status and status.lower() == "finished" else Fixture.scheduled_at
    items = (await db.scalars(query.order_by(kickoff, Fixture.id)
                              .offset((page - 1) * page_size).limit(page_size))).all()
    return ResponseSchema(
        data=PaginatedResponse.create(
            items=[_fixture_payload(item) for item in items],
            total=total,
            page=page,
            page_size=page_size,
        )
    )


@router.get("/{match_id}", response_model=ResponseSchema[dict])
async def get_match(match_id: str, db: AsyncSession = Depends(get_db)):
    fixture = await _get_fixture(db, match_id)
    result = await _get_engine_result(db, match_id)
    payload = _fixture_payload(fixture)
    clubs = {t.id: t for t in (await db.scalars(
        select(Team).where(Team.id.in_([fixture.home_team_id, fixture.away_team_id]))
    )).all()}
    for side in ("home", "away"):
        team = clubs.get(payload[f"{side}_team_id"])
        payload[f"{side}_team_name"] = team.name if team else None
        payload[f"{side}_logo"] = team.logo_url if team else None
    if result:
        for side in ("home", "away"):
            name = (result.raw_result or {}).get(side + "_team")
            if isinstance(name, str) and name:
                payload[side + "_team_name"] = name
        from app.models.player_award import PlayerAward, AwardType
        payload["engine_result"] = _result_payload(result)
        payload["engine_result"]["mvp_player_id"] = await db.scalar(
            select(PlayerAward.player_id).where(PlayerAward.fixture_id == fixture.id,
                                                 PlayerAward.award_type == AwardType.MATCH_MVP)
        )
    return ResponseSchema(data=payload)


@router.get("/{match_id}/live", response_model=ResponseSchema[dict])
async def get_match_live(match_id: str, db: AsyncSession = Depends(get_db)):
    fixture = await _get_fixture(db, match_id)
    result = await _get_engine_result(db, match_id)
    return ResponseSchema(
        data={
            "match_id": match_id,
            "status": fixture.status.value if hasattr(fixture.status, "value") else fixture.status,
            "current_minute": (70 if result.resolution in {"extra_time", "penalties"} else 50)
                              if result else (0 if fixture.status == FixtureStatus.SCHEDULED else None),
            "home_score": fixture.home_score,
            "away_score": fixture.away_score,
            "events": result.events if result else [],
            "narratives": result.narratives if result else [],
            "stats": result.match_stats if result else {},
        }
    )


@router.get("/{match_id}/stats", response_model=ResponseSchema[dict])
async def get_match_stats(match_id: str, db: AsyncSession = Depends(get_db)):
    await _get_fixture(db, match_id)
    result = await _get_engine_result(db, match_id)
    if not result:
        return ResponseSchema(data={"match_id": match_id, "stats": {}, "player_stats": []})
    return ResponseSchema(
        data={
            "match_id": match_id,
            "stats": result.match_stats,
            "player_stats": _public_stats(result),
            "resolution": result.resolution,
            "winner_team_id": result.winner_team_id,
            "penalty_score": result.penalty_score,
        }
    )


@router.get("/{match_id}/lineups", response_model=ResponseSchema[dict])
async def get_match_lineups(match_id: str, db: AsyncSession = Depends(get_db)):
    fixture = await _get_fixture(db, match_id)
    result = await _get_engine_result(db, match_id)
    reveal = fixture.scheduled_at - timedelta(minutes=15)
    public = {"reveal_at": reveal.isoformat(), "published": False}
    if result:
        raw = result.raw_result or {}
        setup = raw.get("match_setup") or {}
        stats = {p["player_id"]: p for p in (result.player_stats or []) if p.get("player_id")}
        for side in ("home", "away"):
            team = setup.get(side) or {}
            public[f"{side}_team_name"] = team.get("name") or raw.get(side + "_team")
            public[f"{side}_formation"] = team.get("formation_id")
            roster = team.get("roster") or {}
            for group, name, metric in (("players", "lineup", "starters"), ("bench", "bench", "bench")):
                rows = roster.get(group)
                if rows is None:
                    ids = ((team.get("lineup_metrics") or {}).get(metric) or {}).get("player_ids") or []
                    rows = [stats.get(pid, {"player_id": pid}) for pid in ids]
                public[f"{side}_{name}"] = [_public_player(p) for p in rows]
        public["published"] = bool(public["home_lineup"] and public["away_lineup"])
        public["source"] = "archive"
    elif fixture.status == FixtureStatus.SCHEDULED and await GameClockStateService(db).now() >= reveal:
        request = await MatchEngineClient(read_only=True)._build_request(db, fixture)
        for side in ("home", "away"):
            setup = request[f"{side}_team"]
            public[f"{side}_team_name"] = setup["name"]
            public[f"{side}_lineup"] = [_public_player(p) for p in setup["players"]]
            public[f"{side}_bench"] = [_public_player(p) for p in setup["bench"]]
            public[f"{side}_formation"] = setup["formation_id"]
        public["published"] = True
        public["source"] = "preview"
    return ResponseSchema(data=public)


def _public_player(player: dict) -> dict:
    return {k: player.get(k) for k in ("player_id", "name", "position", "number")}


async def _engine_only(x_match_engine_key: str | None = Header(None)):
    expected = get_settings().MATCH_ENGINE_API_KEY
    if not expected or not x_match_engine_key or not compare_digest(
            expected.encode(), x_match_engine_key.encode()):
        raise HTTPException(403, "仅内部比赛服务可以结算赛果")


@router.post("/{match_id}/simulate", response_model=ResponseSchema[dict], dependencies=[Depends(_engine_only)])
async def simulate_match(match_id: str, db: AsyncSession = Depends(get_db)):
    # 幂等锁：保护「检查 FINISHED → 模拟 → 落库」这段跨越耗时引擎调用的竞态窗口
    lock_key = f"{KEY_PREFIX}lock:fixture:{match_id}"
    lock_token = await acquire_lock(lock_key, ttl_sec=120)
    if lock_token is None:
        raise HTTPException(status_code=409, detail="该比赛正在模拟中")
    try:
        # Take the same database locks in the same order as match day.
        # A worker can still own them after its Redis lease expires.
        from app.models.season import Season
        from app.services.season_service import SeasonService
        from app.services.finance_service import FinanceService

        season_id = select(Fixture.season_id).where(Fixture.id == match_id).scalar_subquery()
        try:
            await db.scalar(select(Season.id).where(Season.id == season_id).with_for_update())
            fixture = await db.scalar(select(Fixture).where(Fixture.id == match_id)
                                      .with_for_update().execution_options(populate_existing=True))
        except DBAPIError as exc:
            # InnoDB lock wait timeout during admission. Never translate an
            # engine error or a failed posting into a retryable busy signal.
            if exc.orig.args[:1] != (1205,):
                raise
            await db.rollback()
            raise HTTPException(409, "该比赛正在模拟中") from exc
        if fixture is None:
            raise HTTPException(404, "Match not found")
        if fixture.status == FixtureStatus.FINISHED:
            # REPEATABLE READ may have pinned a view before the wait. Read
            # the committed archive with the same current-read semantics.
            result = await db.scalar(select(MatchResult).where(MatchResult.fixture_id == match_id)
                                     .with_for_update().execution_options(populate_existing=True))
            return ResponseSchema(data={"match_id": match_id, "already_finished": True, "result": _result_payload(result) if result else None})

        engine_result = await get_match_engine_client().simulate_fixture(db, fixture)
        match_result = MatchSimulator.from_engine_result(fixture, engine_result)
        await MatchSimulator.apply_result(fixture, match_result, db)
        await db.flush()
        await FinanceService(db).settle_match_finance(fixture.id)
        SeasonService(db).queue_match_report(
            fixture, match_result, fixture.scheduled_at,
            await team_name(db, fixture.home_team_id), await team_name(db, fixture.away_team_id),
        )
        await db.commit()

        # 单场结算后失效相关排行榜缓存
        from app.services.leaderboard_service import invalidate_match_result_caches
        await invalidate_match_result_caches(
            league_ids=[fixture.league_id] if fixture.league_id else [],
            season_id=str(fixture.season_id),
            cup_ids=[fixture.cup_competition_id] if fixture.cup_competition_id else [],
        )
        return ResponseSchema(message="比赛模拟完成", data={"match_id": match_id, "result": engine_result})
    finally:
        await release_lock(lock_key, lock_token)


async def _get_fixture(db: AsyncSession, match_id: str) -> Fixture:
    result = await db.execute(select(Fixture).where(Fixture.id == match_id))
    fixture = result.scalar_one_or_none()
    if not fixture:
        raise HTTPException(status_code=404, detail="Match not found")
    return fixture


async def _get_engine_result(db: AsyncSession, match_id: str) -> Optional[MatchResult]:
    result = await db.execute(select(MatchResult).where(MatchResult.fixture_id == match_id))
    return result.scalar_one_or_none()


async def team_name(db: AsyncSession, team_id: str) -> str:
    result = await db.execute(select(Team.name).where(Team.id == team_id))
    name = result.scalar_one_or_none()
    return name or team_id


def _fixture_payload(fixture: Fixture) -> dict:
    return {
        "id": fixture.id,
        "fixture_type": fixture.fixture_type.value if hasattr(fixture.fixture_type, "value") else fixture.fixture_type,
        "season_id": fixture.season_id,
        "season_day": fixture.season_day,
        "round_number": fixture.round_number,
        "home_team_id": fixture.home_team_id,
        "away_team_id": fixture.away_team_id,
        "home_score": fixture.home_score,
        "away_score": fixture.away_score,
        "status": fixture.status.value if hasattr(fixture.status, "value") else fixture.status,
        "scheduled_at": fixture.scheduled_at.isoformat(),
        "league_id": fixture.league_id,
        "cup_competition_id": fixture.cup_competition_id,
        "cup_stage": fixture.cup_stage,
        "cup_group": fixture.cup_group_name,
    }


def _public_stats(result: MatchResult) -> list:
    return [{k: v for k, v in row.items() if k != "match_wear"} for row in result.player_stats or []]


def _result_payload(result: MatchResult) -> dict:
    return {
        "winner_team_id": result.winner_team_id,
        "resolution": result.resolution,
        "penalty_score": result.penalty_score,
        "hz": (result.raw_result or {}).get("hz"),
        "stats": result.match_stats,
        "player_stats": _public_stats(result),
        "events": result.events,
        "narratives": result.narratives,
    }
