"""Restore unmigrated snapshot and treatment columns without losing existing rows."""
from alembic import op
import sqlalchemy as sa

revision = "d5a712750bea"
down_revision = "3c3a3347ca32"
branch_labels = None
depends_on = None


def upgrade():
    inspector = sa.inspect(op.get_bind())
    snapshots = {c["name"] for c in inspector.get_columns("youth_academy_snapshots")}
    treatments = {c["name"] for c in inspector.get_columns("injury_treatments")}
    if "extra_data" not in snapshots:
        op.add_column("youth_academy_snapshots", sa.Column("extra_data", sa.JSON(), nullable=True))
    if "deleted_at" not in treatments:
        op.add_column("injury_treatments", sa.Column("deleted_at", sa.DateTime(), nullable=True))
    if "updated_at" not in treatments:
        op.add_column("injury_treatments", sa.Column("updated_at", sa.DateTime(), nullable=True))
        op.execute("UPDATE injury_treatments SET updated_at = COALESCE(created_at, CURRENT_TIMESTAMP)")
        op.alter_column("injury_treatments", "updated_at", existing_type=sa.DateTime(), nullable=False)


def downgrade():
    op.drop_column("injury_treatments", "updated_at")
    op.drop_column("injury_treatments", "deleted_at")
    op.drop_column("youth_academy_snapshots", "extra_data")
