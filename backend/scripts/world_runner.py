"""Operate the isolated, persistent world through the same queue as SeasonService."""
import argparse
import asyncio
import json
import signal
import time
from datetime import datetime
from pathlib import Path

from sqlalchemy import text

from app.core.cache import cache_redis
from app.core.clock import clock
from app.dependencies import AsyncSessionLocal, engine
from app.services.game_clock_state import GameClockStateService
from app.services.simulation_runner import SimulationRunner
from scripts.sandbox_support import deterministic, load_config, require_local


def emit(data):
    print(json.dumps(data, ensure_ascii=False, default=str), flush=True)


async def operate(args, *, source=None):
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGINT, signal.SIGTERM):
        loop.add_signal_handler(sig, stop.set)
    async with AsyncSessionLocal() as db:
        settings = await load_config(db)
        shared = GameClockStateService(db)
        runner = SimulationRunner(db, clock, shared)
        if source is not None:
            from app.services.season_service import SeasonService
            runner.service = SeasonService(db, final_source=source)
        if args.action == 'status':
            emit(await runner.status())
            return
        if args.action in ('pause', 'resume'):
            if args.action == 'resume' and args.speed <= 0:
                raise SystemExit('Speed must be positive')
            await shared.set_mode('paused' if args.action == 'pause' else 'turbo', args.speed)
            await db.commit()
            emit(await shared.status())
            return
        if not await cache_redis.ping():
            raise RuntimeError('Redis unavailable')
        # MySQL connection stays checked out across the game service's commits.
        async with engine.connect() as lease:
            if not await lease.scalar(text("SELECT GET_LOCK('sandbox_worker',0)")):
                raise SystemExit('Another worker is running in this world')
            try:
                await consume(args, db, runner, settings, stop)
            finally:
                await lease.execute(text("SELECT RELEASE_LOCK('sandbox_worker')"))


async def consume(args, db, runner, settings, stop):
    stepped = args.action == 'advance'
    if stepped and not (args.events or args.until or args.seasons):
        raise SystemExit('Choose --events N, --until YYYY-MM-DDTHH:MM or --seasons N')
    if stepped and (await runner.shared_clock.status())['mode'] not in ('step', 'paused'):
        raise SystemExit('Pause continuous time before stepping.')
    if args.out:
        from scripts.world_audit import audit
        args.out.mkdir(parents=True, exist_ok=True)
        await audit(db, args.out, 'start')
    ended = processed = 0
    started = time.monotonic()
    from scripts.sandbox_storage import storage_headroom
    next_check = 0
    while not stop.is_set():
        if time.monotonic() >= next_check:
            await storage_headroom()
            next_check = time.monotonic() + 30
        if await db.scalar(text("SELECT COUNT(*) FROM event_queues WHERE status IN ('failed','processing')")):
            raise RuntimeError("Unresolved queue entries. Inspect before continuing.")
        event = await runner.next_pending_event()
        if not event:
            raise RuntimeError('No pending events')
        now = await runner.current_now()
        if not stepped and (event.scheduled_at > now
                            or (await runner.shared_clock.status())['mode'] in ('paused','step')):
            await db.rollback()
            await asyncio.sleep(0.5)
            continue
        if args.until and event.scheduled_at > args.until:
            if args.until < now:
                raise ValueError('Cannot rewind the world')
            await runner.shared_clock.freeze_at(args.until)
            await db.commit()
            break
        if stepped:
            await runner.shared_clock.freeze_at(max(event.scheduled_at, now))
            await db.commit()
        event_id, kind, when = event.id, event.event_type, event.scheduled_at
        before = time.monotonic()
        with deterministic(settings.seed, event_id):
            batch = await runner.process_due_events(max_events=1)
        if batch.processed != 1:
            raise RuntimeError(f'Failed to consume due event {event_id}')
        item = batch.results[0]
        processed += 1
        ended += batch.season_ends
        record = dict(id=event_id, event=kind, at=when.isoformat(),
                      seconds=round(time.monotonic()-before, 3),
                      fixtures=item.get("fixtures_processed"))
        if kind not in ('match_result_notification', 'ai_transfer_offer_response'):
            emit(record)
        if args.out:
            with (args.out / "events.jsonl").open("a") as log:
                log.write(json.dumps(record) + "\n")
            if kind in ("season_end", "training_day", "match_day", "season_finance_closed",
                        "promotion_relegation", "wages_paid", "ai_transfer_market_scan",
                        "season_start", "season_finance_initialized"):
                await audit(db, args.out, f"{event_id:06}_{kind}")
        if (args.events and processed >= args.events) or (args.seasons and ended >= args.seasons):
            break
    emit(dict(processed=processed, ended=ended, seconds=round(time.monotonic()-started, 2)))
    emit(await runner.status())


async def main(args):
    require_local()
    try:
        await operate(args)
    finally:
        await cache_redis.aclose()
        await engine.dispose()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument('action', choices=('advance','worker','pause','resume','status'))
    parser.add_argument('--speed', type=float, default=1)
    group = parser.add_mutually_exclusive_group()
    group.add_argument('--events', type=int)
    group.add_argument('--seasons', type=int)
    group.add_argument('--until', type=datetime.fromisoformat)
    parser.add_argument('--out', type=Path)
    args = parser.parse_args()
    if args.until and args.until.tzinfo:
        parser.error("Use a game calendar timestamp without a timezone")
    if args.action != "advance" and (args.until or args.events or args.seasons):
        parser.error("Only advance accepts stop conditions")
    if args.events is not None and args.events < 1 or args.seasons is not None and args.seasons < 1:
        parser.error("Counts must be positive")
    asyncio.run(main(args))
