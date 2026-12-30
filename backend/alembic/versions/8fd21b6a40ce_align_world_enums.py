"""Align MySQL world enums with the SQLAlchemy names stored by the game."""
from alembic import op
import sqlalchemy as sa

revision = "8fd21b6a40ce"
down_revision = "b3ef909386d6"
branch_labels = None
depends_on = None

# Freeze the previous schema, including order. Never import evolving game models.
PREVIOUS = {
    'finance_transactions.source_type': (
        'broadcast', 'sponsor', 'match_bonus', 'cup_prize', 'league_prize', 'wage', 'transfer',
        'youth', 'penalty', 'manual_adjustment', 'medical', 'reserve_auto_cover',
        'reserve_settlement',
    ),
    'free_agent_listings.origin': (
        'CONTRACT_EXPIRED', 'RELEASED', 'DRAFT_UNSELECTED', 'DRAFT_DECLINED', 'AUTO_GENERATED',
    ),
    'injury_treatments.plan': (
        'enhanced', 'specialist', 'aggressive',
    ),
    'player_awards.award_level': (
        'match', 'league', 'season', 'cup',
    ),
    'player_awards.award_type': (
        'match_mvp', 'league_team_of_season', 'league_best_fw', 'league_best_mf',
        'league_best_df', 'league_best_gk', 'league_golden_boot', 'league_playmaker',
        'league_golden_glove', 'league_golden_wall', 'cup_golden_boot', 'cup_playmaker',
        'cup_golden_glove', 'cup_golden_wall', 'season_best_player', 'season_best_fw',
        'season_best_mf', 'season_best_df', 'season_best_gk', 'season_golden_boot',
        'season_playmaker', 'season_golden_glove', 'season_golden_wall',
    ),
    'records.record_type': (
        'CAREER_GOALS', 'CAREER_ASSISTS', 'CAREER_APPEARANCES', 'CAREER_YELLOW_CARDS',
        'CAREER_RED_CARDS', 'CAREER_RATING', 'SEASON_GOALS', 'SEASON_ASSISTS', 'SEASON_RATING',
        'MATCH_GOALS', 'MATCH_ASSISTS', 'FASTEST_GOAL', 'YOUNGEST_SCORER', 'OLDEST_SCORER',
        'HAT_TRICKS', 'SCORING_STREAK', 'ASSIST_STREAK', 'SEASON_TEAM_GOALS',
        'SEASON_TEAM_GOALS_AGAINST', 'SEASON_TEAM_POINTS', 'SEASON_TEAM_WINS',
        'SEASON_CLEAN_SHEETS', 'BIGGEST_WIN_MARGIN', 'BIGGEST_DEFEAT_MARGIN',
        'MOST_GOALS_IN_MATCH', 'LONGEST_WIN_STREAK', 'LONGEST_UNBEATEN',
        'LONGEST_LOSING_STREAK',
    ),
    'team_training_plans.created_by': (
        'player', 'ai', 'default',
    ),
    'team_training_plans.mode': (
        'team', 'groups_2', 'groups_3',
    ),
    'team_training_plans.slot': (
        'morning', 'afternoon', 'evening',
    ),
    'team_training_plans.status': (
        'planned', 'locked', 'completed', 'missed',
    ),
    'training_results.slot': (
        'morning', 'afternoon', 'evening',
    ),
    'transfer_records.transfer_type': (
        'club_transfer', 'release', 'free_market_signing', 'renewal',
    ),
}

ADDED = {
    'free_agent_listings.origin': (
        'ACADEMY_RELEASED',
    ),
    'records.record_type': (
        'CAREER_PASSES', 'CAREER_KEY_PASSES', 'SEASON_PASSES', 'SEASON_KEY_PASSES',
        'MATCH_PASSES', 'MATCH_KEY_PASSES', 'CAREER_TACKLES', 'CAREER_INTERCEPTIONS',
        'CAREER_CLEARANCES', 'SEASON_TACKLES', 'SEASON_INTERCEPTIONS', 'SEASON_CLEARANCES',
        'MATCH_TACKLES', 'MATCH_INTERCEPTIONS', 'CAREER_SHOTS', 'CAREER_SHOTS_ON_TARGET',
        'SEASON_SHOTS', 'SEASON_SHOTS_ON_TARGET', 'MATCH_SHOTS', 'MATCH_SHOTS_ON_TARGET',
        'CAREER_SAVES', 'CAREER_CLEAN_SHEETS', 'SEASON_SAVES', 'MATCH_SAVES', 'CAREER_FOULS',
        'CAREER_OFFSIDES', 'SEASON_FOULS', 'SEASON_OFFSIDES', 'MATCH_FOULS', 'MATCH_OFFSIDES',
        'SEASON_TEAM_CLEAN_SHEETS',
    ),
}

DEFAULTS = {
    "team_training_plans.created_by": "player",
    "team_training_plans.mode": "team",
    "team_training_plans.status": "planned",
}


def _alter(key, values, default):
    table, column = key.split(".")
    op.alter_column(table, column, type_=sa.Enum(*values), existing_nullable=False,
                    server_default=default)


def upgrade():
    for key, previous in PREVIOUS.items():
        values = tuple(value.upper() for value in previous) + ADDED.get(key, ())
        default = DEFAULTS.get(key)
        _alter(key, values, default.upper() if default else None)


def downgrade():
    # MySQL DDL commits immediately. Check every narrowing before changing any
    # column and never silently discard an award, player or match record.
    for key, values in ADDED.items():
        table, column = key.split(".")
        query = sa.text(f"SELECT 1 FROM {table} WHERE {column} IN :values LIMIT 1")
        query = query.bindparams(sa.bindparam("values", expanding=True))
        if op.get_bind().scalar(query, {"values": values}):
            raise RuntimeError(f"Cannot downgrade while {key} uses newer values")
    for key, previous in PREVIOUS.items():
        _alter(key, previous, DEFAULTS.get(key))
