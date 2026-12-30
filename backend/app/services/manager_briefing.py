"""One consistent, read-only view of the manager's club and its current season."""
from sqlalchemy import and_, func, or_, select
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy.orm import aliased

from app.models import Fixture, League, LeagueStanding, Player, Season, Team
from app.models.finance import TeamSeasonFinance
from app.models.mail import Mail
from app.models.team import TeamFinance
from app.models.team_tactics import TeamTactics
from app.models.training import TeamTrainingPlan, TrainingCreatedBy
from app.models.transfer import OfferStatus, TransferOffer
from app.models.youth_academy_player import AcademyPlayerStatus, YouthAcademyPlayer
from app.services.game_clock_state import GameClockStateService
from app.services.match_engine_client import get_match_engine_client


def club(team: Team):
    return dict(id=team.id, name=team.name, logo=team.logo_url, stadium=team.stadium)


async def briefing(db: AsyncSession, user_id: str):
    # Every private row is scoped by the authenticated owner, never a team
    # supplied in the URL. Don't create a tactics record just to show the preview.
    row = (await db.execute(
        select(Team, League, Season, TeamFinance, TeamSeasonFinance, TeamTactics)
        .join(League, League.id == Team.current_league_id)
        .join(Season, Season.id == Team.current_season_id)
        .outerjoin(TeamFinance, TeamFinance.team_id == Team.id)
        .outerjoin(TeamSeasonFinance, and_(TeamSeasonFinance.team_id == Team.id,
                                          TeamSeasonFinance.season_id == Season.id))
        .outerjoin(TeamTactics, TeamTactics.team_id == Team.id)
        .where(Team.user_id == user_id, Team.deleted_at.is_(None))
    )).one_or_none()
    if row is None:
        return None
    team, league, season, finance, plan, tactics = row
    now = await GameClockStateService(db).now()
    day = min(season.total_days, max(1, (now.date() - season.start_date.date()).days + 1))
    home, away = aliased(Team), aliased(Team)
    games = await db.execute(
        select(Fixture, home, away)
        .join(home, home.id == Fixture.home_team_id)
        .join(away, away.id == Fixture.away_team_id)
        .where(Fixture.season_id == season.id,
               or_(Fixture.home_team_id == team.id, Fixture.away_team_id == team.id))
        .order_by(Fixture.scheduled_at, Fixture.id)
    )
    fixtures = [dict(id=f.id, type=f.fixture_type.value, stage=f.cup_stage, round=f.round_number,
                     at=f.scheduled_at, day=f.season_day, status=f.status.value,
                     home=club(h), away=club(a), home_score=f.home_score, away_score=f.away_score)
                for f, h, a in games]
    standings = await db.execute(
        select(LeagueStanding, Team).join(Team, Team.id == LeagueStanding.team_id)
        .where(LeagueStanding.season_id == season.id, LeagueStanding.league_id == league.id)
        .order_by(LeagueStanding.position, Team.id)
    )
    players = list(await db.scalars(select(Player).where(Player.team_id == team.id).order_by(Player.id)))
    saved = bool(tactics and tactics.lineup_player_ids)
    client = get_match_engine_client()
    if saved:
        shape = tactics.formation_id
        starters, _ = client._select_lineup_from_saved(
            players, tactics.lineup_player_ids, tactics.bench_player_ids, shape)
    else:
        shape = client._choose_formation(players) if players else None
        starters, _ = client._select_lineup(players, shape) if players else ([], [])
    mail_filter = (Mail.user_id == user_id, Mail.deleted_at.is_(None), Mail.is_read.is_(False))
    messages = await db.scalars(select(Mail).where(*mail_filter)
                                .order_by(Mail.created_at.desc(), Mail.id).limit(4))
    return dict(
        club=club(team),
        season=dict(id=season.id, number=season.season_number, day=day, total=season.total_days,
                    starts=season.start_date, status=season.status.value),
        league=dict(id=league.id, name=league.name, level=league.level),
        standings=[dict(club=club(t), rank=s.position, points=s.points, played=s.played, won=s.won,
                        drawn=s.drawn, lost=s.lost, gd=s.goal_difference, gf=s.goals_for, ga=s.goals_against)
                   for s, t in standings],
        fixtures=fixtures,
        players=[dict(id=p.id, name=p.name, avatar=p.avatar_url, position=p.position.value,
                      number=p.squad_number, rating=p.ovr, fitness=p.fitness, fatigue=p.fatigue,
                      status=p.status.value, end=p.contract_end_season,
                      injury_days=(p.current_injury or {}).get("remaining_days")) for p in players],
        formation=shape,
        saved=saved,
        starters=[p.id for p in starters],
        unavailable=[pid for pid in tactics.lineup_player_ids if pid not in {p.id for p in starters}]
                    if saved else [],
        balance=finance.balance if finance else None,
        wage_bill=sum(p.wage or 0 for p in players),
        wage_cap=plan.wage_cap if plan else None,
        unread=await db.scalar(select(func.count(Mail.id)).where(*mail_filter)),
        messages=[dict(id=m.id, subject=m.subject, sender=m.sender_name) for m in messages],
        pending_offers=await db.scalar(select(func.count(TransferOffer.id)).where(
            TransferOffer.receiver_team_id == team.id, TransferOffer.status == OfferStatus.PENDING_RESPONSE,
            TransferOffer.expires_at > now)),
        academy=await db.scalar(select(func.count(YouthAcademyPlayer.id)).where(
            YouthAcademyPlayer.team_id == team.id, YouthAcademyPlayer.status == AcademyPlayerStatus.IN_ACADEMY)),
        planned=await db.scalar(select(func.count(TeamTrainingPlan.id)).where(
            TeamTrainingPlan.team_id == team.id, TeamTrainingPlan.season_id == season.id,
            TeamTrainingPlan.season_day == day, TeamTrainingPlan.created_by == TrainingCreatedBy.PLAYER)),
    )
