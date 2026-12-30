"""Measure a single finite trial round. Never starts games or submits commands."""
import argparse
import asyncio
import json
from math import ceil
import os
from pathlib import Path
import time

import httpx


def percentile(xs, q):
    return round(sorted(xs)[ceil(len(xs)*q) - 1], 2) if xs else None


async def main(args):
    games = [json.loads(row) for row in args.manifest.read_text().splitlines() if row.startswith("{")]
    if not games or len({g["start_ms"] for g in games}) != 1 or any(g["speed"] != 1 for g in games):
        raise ValueError("expected simultaneous 1x launch")
    if len(set(g["fixture"] for g in games)) != len(games):
        raise ValueError("duplicate fixtures")
    started = games[0]["start_ms"]
    # The shell may launch this probe during the shared warm-up window.
    # A 425 before kickoff is intentional and is not downtime.
    await asyncio.sleep(max(0, started / 1000 - time.time() + 0.05))
    prior = {}
    deadline = started + 6_000_000
    args.out.parent.mkdir(parents=True, exist_ok=True)
    lock = asyncio.Semaphore(12)
    transport = httpx.AsyncHTTPTransport(uds=os.environ["LSL_PITCH_SOCKET"])
    async with httpx.AsyncClient(transport=transport, base_url="http://pitch", timeout=5, trust_env=False) as client:
        async def sample(game):
            async with lock:
                before_ms = time.time_ns() / 1e6
                response = await client.get("/games/" + game["trial"])
                end_ms = time.time_ns() / 1e6
                response.raise_for_status()
                body = response.json()
                frame = body["frame"]
                assert body["info"]["match_id"] == game["fixture"]
                tick, seq = frame["tick"], frame["seq"]
                last_tick, last_seq = prior.get(game["trial"], (0, 0))
                assert tick >= last_tick and seq >= last_seq
                assert tick <= (end_ms - started)*body["info"]["hz"] / 1000 + 1
                prior[game["trial"]] = (tick, seq)
                lag_ms = before_ms - started - tick*1000 / body["info"]["hz"]
                return frame, end_ms - before_ms, max(0, lag_ms)

        with args.out.open("x") as out:
            while time.time() * 1000 <= deadline:
                elapsed = round((time.time()*1000 - started)/1000, 3)
                try:
                    results = await asyncio.gather(*(sample(g) for g in games), return_exceptions=True)
                    for row in results:
                        if isinstance(row, BaseException):
                            raise row
                    times = [row[1] for row in results]
                    lags = [row[2] for row in results if row[0]["stage"] != "finished"]
                    stages = [row[0]["stage"] for row in results]
                    record = dict(elapsed=elapsed, games=len(games),
                                  stages={k: stages.count(k) for k in sorted(set(stages))},
                                  latency_p50_ms=percentile(times, .50), latency_p95_ms=percentile(times, .95),
                                  lag_p50_ms=percentile(lags, .50), lag_p95_ms=percentile(lags, .95),
                                  lag_max_ms=percentile(lags, 1.0))
                except httpx.HTTPError as exc:
                    record = dict(elapsed=elapsed, interruption=type(exc).__name__)
                print(json.dumps(record), file=out, flush=True)
                print(record, flush=True)
                if record.get("stages", {}).get("finished") == len(games):
                    return
                await asyncio.sleep(2 if "interruption" in record else args.interval)
    raise RuntimeError("round exceeded 100 minutes")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--interval", type=float, default=15)
    asyncio.run(main(parser.parse_args()))
