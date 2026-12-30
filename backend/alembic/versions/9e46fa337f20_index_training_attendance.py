"""Cover the daily attendance and rolling training history queries."""
from alembic import op

revision = "9e46fa337f20"
down_revision = "d5a712750bea"
branch_labels = None
depends_on = None

INDEX = "ix_training_results_day_attendance"
PREVIOUS = "ix_training_results_season_id"


def upgrade():
    op.create_index(INDEX, "training_results", [
        "season_id", "season_day", "team_id", "player_id", "training_item_id", "plan_id",
    ])
    # The new index also supports the season FK. Keeping the original
    # one made MySQL read every training snapshot for seven-day totals.
    op.drop_index(PREVIOUS, table_name="training_results")


def downgrade():
    op.create_index(PREVIOUS, "training_results", ["season_id"])
    op.drop_index(INDEX, table_name="training_results")
