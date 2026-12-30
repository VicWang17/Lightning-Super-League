"""Rebuild all tables from anonymous evidence. Optional argument is the raw run directory."""
from collections import defaultdict
import csv
import gzip
import json
from math import sqrt
from pathlib import Path
from statistics import mean, stdev
import sys

HERE = Path(__file__).resolve().parent


def write(name, rows):
    with (HERE / f"{name}.csv").open("w", newline="") as f:
        out = csv.DictWriter(f, fieldnames=list(rows[0]))
        out.writeheader()
        out.writerows(rows)


def archive(source):
    for version, tag in [(8, "start8"), (9, "round9")]:
        for file, name in [(f"{tag}/traces", "shots"), (f"pairs/paired{version}", "paired")]:
            data = (source / f"{file}.json").read_bytes()
            (HERE / f"{name}{version}.json.gz").write_bytes(gzip.compress(data, mtime=0))
    for f in ["panel", "compactness", "finish"]:
        path = source / ("extras" if f == "finish" else "panel9") / f"{f}.jsonl"
        (HERE / (f + ".jsonl.gz")).write_bytes(gzip.compress(path.read_bytes(), mtime=0))
    groups = {}
    for k in ("ref8", "no_edge", "no_early", "random_side", "no_first", "pilot",
              "round9", "old_kick", "old_decision", "old_guard"):
        games = json.loads((source / k / "box.json").read_bytes())
        groups[k] = [{field: g[field] for field in
                      ("Fixture", "Shots", "OnTarget", "Goals", "FirstTime", "Looks",
                       "Finish", "Lost", "LayOff", "Screened", "Narrow", "Long")} for g in games]
    (HERE / "fixtures.json.gz").write_bytes(gzip.compress(json.dumps(groups).encode(), mtime=0))


def read(k):
    with gzip.open(HERE / (k + ".json.gz"), "rt") as f:
        return json.load(f)


def shooting():
    tests = read("fixtures")
    totals = []
    for arm, games in tests.items():
        assert len(games) == 128
        totals.append(dict(Arm=arm, **{k: sum(r[k] for r in games)
                                       for k in games[0] if k != "Fixture"}))
    write("variants", totals)
    by_range = []
    for v in (8, 9):
        shots = read(f"shots{v}")
        paired = {(r["Game"], r["Tick"]): r for r in read(f"paired{v}")}
        assert len(shots) == sum(x["Shots"] for x in tests["ref8" if v == 8 else "round9"])
        for a in shots:
            pair = paired.get((a["Game"], a["Tick"]))
            if pair:
                assert (pair["Old" if v == 8 else "New"] == "goal") == a["Goal"]
            else:
                assert a["Path"] == "immediate" and a["Result"] == "receive"
            if v == 9:
                assert a["Credited"] == (a["Goal"] or a["Save"] and a["Path"] == "in")
                assert not a["Hold"] or a["Contact"] >= a["React"]
        for lo, hi in [(0, 6), (6, 8), (8, 10), (10, 100), (0, 100)]:
            group = [x for x in shots if lo <= x["Distance"] < hi]
            subset = [x for x in paired.values() if lo <= x["Distance"] < hi]
            saves = sum(x["Save"] and x["Path"] == "in" for x in group)
            goals = sum(x["Goal"] for x in group)
            by_range.append(dict(Version=v, Min=lo, Max=hi, Shots=len(group), Goals=goals,
                                 OriginalTarget=sum(a["Credited"] for a in group),
                                 ActualTarget=saves+goals, Saves=saves,
                                 Pairs=len(subset), OldGoals=sum(x["Old"] == "goal" for x in subset),
                                 NewGoals=sum(x["New"] == "goal" for x in subset)))
    write("distance", by_range)


def tactics():
    results, effects = [], []
    for name, n in [("panel", 21), ("compactness", 6), ("finish", 10)]:
        groups = defaultdict(dict)
        with gzip.open(HERE / (name + ".jsonl.gz"), "rt") as f:
            for line in f:
                row = json.loads(line)
                key = (row["Pair"], row["Side"])
                seq = groups[row["Arm"]]
                assert key not in seq and not row["Unresolved"]
                row["GD"] = row["Goals"] - row["Against"]
                seq[key] = row
        assert len(groups) == n
        fields = ("GD", "Goals", "Against", "Shots", "Conceded", "Target", "HighRegain",
                  "Behind", "Offside", "Fitness", "CloseShots", "CloseAgainst",
                  "FromRegain", "RivalRegainShots", "ImmediateShots", "RivalImmediateShots")
        for arm, games in groups.items():
            assert len(games) == 128
            values = list(games.values())
            stats = {k: round(mean(x[k] for x in values), 4) if k in values[0] else "" for k in fields}
            results.append(dict(Study=name, Arm=arm, **stats))
        comparisons = {
            "panel": [("press-base", "base-base"), ("defensive_line_height", "base-base"),
                      ("pressing_intensity", "base-base"), ("marking_strategy", "base-base"),
                      ("offside_trap", "base-base"), ("direct.F02-press", "direct.F01-press")],
            "compactness": [(f"all.{q}-{r}", f"all.0-{r}") for r in ("base", "press") for q in (1, 2)],
            "finish": [("F02.base.1", "F01.base.1"), ("F02.direct.1", "F01.direct.1"),
                       ("F01.direct.1", "F01.base.1"), ("F02.direct.1", "F02.base.1"),
                       ("shoot.4", "shoot.0")],
        }
        for a, b in comparisons[name]:
            left, right = groups[a], groups[b]
            assert left.keys() == right.keys()
            seeds = sorted({seed for seed, side in left})
            assert len(seeds) == 64
            for k in fields:
                if k not in values[0]:
                    continue
                diffs = [mean(left[s, i][k]-right[s, i][k] for i in (0, 1)) for s in seeds]
                mu = mean(diffs)
                width = 2*stdev(diffs)/sqrt(len(diffs))
                effects.append(dict(A=a, B=b, Field=k, Delta=round(mu, 4),
                                    Low=round(mu-width, 4), High=round(mu+width, 4)))
    write("tactics", results)
    write("effects", effects)


if __name__ == "__main__":
    if len(sys.argv) > 1:
        archive(Path(sys.argv[1]))
    shooting()
    tactics()
