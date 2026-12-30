"""Rebuild tables from anonymous local evidence. No third-party packages."""
import csv
import gzip
import json
from collections import Counter, defaultdict
from math import sqrt
from pathlib import Path
from statistics import mean, stdev
import sys

ROOT = Path(__file__).resolve().parent
DROPS = ["cover", "guard", "choice", "flanks", "scan"]


def write(name, rows):
    with (ROOT / (name + ".csv")).open("w", newline="") as f:
        out = csv.DictWriter(f, fieldnames=list(rows[0]), lineterminator="\n")
        out.writeheader()
        out.writerows(rows)


def export(folder):
    def pack(out, data):
        (ROOT / (out + ".gz")).write_bytes(gzip.compress(data, mtime=0))
    for v, d, sample in [(9, "base9", "a9"), (10, "final10", "final10")]:
        for src, dest in [("traces", "shots"), ("box", "box")]:
            pack(f"{dest}{v}.json", (folder / d / (src + ".json")).read_bytes())
        pack(f"approach{v}.json", (folder / sample / "approach.json").read_bytes())
        pack(f"paired{v}.json", (folder / f"pairs/paired{v}.json").read_bytes())
        pack(f"breaks{v}.json", (folder / f"breaks{v}/breaks.json").read_bytes())
        pack(f"width{v}.jsonl", (folder / f"width{v}/width.jsonl").read_bytes())
        panel = "flank9" if v == 9 else "panel10"
        pack(f"flank{v}.jsonl", (folder / panel / "flank.jsonl").read_bytes())
    for name in ["finish", "panel", "compactness"]:
        pack(name + ".jsonl", (folder / "panel10" / (name + ".jsonl")).read_bytes())
    pack("trial.json", (folder / "inside/switches.json").read_bytes())
    pack("trial.jsonl", (folder / "inside/width.jsonl").read_bytes())
    pack("switches.json", (folder / "switches/switches.json").read_bytes())
    pack("spot.json", (folder / "spot/spot.json").read_bytes())
    pack("branches.json", (folder / "fork2/branches.json").read_bytes())
    groups = {}
    for name in DROPS:
        groups[name] = json.loads((folder / "drop" / name / "traces.json").read_text())
    pack("isolated.json", json.dumps(groups, separators=(",", ":")).encode())


def load(name):
    return json.loads(gzip.decompress((ROOT / (name + ".json.gz")).read_bytes()))


def summary(label, shots):
    return dict(group=label, shots=len(shots), direct_goals=sum(x["Goal"] for x in shots),
                under8=sum(x["Distance"] < 8 for x in shots), at_least10=sum(x["Distance"] >= 10 for x in shots),
                on_target=sum(x["Credited"] for x in shots), keeper_contacts=sum(x["Save"] for x in shots),
                saves=sum(x["Save"] and x["Credited"] for x in shots), held=sum(x["Hold"] for x in shots),
                early=sum(x["Save"] and x["Contact"] < x["React"] for x in shots),
                blocks=sum(x["Result"] == "block" for x in shots),
                glances=sum(x["Result"] == "deflection" for x in shots))


