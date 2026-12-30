"""Build the pitch/6 -> pitch/7 reports, or verify from the included data."""
import csv
import gzip
import json
import sys
from collections import Counter, defaultdict
from pathlib import Path
from statistics import mean, stdev

output = Path(__file__).resolve().parent
old = output.parents[1] / "2026-12-28/eng19/v6"
args = [Path(a) for a in sys.argv[1:]]
if len(args) not in (0, 2):
    raise SystemExit("review.py [reference_directory current_directory]")


def archive(name, ref=False):
    dst = output / (("previous-" if ref else "") + name + ".gz")
    if args:
        data = (args[0 if ref else 1] / name).read_bytes()
        dst.write_bytes(gzip.compress(data, mtime=0))
    raw = gzip.decompress(dst.read_bytes())
    if name.endswith(".jsonl"):
        return [json.loads(line) for line in raw.splitlines()]
    return json.loads(raw)


def write(name, rows):
    with (output / name).open("w", encoding="utf8", newline="") as f:
        w = csv.DictWriter(f, list(rows[0]))
        w.writeheader()
        w.writerows(rows)


def probe_counts(key, r, pair, counters):
    c = counters[r["Fixture"], key]
    c["cases"] += 1
    c["selected"] += r.get("Selected", r.get("Actual") == "third")
    c["return"] += r.get("Actual") == "return"
    a, b = (r[f] for f in pair)
    valid = {"", "committed", "unavailable"}
    if a["Outcome"] in valid or b["Outcome"] in valid:
        return
    c["paired"] += 1
    for k, f in zip(("a", "b"), (a, b)):
        c[k] += f["Outcome"] == "target"
        c[k + "_free"] += f["Outcome"] == "target" and f["Space"] >= 3
        c[k + "_lost"] += f["Outcome"] == "lost"
    c["both"] += a["Outcome"] == b["Outcome"] == "target"


# Keep all matched counts per fixture, without real names or identifiers.
if args:
    counters = defaultdict(Counter)
    for line in (args[0] / "probes.jsonl").open():
        r = json.loads(line)
        for key, include in {
            "far": True,
            "screen": r["Lane"] < 0 < min(r["Loft"], r["LoftMargin"]),
            "clear": r["Lane"] > 0 and r["Margin"] > .12,
            "marked": max(r["Margin"], r["LoftMargin"]) < 0,
        }.items():
            if include:
                probe_counts(key, r, ("Flat", "Air"), counters)
    for line in (args[0] / "relays.jsonl").open():
        r = json.loads(line)
        c = counters[r["Fixture"], "ground"]
        c["cases"] += 1
        c["snap"] += r["Snap"] > 1
        if r["Third"] < 0:
            continue
        probe_counts("relay", r, ("Early", "Late"), counters)
        if r["Turn"] <= 75 and r["FacingAngle"] <= 90 and r["Snap"] <= .6:
            probe_counts("open", r, ("Early", "Late"), counters)
    fields = "cases selected return paired a a_free a_lost b b_free b_lost both snap".split()
    write("branches.csv", [dict(fixture=i, group=key, **{f: c[f] for f in fields})
                           for (i, key), c in sorted(counters.items())])

probes = defaultdict(Counter)
for row in csv.DictReader((output / "branches.csv").open()):
    probes[row["group"]].update({k: int(v) for k, v in row.items() if k not in ("group", "fixture")})
write("branches-total.csv", [dict(group=k, **v) for k, v in sorted(probes.items())])
assert probes["far"]["paired"] == 21978 and probes["ground"]["cases"] == 89486

metrics = ("Passes Complete Shots Goals Against GD HighRegains RegainShot RegainForward "
           "Central FinalWide CentralShot WideShot WideBall FreeFar TriedFar Switched SwitchFree "
           "SwitchThird CrossedTwoFree Chains Third FastThird Instant PressedThird ExitThird "
           "PressedLoss Pressed Static Planned").split()
groups = defaultdict(list)
for version, name, ref, count in [
    ("6", "routes", True, 1152), ("7", "routes", False, 1152),
    ("6", "policies", True, 1024), ("7", "choices", False, 896),
]:
    data = archive(name + ".jsonl", ref)
    assert len(data) == 2 * count
    for a, b in zip(data[::2], data[1::2]):
        assert a["Goals"] == b["Against"] and b["Goals"] == a["Against"]
        assert a["Side"] == 0 and b["Side"] == 1
        for r in (a, b):
            assert r["Third"] + r["GiveBack"] == r["Chains"]
            assert r["SwitchFree"] <= r["Switched"] <= r["TriedFar"]
            assert r["ExitThird"] <= r["PressedThird"] <= r["Third"]
            assert r["CentralShot"] + r["WideShot"] <= r["Shots"]
            r["GD"] = r["Goals"] - r["Against"]
            role = "team" if r["Side"] == r["Mirror"] else "rival"
            groups[version, name, r["Label"], role].append(r)


