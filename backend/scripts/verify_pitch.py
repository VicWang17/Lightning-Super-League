"""Compare finished pitch broadcasts, not samples of their visible score.

Usage: python -m scripts.verify_pitch --dir <pitch dir> --a one --b fast
       --clock <observer jsonl> --out <report json>
"""
import argparse
from collections import Counter
from hashlib import sha256
import json
import math
from pathlib import Path
import re
from zlib import crc32


def require(ok, message):
    if not ok:
        raise ValueError(message)


def checkpoint(path):
    raw = path.read_bytes()
    obj = json.loads(raw)
    # Go writes one compact envelope with the original byte sequence as Record.
    marker = b',"Record":'
    pos = raw.index(marker) + len(marker)
    data = raw[pos:-1]
    record = obj["Record"]
    require(crc32(data) == obj["Check"], f"checkpoint checksum {path}")
    require(record["Format"] == 1 and path.stem == record["Trial"], f"identity {path}")
    body = record["Match"]
    key = b',"Match":'
    digest = sha256(data[data.index(key) + len(key):-1]).hexdigest()
    return body, record["Speed"], record["Started"], digest


def audit_game(game):
    fid = game["ID"]
    log = game["Events"]
    require(game["Stage"] == "finished" and log[-1]["kind"] == "end", fid + " missing final whistle")
    require(log[0]["kind"] == "start" and log[0]["tick"] == 0, fid + " opening")
    require(log[-1]["tick"] == game["Tick"], fid + " final tick")
    require(len({p["ID"] for p in game["Players"]}) == len(game["Players"]), fid + " duplicate player")
    scores, subs, prior = [0, 0], [0, 0], 0
    half = second = None
    goals = [0, 0]
    for seq, e in enumerate(log, 1):
        require(e["seq"] == seq and e["tick"] >= prior and e["text"], f"{fid} event {seq}")
        prior = e["tick"]
        kind = e["kind"]
        if kind == "goal":
            require(e["side"] in (0, 1), fid + " goal side")
            scores[e["side"]] += 1
            goals[0 if e["stage"] == "first" else 1] += 1
        if kind == "sub":
            subs[e["side"]] += 1
        require(e["score"] == scores, f"{fid} score {seq}")
        if kind == "half":
            require(half is None and 30000 <= prior <= 31500, fid + " half")
            half = prior
        if kind == "start" and e["stage"] == "second":
            second = prior
    require(second is not None and half is not None and second - half == 6000, fid + " break")
    if game["Result"] == "regular":
        require(30000 <= prior - second <= 31500, fid + " second")
    require(scores == game["Score"], fid + " goals")
    for side, club in enumerate(game["Teams"]):
        require(club["Count"] == subs[side] <= 3, fid + " substitutions")
        require(not club["Pending"], fid + " unresolved command")
        for slot, i in enumerate(club["Slots"]):
            if i >= 0:
                p = game["Players"][i]
                require(p["Status"] == "playing" and p["Side"] == side and p["Slot"] == slot, fid + " lineup")
    return half, goals


def percentile(values, q):
    return sorted(values)[math.ceil(q * len(values)) - 1] if values else None


def summarize_clock(path, total):
    rows = [json.loads(line) for line in path.read_text().splitlines()]
    pre = [r for r in rows if r["elapsed"] < 0]
    active = [r for r in rows if r["elapsed"] >= 0 and "games" in r]
    require(all(r["games"] == total and sum(r["stages"].values()) == total for r in active), "missing probes")
    require(rows[-1].get("stages") == {"finished": total}, "unfinished round")
    return dict(samples=len(active), requests=total * len(active), warmup_probes=len(pre),
                interruptions=[r for r in rows if r["elapsed"] >= 0 and "interruption" in r],
                last_sample_s=rows[-1]["elapsed"],
                p95_of_batch_p95_ms=percentile([r["latency_p95_ms"] for r in active], .95),
                worst_observed_lag_ms=max(r["lag_max_ms"] or 0 for r in active),
                worst_batch_p95_lag_ms=max(r["lag_p95_ms"] or 0 for r in active))


def compare(root, group, other, count, clock=None):
    for name in (group, other):
        if name:
            require(re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_-]{0,42}", name), "bad group name")
            require(len(list(root.glob(name + "-[0-9][0-9][0-9].json"))) == count, name + " size")
    fixtures, teams, starts = set(), set(), set()
    matches, kinds, methods, versions = [], Counter(), Counter(), Counter()
    compared = 0
    for i in range(1, count + 1):
        game, speed, start, digest = checkpoint(root / f"{group}-{i:03}.json")
        require(speed == 1, "expected unaccelerated reference")
        starts.add(start)
        half, goals = audit_game(game)
        fixtures.add(game["ID"])
        teams.update(t["ID"] for t in game["Teams"])
        if other:
            copy, speed2, _, digest2 = checkpoint(root / f"{other}-{i:03}.json")
            require(speed2 > 1 and digest == digest2 and copy == game, f"state differs {i}")
            compared += 1
        events = game["Events"]
        kinds.update(e["kind"] for e in events)
        versions[game["Version"]] += 1
        methods[game["Result"]] += 1
        matches.append(dict(index=i, fixture=game["ID"], score=game["Score"], goals_by_period=goals,
                            half_tick=half, ticks=game["Tick"], events=len(events), sha256=digest,
                            orders=sum(len(t["Handled"]) for t in game["Teams"])))
    require(len(starts) == 1 and len(fixtures) == count and len(teams) == 2 * count, "non-unique launch")
    return dict(group=group, comparison=other, version=versions, matches=count, teams=len(teams),
                started_ns=starts.pop(), same_entire_match=compared, hz=20, break_ticks=6000, methods=methods,
                goals=kinds["goal"], events=kinds.total(), events_by_type=kinds,
                seconds=[min(m["ticks"] for m in matches) / 20, max(m["ticks"] for m in matches) / 20],
                clock=summarize_clock(clock, count) if clock else None, games=matches)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", required=True, type=Path)
    parser.add_argument("--a", required=True)
    parser.add_argument("--b")
    parser.add_argument("--count", type=int, default=128)
    parser.add_argument("--clock", type=Path)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    result = compare(args.dir, args.a, args.b, args.count, args.clock)
    args.out.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n")
    print({k: v for k, v in result.items() if k != "games"})

