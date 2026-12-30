"""Reproducibility helpers. These are loaded only by the local sandbox CLI."""
from contextlib import contextmanager
from dataclasses import replace
import os
import random
from uuid import UUID

from sqlalchemy import event, String, text
from sqlalchemy.engine import make_url
from sqlalchemy.orm import Session

from app.config import get_settings
from app.core import formats
from app.core.utils import generate_uuid


def require_local():
    url = make_url(get_settings().DATABASE_URL)
    if not (os.getenv("ENV") == "dev" and url.drivername == "mysql+asyncmy"
            and url.host == "127.0.0.1" and url.port and url.database == "lightning_sandbox"
            and url.username == "sandbox" and not url.query):
        raise SystemExit("Use scripts/sandbox on a new, isolated world")


def use_calendar(name):
    if name == "draft28":
        # Only under a separate sandbox process. GAME-SCOPE §02 proposal A.
        config = formats.DEFAULT_FORMAT
        timeline = replace(config.season, total_days=28, playoff_days=(23, 25),
                           promotion_day=27, offseason_days=(27, 28))
        formats.DEFAULT_FORMAT = replace(config, season=timeline)
        formats.register_format(formats.DEFAULT_FORMAT)
    elif name != "current":
        raise ValueError(f"Unknown calendar: {name}")


@contextmanager
def deterministic(seed, step):
    """Repeat gameplay draws without making passwords, JWTs or Redis tokens predictable.

    Use a second stream for ORM IDs because Go seeds the match from fixture.id.
    No changes to the API's normal UUID factory. Never seed the process-wide OS RNG.
    """
    state = random.getstate()
    random.seed(f"{seed}/{step}")
    ids = random.Random(f"ids/{seed}/{step}")

    def assign_ids(session, flush_context, instances):
        for obj in session.new:
            column = obj.__table__.c.get("id")
            if (column is not None and isinstance(column.type, String) and obj.id is None
                    and column.default is not None
                    and getattr(column.default.arg, "__wrapped__", None) is generate_uuid):
                obj.id = str(UUID(int=ids.getrandbits(128), version=4))

    event.listen(Session, "before_flush", assign_ids)
    try:
        yield
    finally:
        event.remove(Session, "before_flush", assign_ids)
        random.setstate(state)


async def load_config(db):
    row = (await db.execute(text("SELECT seed, calendar, all_ai FROM sandbox_run"))).one()
    use_calendar(row.calendar)
    return row
