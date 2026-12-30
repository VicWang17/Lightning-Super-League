"""Operations on one explicitly configured local sandbox. No schema reset path."""
import argparse
import asyncio
import json
import os
from pathlib import Path
import signal
import subprocess
import time
from urllib.request import urlopen

from sqlalchemy import text

from app.core.cache import cache_redis
from app.dependencies import engine
from scripts.sandbox_support import require_local


ROOT = Path(__file__).resolve().parents[2]


def probe():
    for port_var, path, ok in (
        ("BACKEND_PORT", "/health/db", "healthy"),
        ("BACKEND_PORT", "/health/redis", "healthy"),
        ("MATCH_ENGINE_PORT", "/health", "ok"),
        ("FRONTEND_PORT", "/", "html"),
    ):
        url = f"http://127.0.0.1:{int(os.environ[port_var])}{path}"
        with urlopen(url, timeout=4) as response:
            payload = response.read()
            if ok == "html":
                if b'id="root"' not in payload:
                    raise RuntimeError(f"Not the game UI at {url}")
            elif json.loads(payload).get("status") != ok:
                raise RuntimeError(f"Unhealthy service at {url}")


async def check():
    try:
        async with engine.connect() as conn:
            made = await conn.scalar(text("SELECT COUNT(*) FROM sandbox_run"))
            blocked = await conn.scalar(text("SELECT COUNT(*) FROM event_queues WHERE status IN ('failed','processing')"))
            busy = await conn.scalar(text("SELECT IS_USED_LOCK('sandbox_worker')"))
            if made != 1 or not await cache_redis.ping() or blocked:
                raise RuntimeError(f"Inspect world metadata, Redis, or {blocked} unresolved events")
        from scripts.sandbox_storage import storage_headroom
        free = await storage_headroom()
        await asyncio.to_thread(probe)
        print(json.dumps(dict(docker_free_mib=free, mysql="ok", redis="ok", api="ok", web="ok", engine="ok",
                              consumer="running" if busy else "stopped")))
    finally:
        await cache_redis.aclose()
        await engine.dispose()


async def copy_world(action, name):
    # Hold the same lock as both worker modes throughout the consistent dump
    # or empty-target restore. Disconnect also releases it on interruption.
    try:
        async with engine.connect() as conn:
            if not await conn.scalar(text("SELECT GET_LOCK('sandbox_worker',0)")):
                raise SystemExit("Stop the worker or wait for advance to finish before copying.")
            try:
                if action == "compact":
                    from scripts.sandbox_storage import compress_tables
                    if await conn.scalar(text("SELECT COUNT(*) FROM sandbox_run")) != 1 or not await conn.scalar(
                            text("SELECT COUNT(*) FROM game_clock_states WHERE mode IN ('paused','step')")):
                        raise SystemExit("Pause the sandbox before compressing.")
                    await compress_tables(conn)
                    return
                copied = subprocess.run([str(ROOT / "scripts/world-copy"), action, name], cwd=ROOT)
                if copied.returncode:
                    raise SystemExit(copied.returncode)
            finally:
                await conn.execute(text("SELECT RELEASE_LOCK('sandbox_worker')"))
    finally:
        await engine.dispose()


def play():
    """Supervise only our own loopback services, keeping Docker data on exit."""
    children = []
    def stop(*_):
        raise KeyboardInterrupt()
    signal.signal(signal.SIGTERM, stop)
    try:
        for role in ("engine", "api", "web"):
            children.append(subprocess.Popen([str(ROOT / "scripts/sandbox"), role],
                                             cwd=ROOT, start_new_session=True))
        until = time.monotonic() + 90
        while time.monotonic() < until:
            if any(child.poll() is not None for child in children):
                raise SystemExit("A local server exited. Check ports and dependencies.")
            try:
                probe()
                break
            except (OSError, RuntimeError):
                time.sleep(0.4)
        else:
            raise SystemExit("Local service health checks timed out")
        children.append(subprocess.Popen([str(ROOT / "scripts/sandbox"), "worker"],
                                         cwd=ROOT, start_new_session=True))
        print("Local game http://127.0.0.1:" + os.environ["FRONTEND_PORT"], flush=True)
        while all(child.poll() is None for child in children):
            time.sleep(0.5)
        raise SystemExit("Service stopped. Check the console before restarting.")
    except KeyboardInterrupt:
        pass
    finally:
        signal.signal(signal.SIGTERM, signal.SIG_IGN)
        for child in reversed(children):
            if child.poll() is not None:
                continue
            os.killpg(child.pid, signal.SIGTERM)
            try:
                child.wait(timeout=180)
            except subprocess.TimeoutExpired:
                os.killpg(child.pid, signal.SIGKILL)
                child.wait()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=("doctor", "play", "save", "restore", "compact"))
    parser.add_argument("name", nargs="?")
    args = parser.parse_args()
    require_local()
    if args.action == "doctor":
        asyncio.run(check())
    elif args.action == "play":
        play()
    elif args.action == "compact" or args.name:
        asyncio.run(copy_world(args.action, args.name))
    else:
        parser.error("Provide a unique local snapshot name")