def summary(records, keys):
    return dict(n=len(records), W=sum(r["Goals"] > r["Against"] for r in records),
                D=sum(r["Goals"] == r["Against"] for r in records),
                L=sum(r["Goals"] < r["Against"] for r in records),
                **{k: round(mean(r[k] for r in records), 4) for k in keys})


write("routes.csv", [dict(version=v, study=n, arm=k, role=s, **summary(rs, metrics))
                     for (v, n, k, s), rs in sorted(groups.items())])

before = json.loads(gzip.decompress((old / "flow.json.gz").read_bytes()))
after = archive("flow.json")
touch = archive("touch.json")
decisions = archive("decisions.json")
shots = archive("shots.jsonl")
assert len(before) == len(after) == len(touch) == len(decisions) == 128
assert len(shots)==256
for i, r in enumerate(touch):
    assert r["Fixture"] == i+1
    assert r["Passes"] == after[i]["Passes"]
    assert r["Loose"] == r["TeamMate"] + r["Opponent"] + r["Recovered"] + sum(r["Other"].values())
    assert r["MaxGather"] <= 12 and r["OneTouch"] >= r["FirstTimeToTarget"]
    for v, data in (("6", before), ("7", after)):
        rows = [groups[v, "routes", "locked", role][i] for role in ("team", "rival")]
        assert sum(a["Goals"] for a in rows) == data[i]["Goals"]
        assert sum(a["Passes"] for a in rows) == data[i]["Passes"]
        if v == "7":
            assert sum(a["Complete"] for a in rows) == r["Completed"]
            for side,row in enumerate(rows):
                matched = shots[2*i+side]
                assert matched["Pair"] == i and matched["Side"] == side
                assert all(row[key] == matched[key] for key in ("Shots","Goals","Passes","Complete"))
total = {k: (max if k in ("LongestLoose", "MaxGather") else sum)(r[k] for r in touch)
         for k in touch[0] if k not in ("Fixture", "Other")}
total["Other"] = dict(sum((Counter(r["Other"]) for r in touch), Counter()))
(output / "touch-total.json").write_text(json.dumps(total, indent=2, sort_keys=True) + "\n")

panel = defaultdict(list)
for version, records in [
    ("6", [json.loads(a) for a in gzip.decompress((old / "panel.jsonl.gz").read_bytes()).splitlines()]),
    ("7", archive("panel.jsonl")),
]:
    assert len(records) == 2688
    for row in records:
        row["GD"] = row["Goals"] - row["Against"]
        panel[version, row["Arm"]].append(row)
write("panel.csv", [dict(version=v, arm=k, **summary(rs, "Goals Against GD Shots Conceded HighRegain Complete Fitness".split()))
                    for (v, k), rs in sorted(panel.items())])

# Two mirrors of a seed are not independent. Group before taking differences.
intervals = []


def compare(label, a, b, keys):
    def grouped(records, field):
        values = defaultdict(list)
        for r in records:
            values[r.get("Seed", r.get("Pair"))].append(r[field])
        assert all(len(v) == 2 for v in values.values())
        return {k: mean(v) for k, v in values.items()}
    for field in keys.split():
        first, second = grouped(a, field), grouped(b, field)
        assert first.keys() == second.keys()
        delta = [second[k] - first[k] for k in first]
        d = mean(delta)
        margin = (2.04 if len(delta) == 32 else 2.) * stdev(delta) / len(delta)**.5
        intervals.append(dict(comparison=label, metric=field, seeds=len(delta), delta=round(d, 4),
                              lower=round(d-margin, 4), upper=round(d+margin, 4)))


for (v, k) in sorted(panel):
    if v == "7":
        compare("v7-v6 " + k, panel["6", k], panel[v, k], "GD Shots Conceded HighRegain")
for role in ("team", "rival"):
    for label in ("short-press", "wide-press", "all.2-press"):
        compare("v7-v6 " + label + " " + role, groups["6", "routes", label, role],
                groups["7", "routes", label, role], "GD HighRegains RegainShot SwitchFree ExitThird Shots")
    for v in ("6", "7"):
        compare(v + " compact 2-0 " + role, groups[v, "routes", "all.0-press", role],
                groups[v, "routes", "all.2-press", role], "GD Central FinalWide SwitchFree Shots RegainShot")
for opponent in ("press", "low"):
    for arm, base in [("short.wide", "short"), ("short.quick", "short"), ("short.both", "short"),
                      ("short.both.F02", "short.both"), ("direct.F02", "base.F02")]:
        compare(arm + " vs " + base + " against " + opponent,
                groups["7", "choices", base+"-"+opponent, "team"],
                groups["7", "choices", arm+"-"+opponent, "team"], "GD Shots Against Goals ExitThird")
write("effects.csv", intervals)
print("Checked matched seeds, ledger, first touches and route counts.", total)
