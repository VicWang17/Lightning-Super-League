"""Isolate pytest from both developer saves and application Redis keys."""
import os
from pathlib import Path
import shutil
import subprocess
import time

import pytest
import pytest_asyncio
from sqlalchemy.engine import make_url
from sqlalchemy.ext.asyncio import AsyncSession, create_async_engine
from sqlalchemy.pool import NullPool

# Set before importing app.config / dependencies. Never fall back to .env.
mysql = os.environ.get("TEST_DATABASE_URL")
redis = os.environ.get("TEST_REDIS_URL")
if mysql or redis:
    sql_url = make_url(mysql or "sqlite://")
    cache_url = make_url(redis or "redis://")
    if not (
        sql_url.drivername == "mysql+asyncmy"
        and sql_url.database == "lightning_sandbox"
        and sql_url.host == cache_url.host == "127.0.0.1"
        and cache_url.drivername == "redis"
        and sql_url.port and cache_url.port
        and not sql_url.query and not cache_url.query
    ):
        raise pytest.UsageError("Use scripts/sandbox test with a fresh MySQL and Redis pair")
os.environ["DATABASE_URL"] = mysql or "sqlite+aiosqlite:///:memory:"
os.environ["REDIS_URL"] = redis or "redis://127.0.0.1:1/0"

from app.models import Base  # noqa: E402


async def _create_schema(engine):
    async with engine.begin() as conn:
        await conn.run_sync(Base.metadata.create_all)


@pytest.fixture(scope="session", autouse=True)
def _isolated_cache(request):
    """Bare pytest uses SQLite + actual disposable Redis for integration tests."""
    if redis or not any("integration" in item.path.parts for item in request.session.items):
        yield
        return
    from app.core.cache import cache_redis
    from app.dependencies import redis_client
    container = subprocess.check_output(
        ["docker", "run", "--rm", "-d", "-p", "127.0.0.1::6379", "redis:7-alpine"],
        text=True, timeout=90,
    ).strip()
    try:
        address = subprocess.check_output(["docker", "port", container, "6379/tcp"], text=True).strip()
        host, port = address.rsplit(":", 1)
        if host != "127.0.0.1":
            raise pytest.UsageError("Expected a loopback-only Redis")
        for _ in range(50):
            pong = subprocess.run(["docker", "exec", container, "redis-cli", "ping"],
                                  capture_output=True, text=True)
            if pong.stdout.strip() == "PONG":
                break
            time.sleep(0.1)
        else:
            raise pytest.UsageError("Isolated Redis did not become ready")
        for client in (cache_redis, redis_client):
            client.connection_pool.connection_kwargs.update(port=int(port))
        yield
    finally:
        subprocess.run(["docker", "stop", container], check=True, capture_output=True)


@pytest.fixture(scope="session")
def _mysql_engine():
    if not mysql:
        return None
    # One schema per disposable test stack. NullPool never holds a connection
    # across the function-scoped asyncio event loops.
    return create_async_engine(mysql, poolclass=NullPool)


@pytest_asyncio.fixture
async def db_engine(_mysql_engine):
    if _mysql_engine is not None:
        yield _mysql_engine
        return
    engine = create_async_engine(os.environ["DATABASE_URL"])
    await _create_schema(engine)
    try:
        yield engine
    finally:
        await engine.dispose()


@pytest_asyncio.fixture
async def db(db_engine):
    """A service commit may release a savepoint, never the test transaction."""
    async with db_engine.connect() as conn:
        trans = await conn.begin()
        if conn.dialect.name == "sqlite":
            await conn.exec_driver_sql("BEGIN")
        try:
            async with AsyncSession(
                bind=conn, expire_on_commit=False, join_transaction_mode="create_savepoint"
            ) as session:
                yield session
        finally:
            await trans.rollback()


@pytest_asyncio.fixture(autouse=True)
async def _reset_cache_pool():
    """每个测试后断开缓存 Redis 连接池

    pytest-asyncio 每个测试一个 event loop，模块级 cache_redis 池中的连接
    绑定创建时的 loop，跨测试复用会报错；断开后下次使用时按当前 loop 重建。
    """
    yield
    from app.core.cache import cache_redis
    await cache_redis.connection_pool.disconnect()


@pytest.fixture(scope="session")
def go_simulator(tmp_path_factory):
    """Compile the checked-out Go code. Never run a stale checked-in executable."""
    root = Path(__file__).resolve().parents[2]
    go = shutil.which("go") or str(root / ".cache/go/bin/go")
    binary = tmp_path_factory.mktemp("go") / "jsonsimulate"
    subprocess.run([go, "build", "-o", str(binary), "./cmd/jsonsimulate"],
                   cwd=root / "match-engine", check=True)
    return binary


@pytest.fixture
def use_go_process(go_simulator, monkeypatch):
    from app.services import match_engine_client
    monkeypatch.setenv("MATCH_ENGINE_PROCESS_BINARY", str(go_simulator))
    monkeypatch.setattr(match_engine_client.get_match_engine_client(), "transport", "process")