def compare():
    groups, samples, pairs = [], [], []
    for v in [9, 10]:
        shots = load(f"shots{v}")
        before = load(f"approach{v}")
        assert [(s["Game"], s["Tick"], s["Result"]) for s in shots] == [
            (s["Game"], s["Tick"], s["Result"]) for s in before]
        for k in ["all", "carry", "first", "header", "penalty"]:
            subset = [r for r in shots if k == "all" or k == r["Action"]]
            groups.append(summary(f"pitch/{v} {k}", subset))
            rows = [r for r in before if k == "all" or k == r["Action"]]
            assert len(rows) == len(subset)
            for i, ticks in enumerate([40, 30, 20, 10, 1]):
                a = [r["Samples"][i] for r in rows]
                samples.append(dict(version=v, kind=k, seconds=ticks / 20, n=len(a),
                                    owner=sum(f["Own"] for f in a), lane=sum(f["Ahead"] > 0 for f in a),
                                    busy=sum(f["Busy"] > 0 for f in a),
                                    ready=sum(f["Ahead"] > f["Busy"] for f in a),
                                    nearby=sum(f["Gap"] < 2 for f in a)))
        for lo, hi in [(0, 6), (6, 8), (8, 10), (10, 100)]:
            groups.append(summary(f"pitch/{v} [{lo},{hi})", [x for x in shots if lo <= x["Distance"] < hi]))
        outcomes = Counter((x["Old"], x["New"]) for x in load(f"paired{v}"))
        for (old, new), n in sorted(outcomes.items()):
            pairs.append(dict(start=v, old=old, new=new, n=n))
    for group, shots in load("isolated").items():
        groups.append(summary("without " + group, shots))
    write("distance", groups)
    write("approach", samples)
    write("contacts", pairs)
    counts = Counter((x["Before"], x["After"]) for x in load("branches"))
    write("changes", [dict(old=a, new=b, n=n) for (a, b), n in sorted(counts.items())])


def decisions():
    spot = load("spot")
    rows = []
    for label, tests in [
        ("all", spot),
        ("wait", [x for x in spot if x["KeeperY"] == 0]),
        ("same side", [x for x in spot if x["KeeperY"] * x["LaunchY"] > 0]),
        ("opposite side", [x for x in spot if x["KeeperY"] * x["LaunchY"] < 0]),
    ]:
        rows.append(dict(group=label, n=len(tests), on_line=sum(r["Path"] == "in" for r in tests),
                         wait_goals=sum(r["Wait"] == "goal" for r in tests),
                         choice_goals=sum(r["Choice"] == "goal" for r in tests)))
    write("spot", rows)
    rows = []
    for v in [9, 10]:
        a = load(f"breaks{v}")
        for label, tests in [
            ("all", a),
            ("still open", [r for r in a if r["Clear"]]),
            ("still open under 8", [r for r in a if r["Clear"] and r["Release"] < 8]),
            ("once open under 8", [r for r in a if r["Closest"] < 8]),
        ]:
            rows.append(dict(version=v, group=label, n=len(tests),
                             shots=sum(r["End"] == "shot" for r in tests),
                             passes=sum(r["End"] == "pass" for r in tests),
                             lost=sum(r["End"] == "lost" for r in tests),
                             intercepted=sum(r["Next"] == "intercept" for r in tests),
                             teammate=sum(r["Next"] == "receive" for r in tests)))
    write("breaks", rows)


def wings(name, data):
    touches = load(name)
    direct = Counter((f"w{r['Width']}-c{r['Compact']}", r["Seed"], r["Side"]) for r in touches)
    for line in gzip.decompress((ROOT / (data + ".jsonl.gz")).read_bytes()).splitlines():
        r = json.loads(line)
        assert direct[r["Arm"], r["Pair"], r["Side"]] == r["OwnFlank"]["Direct"]
    rows = []
    for w in (2, 4):
        for c in (0, 2):
            a = [r for r in touches if r["Width"] == w and r["Compact"] == c]
            for label, z in [("all", a), ("last third", [r for r in a if r["X"] > 128 / 3])]:
                rows.append(dict(width=w, compact=c, zone=label, n=len(z),
                                 start_x=round(mean(r["X"] for r in z), 3),
                                 own_half=sum(r["X"] < 32 for r in z),
                                 free=sum(r["Room"] >= 3 for r in z),
                                 forward=sum(r["ReadyLanes"] > 0 for r in z),
                                 gained3=sum(r["Progress"] >= 3 for r in z),
                                 lost=sum(r["Next"] == "opponent" for r in z),
                                 shots=sum(r["Next"] == "shot" for r in z)))
    write(name, rows)


