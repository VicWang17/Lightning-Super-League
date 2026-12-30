"""Rebuild the anonymous reports. Pass two raw directories, reference first, or
run with no arguments to check and resummarize the adjacent compressed records."""
import csv
import gzip
import json
import sys
from collections import defaultdict
from pathlib import Path
from statistics import mean, stdev

out = Path(__file__).resolve().parent
args = [Path(x) for x in sys.argv[1:]]
if len(args) not in (0, 2):
    raise SystemExit("review.py [pitch5_raw pitch6_raw]")


def read(file, ref=False):
    name = ("previous-" if ref else "") + file
    archive = out / (name + ".gz")
    if args:
        raw = (args[0 if ref else 1] / file).read_bytes()
        archive.write_bytes(gzip.compress(raw, mtime=0))
    else:
        raw = gzip.decompress(archive.read_bytes())
    return ([json.loads(line) for line in raw.splitlines()]
            if file.endswith(".jsonl") else json.loads(raw))


def save(name, data):
    with (out / name).open("w", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=list(data[0]), lineterminator="\n")
        writer.writeheader()
        writer.writerows(data)


def interval(values):
    mu = mean(values)
    half = (2.04 if len(values) == 32 else 2.0) * stdev(values) / len(values)**.5
    return tuple(round(x, 3) for x in [mu, mu-half, mu+half])


def score(rows):
    return mean(r["Goals"]-r["Against"] for r in rows)


def groups(name, prev=False):
    arms = defaultdict(lambda: defaultdict(list))
    for row in read(name+".jsonl", prev):
        arms[row["Arm"]][row["Pair"]].append(row)
    table = []
    for arm, trials in arms.items():
        assert all(sorted(g["Side"] for g in v)==[0, 1] for v in trials.values())
        rows = [g for pair in trials.values() for g in pair]
        gd, lo, hi = interval([score(pair) for pair in trials.values()])
        wins = sum(r["Goals"]>r["Against"] for r in rows)
        draws = sum(r["Goals"]==r["Against"] for r in rows)
        record = dict(arm=arm, pairs=len(trials), wins=wins, draws=draws,
                      losses=len(rows)-wins-draws, gd=gd, low=lo, high=hi)
        for key in ("Goals","Against","Shots","Conceded","Passes","Complete","Crosses",
                    "Behind","HighRegain","Offside","Fouls","Possession","Fitness","Metres"):
            record[key] = round(mean(r[key] for r in rows),3)
        table.append(record)
    save(("previous-" if prev else "")+name+".csv",table)
    return arms


panel5, panel6 = groups("panel", True), groups("panel")
assert panel5.keys()==panel6.keys() and len(panel6)==21
delta = []
for arm, block in panel6.items():
    assert sorted(block)==sorted(panel5[arm])==list(range(142801,142865))
    diff = [score(block[k])-score(panel5[arm][k]) for k in block]
    effect, low, high = interval(diff)
    delta.append(dict(arm=arm,gd_change=effect,low=low,high=high))
save("changes.csv",delta)

compact = groups("compactness")
checks = []
for rival in ("base", "press"):
    ref = compact[f"all.0-{rival}"]
    assert sorted(ref) == list(range(159301,159365))
    for width in (1,2):
        changed = compact[f"all.{width}-{rival}"]
        mu, lo, hi = interval([score(changed[k])-score(ref[k]) for k in ref])
        checks.append(dict(rival=rival, compactness=width, delta=mu, low=lo, high=hi))
save("compact-changes.csv", checks)

pressure = groups("pressure")
bypass = groups("bypass")
assert sum(len(r)*2 for r in pressure.values())==2304
assert sum(len(r)*2 for r in bypass.values())==2304
effects = []
for bit, name in enumerate(("press","line","marking","offside")):
    values = []
    for pair in range(109301,109333):
        values.append(mean(score(pressure[f"defence.{m+(1<<bit):02d}"][pair])
                           -score(pressure[f"defence.{m:02d}"][pair])
                           for m in range(16) if not m & (1<<bit)))
    mu, low, high = interval(values)
    effects.append(dict(instruction=name,gd=mu,low=low,high=high))
save("effects.csv", effects)

old, new = read("flow.json",True),read("flow.json")
assert len(old)==len(new)==128
assert all(not row["DuplicateMarks"] for row in new)
def aggregate(rows):
    return {k: (max if k in ("Longest","MaxPair","MaxFreeReverse") else sum)(r[k] for r in rows)
            for k in rows[0] if not k.startswith("Example")}

shots=read("shots.jsonl")
decisions=read("decisions.json")
assert len(shots)==256 and len(decisions)==128
for pair,row in enumerate(new):
    sides=[r for r in shots if r["Pair"]==pair]
    assert sorted(r["Side"] for r in sides)==[0,1]
    assert row["Shot"]==decisions[pair]["Attempts"]==sum(s["Shots"] for s in sides)
    assert row["Goals"]==decisions[pair]["Goals"]==sum(s["Goals"] for s in sides)
    assert row["Headers"]==decisions[pair]["Headers"]
    assert row["HeadShot"]+row["HeadLayoff"]+row["HeadClear"]==row["Headers"]
result = dict(previous=aggregate(old), current=aggregate(new), decisions=aggregate(decisions),
              keeper={k:sum(s[k] for s in shots) for k in ("Saves","SavedWide","SavedFrame","OnGoalSave","Unresolved")})
(out/"totals.json").write_text(json.dumps(result,indent=2)+"\n")
print("128 fixture pairs, 2688 matched panel pairs and 4608 defensive / escape trials plus 768 compactness trials checked")

