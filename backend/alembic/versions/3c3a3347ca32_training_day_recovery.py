"""Persist a single daily recovery receipt, independent of individual slots."""
from alembic import op
import sqlalchemy as sa

revision = "3c3a3347ca32"
down_revision = "8fd21b6a40ce"
branch_labels = None
depends_on = None


def upgrade():
    op.create_table(
        "training_day_settlements",
        sa.Column("id", sa.String(36), primary_key=True),
        sa.Column("created_at", sa.DateTime(), nullable=False),
        sa.Column("updated_at", sa.DateTime(), nullable=False),
        sa.Column("deleted_at", sa.DateTime()),
        sa.Column("season_id", sa.String(36), sa.ForeignKey("seasons.id", ondelete="CASCADE"), nullable=False),
        sa.Column("season_day", sa.Integer(), nullable=False),
        sa.UniqueConstraint("season_id", "season_day", name="uq_training_day"),
    )


def downgrade():
    op.drop_table("training_day_settlements")