def trial():
    def read(name):
        rows = gzip.decompress((ROOT / (name + ".jsonl.gz")).read_bytes()).splitlines()
        return {(r["Arm"], r["Pair"], r["Side"]): r for r in map(json.loads, rows)}
    base, alt = read("width10"), read("trial")
    assert base.keys() == alt.keys()
    output = []
    for arm in sorted({a for a, _, _ in base}):
        for field in ["Shots", "Conceded", "Goals", "Against", "Attempts"]:
            pair = defaultdict(list)
            for key in base:
                if key[0] != arm:
                    continue
                x, y = base[key], alt[key]
                if field == "Attempts":
                    x, y = x["OwnFlank"], y["OwnFlank"]
                pair[key[1]].append((x[field], y[field]))
            d = [mean(y - x for x, y in data) for data in pair.values()]
            half = 2 * stdev(d) / sqrt(len(d))
            output.append(dict(arm=arm, metric=field,
                               baseline=round(mean(x for g in pair.values() for x, _ in g), 4),
                               trial=round(mean(y for g in pair.values() for _, y in g), 4),
                               change=round(mean(d), 4), low=round(mean(d)-half, 4), high=round(mean(d)+half, 4)))
    write("trial_effects", output)


def tactics():
    # First average home and away within each seed. Match seed pairs across
    # arms rather than treating the two games as independent observations.
    tables, out = [], []
    for name in ["panel", "finish", "compactness", "flank", "width"]:
        for v in [9, 10]:
            with_flanks = name in ("width", "flank")
            f = (ROOT / f"{name}{v}.jsonl.gz" if with_flanks else
                 (ROOT if v == 10 else ROOT.parent / "eng-save") / f"{name}.jsonl.gz")
            by_arm = defaultdict(lambda: defaultdict(list))
            for line in gzip.decompress(f.read_bytes()).splitlines():
                r = json.loads(line)
                r["GD"] = r["Goals"] - r["Against"]
                r.update({"switch_" + k: x for k, x in r.get("OwnFlank", {}).items()})
                by_arm[r["Arm"]][r["Pair"]].append(r)
            fields = "GD Goals Against Shots Conceded Target HighRegain FromRegain RivalRegainShots CloseShots Behind Offside".split()
            more = "switch_Direct switch_Relay switch_Onward switch_Attempts".split()
            values = {}
            for arm, data in by_arm.items():
                assert len(data) == 64 and all(sorted(row["Side"] for row in pair) == [0, 1] for pair in data.values())
                values[arm] = {}
                row = dict(study=name, version=v, arm=arm, matches=128)
                for key in fields + more:
                    row[key] = ""
                    if key not in next(iter(data.values()))[0]:
                        continue
                    a = {seed: mean(r[key] for r in pair) for seed, pair in data.items()}
                    row[key] = round(mean(a.values()), 4)
                    values[arm][key] = a
                tables.append(row)
            contrasts = {
                "panel": [(a, "base-base") for a in ("press-base", "marking_strategy", "defensive_line_height", "pressing_intensity")],
                "finish": [("F02.base.1", "F01.base.1"), ("shoot.4", "shoot.0"), ("F01.direct.1", "F01.base.1")],
                "compactness": [("all.2-press", "all.0-press"), ("all.2-base", "all.0-base")],
                "flank": [("width4-press2", "width2-press2")],
                "width": [("w2-c2", "w2-c0"), ("w4-c2", "w2-c2"), ("w4-c0", "w2-c0")],
            }
            for a, b in contrasts[name]:
                for key in values[a]:
                    x, y = values[a][key], values[b][key]
                    delta = [x[i] - y[i] for i in x]
                    d = mean(delta)
                    half = 2 * stdev(delta) / sqrt(len(delta))
                    out.append(dict(version=v, A=a, B=b, metric=key, change=round(d, 4),
                                    low=round(d - half, 4), high=round(d + half, 4)))
    write("tactics", tables)
    write("effects", out)


if __name__ == "__main__":
    if len(sys.argv) == 2:
        export(Path(sys.argv[1]).resolve())
    compare()
    decisions()
    wings("switches", "width10")
    wings("trial", "trial")
    trial()
    tactics()

