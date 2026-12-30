"""Recompute the tables using only anonymized, per-match observations."""
from collections import defaultdict
from pathlib import Path
import csv
import gzip
import json
from math import sqrt
from statistics import mean, stdev

HERE = Path(__file__).resolve().parent


def read(name):
    with gzip.open(HERE / (name + ".json.gz"), "rt") as f:
        return json.load(f)


def totals(rows):
    assert len(rows) == 128
    return {key: sum(x[key] for x in rows) for key in rows[0]
            if key not in ("Fixture", "Examples", "Other", "MaxRestart")}


def write(name, rows):
    with (HERE / name).open("w", newline="") as out:
        writer = csv.DictWriter(out, fieldnames=list(rows[0]), lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)


def study(name, count):
    groups = defaultdict(dict)
    with gzip.open(HERE / (name + ".jsonl.gz"), "rt") as f:
        for line in f:
            x = json.loads(line)
            arm, key = x["Arm"], (x["Pair"], x["Side"])
            assert key not in groups[arm]
            groups[arm][key] = x
    assert len(groups) == count
    results = []
    for arm, games in groups.items():
        assert len(games) == 128
        rows = list(games.values())
        gd = [r["Goals"] - r["Against"] for r in rows]
        row = dict(Arm=arm, N=len(rows), W=sum(d > 0 for d in gd), D=gd.count(0),
                   L=sum(d < 0 for d in gd), GD=round(mean(gd), 4))
        for field in ("Goals", "Against", "Shots", "Conceded", "HighRegain", "Complete", "Fitness"):
            row[field] = round(mean(r[field] for r in rows), 4)
        results.append(row)
    write(name + ".csv", results)
    return groups


def paired(groups, a, b):
    # Average the two home/away directions before estimating standard errors.
    assert groups[a].keys() == groups[b].keys()
    seeds = sorted(set(seed for seed, _ in groups[a]))
    assert len(seeds) == 64
    for field in ("GD", "Shots", "Conceded", "HighRegain"):
        def metric(game):
            return game["Goals"] - game["Against"] if field == "GD" else game[field]

        delta = [mean(metric(groups[a][seed, side]) - metric(groups[b][seed, side])
                      for side in range(2)) for seed in seeds]
        avg = mean(delta)
        margin = 2 * stdev(delta) / sqrt(len(delta))
        yield dict(A=a, B=b, Field=field, Delta=round(avg, 4),
                   Low=round(avg-margin, 4), High=round(avg+margin, 4))


def main():
    raw = read("box")
    table = {name: totals(rows) for name, rows in
             (("pitch7", read("old")), ("pilot", read("pilot")),
              ("beforeKeeper", read("before-release")), ("pitch8", raw))}
    write("compare.csv", [dict(Metric=k, **{n: row.get(k, "") for n, row in table.items()})
                          for k in table["pitch8"]])
    v = table["pitch8"]
    physics = json.loads((HERE / "round.json").read_text())
    touch, flow = totals(read("touch")), totals(read("flow"))
    for key in ("Goals", "Shots"):
        assert physics[key] == v[key]
    assert v["FirstTime"] == touch["DirectShots"]
    for row in (table["pitch7"], v):
        assert row["BackFirstGoals"] <= row["BackFirst"] <= row["BackShots"] <= row["BackArrived"]
        assert row["BackGoals"] <= row["BackShots"] <= row["CutShots"]
    assert v["Celebrations"] == v["Goals"]
    assert v["Looks"] == v["Finish"] + v["LayOff"] + v["Lost"]
    assert v["Unaddressed"] == flow["HeadClear"]
    assert v["Header"] == flow["HeadClear"] + flow["HeadShot"] + flow["HeadLayoff"]
    assert (HERE / "before7.txt").read_bytes() == (HERE / "repeat7.txt").read_bytes()
    assert len((HERE / "before7.txt").read_text().splitlines()) == 128
    for key in ("InvalidRestarts", "InvalidPositions", "HighSpeedChanges",
                "DeepOverlap", "Detached", "FailedRecoveries"):
        assert physics[key] == 0
    print("goals", v["Goals"], "restarts", v["Goals"] - v["LastWhistle"],
          "mean seconds", round(v["RestartTicks"] / (v["Goals"] - v["LastWhistle"]) / 20, 2),
          "maximum", max(r["MaxRestart"] for r in raw)/20)
    panel = study("panel", 21)
    compact = study("compactness", 6)
    effects = []
    for a, b in (("press-base", "base-base"), ("short-press", "direct.F01-press"),
                 ("direct.F02-press", "direct.F01-press"), ("defensive_line_height", "base-base")):
        effects.extend(paired(panel, a, b))
    for rival in ("base", "press"):
        for i in (1, 2):
            effects.extend(paired(compact, f"all.{i}-{rival}", f"all.0-{rival}"))
    write("effects.csv", effects)


if __name__ == "__main__":
    main()
