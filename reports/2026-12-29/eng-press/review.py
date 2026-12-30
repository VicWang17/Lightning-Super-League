"""Recompute ENG-19 and ENG-26 tables with the Python standard library."""
import csv
from collections import defaultdict
import gzip
import json
from math import sqrt
from pathlib import Path
from statistics import mean, stdev
import sys

root = Path(__file__).resolve().parent
previous = root.parent / "eng-duel"
cuts = ["draw", "invite", "third", "turn", "relay", "slide"]
panels = ["panel", "finish", "width", "compactness"]


def pack(d):
    def save(name, data):
        (root / (name + ".gz")).write_bytes(gzip.compress(data, compresslevel=6, mtime=0))

    for name in panels:
        save(name + ".jsonl", (d / "panel11" / (name + ".jsonl")).read_bytes())
    for v in ("10", "11"):
        save("validation" + v + ".jsonl", (d / ("val" + v) / "validation.jsonl").read_bytes())
    for name in ["origins10", "origins11"]:
        save(name + ".json", (d / "origins" / (name + ".json")).read_bytes())
    save("shots11.json", (d / "final11/traces.json").read_bytes())
    save("switches.json", (d / "panel11/switches.json").read_bytes())
    pairs = json.loads((d / "held/forks.json").read_bytes())
    save("held.json", (d / "held/forks.json").read_bytes())
    # Keep the complete paired reference once. Each ablation file includes
    # only the changed rows with the same 0-based indexes.
    for label in cuts:
        alt = json.loads((d / "ablate" / label / "forks.json").read_bytes())
        assert len(alt) == len(pairs) and all(a == c for (a, b), (c, e) in zip(pairs, alt)), label
        changes = {k: e for k, ((a, b), (c, e)) in enumerate(zip(pairs, alt)) if b != e}
        save(label + ".json", json.dumps(changes, separators=(",", ":")).encode())


def table(name, header, rows):
    with (root / (name + ".csv")).open("w", newline="") as f:
        out = csv.writer(f, lineterminator="\n")
        out.writerow(header.split())
        out.writerows(rows)


def read(name, folder=root):
    return json.loads(gzip.decompress((folder / (name + ".json.gz")).read_bytes()))


def ci(x):
    m = mean(x)
    r = 1.96 * stdev(x) / sqrt(len(x))
    return [round(a, 4) for a in (m, m - r, m + r)]


def outcomes(y):
    third = y["Third"] > 0
    return {
        "pass": y["Pass"] > 0, "intended": y["Receive"] > 0,
        "draw2m": y["Draw"] >= 2, "third": third,
        "fastThird": third and y["Delay"] <= .6,
        "fastThird5m": third and y["Delay"] <= .6 and y["ThirdGain"] > 5,
        "fastThirdThenExit": third and y["Delay"] <= .6 and y["Exit"] >= y["Third"],
        "exit": y["Exit"] > 0, "retained": y["Kept"] > 0,
        "deepTouch": y["Lost"] > 0, "deepTurnover": y["Turnover"] > 0,
        "earlyLoss": y["Turnover"] > 0 and y["Exit"] == 0,
        "unintendedHeavyTouch": y["CrossedPath"] > 0,
        "dead": y["End"] in ("throw","corner","goal_kick","offside","foul"),
        "progress": y["Progress"]
    }


def windows():
    pairs = read("held")
    old, new = zip(*pairs)
    assert len(pairs) == 14865
    def key(a):
        return a["Seed"], a["Side"], a["Tick"], a["Carrier"], a["Marker"]
    assert all(key(a) == key(b) for a, b in pairs)
    effects, total = [], []
    for name in ["10", "11", *cuts]:
        if name in cuts:
            changed = read(name)
            values = [changed.get(str(k), b) for k, b in enumerate(new)]
        else:
            values = old if name == "10" else new
        assert all(key(a) == key(b) for a, b in zip(values, new))
        panel = defaultdict(list)
        for a, b in zip(values, new):
            panel[a["Seed"]].append((outcomes(a), outcomes(b)))
        seen = sum(a["Seen"] > 0 for a in values)
        used = sum(a["Seen"] > 0 and a["Third"] > 0 and a["Offer"] == a["Outlet"] + 1 for a in values)
        total.append([name, sum(a["Offer"] > 0 for a in values), seen, used,
                      round(mean(a["Delay"] for a in values if a["Release"]), 4),
                      round(mean(a["Draw"] for a in values if a["Pass"]), 4)])
        for k in outcomes(old[0]):
            scale = 1 if k == "progress" else 100
            change = [scale * mean(b[k]-a[k] for a, b in r) for r in panel.values()]
            count = [round(sum(pair[n][k] for games in panel.values() for pair in games), 3)
                     for n in (0, 1)]
            effects.append([name, k, *count, *ci(change)])
    table("pressure", "reference outcome referenceTotal fullTotal changePerSeed low high", effects)
    table("reading", "variant offered seen reachedScannedThird delaySeconds markerApproachMetres", total)


def tactical():
    results, diffs = [], []
    for panel in panels + ["validation"]:
        arms = defaultdict(dict)
        for v, folder in [(10, previous), (11, root)]:
            name = "width10" if v == 10 and panel == "width" else panel
            if panel == "validation":
                name, folder = panel + str(v), root
            for line in gzip.open(folder / (name + ".jsonl.gz")):
                z = json.loads(line)
                z["GD"] = z["Goals"] - z["Against"]
                z["Switch"] = z["OwnFlank"]["Direct"]
                arms[v, z["Arm"]][z["Pair"], z["Side"]] = z
        metrics = "GD Goals Against Shots Conceded HighRegain FromRegain RivalRegainShots Passes Complete Switch".split()
        for (v, a), group in arms.items():
            assert len(group) == 128
            results.append([panel, v, a] + [round(mean(z[k] for z in group.values()), 3) for k in metrics])
            other = []
            if v == 11:
                other.append((10, a))
            if panel == "panel" and a != "base-base":
                other.append((v, "base-base"))
            if panel == "validation" and a != "high":
                other.append((v, "tight" if a == "wide" else "high"))
            if panel == "width" and a.endswith("c2"):
                other.append((v, a[:-1] + "0"))
            if panel == "finish" and a.endswith(".1") and a != "F01.base.1":
                other.append((v, "F01.base.1"))
            for b in other:
                control = arms[b]
                assert group.keys() == control.keys()
                for k in metrics:
                    x = defaultdict(list)
                    for key, z in group.items():
                        x[key[0]].append(z[k]-control[key][k])
                    assert len(x) == 64 and all(len(t) == 2 for t in x.values())
                    diffs.append([panel, v, a, *b, k, *ci([mean(t) for t in x.values()])])
    table("tactics", "panel version arm " + " ".join(metrics), results)
    table("effects", "panel version arm baseVersion control metric change low high", diffs)


def paths():
    switches, origins = [], []
    per_game = defaultdict(lambda: [[0,0] for _ in range(128)])
    for v, folder in [(10, previous), (11, root)]:
        wings = defaultdict(list)
        for z in read("switches", folder):
            wings[z["Width"], z["Compact"]].append(z)
        for arm, z in sorted(wings.items()):
            r = [b for b in z if b["X"] > 128/3]
            switches.append([v, *arm, len(z), len(r), sum(b["Room"] >= 3 for b in r),
                             sum(b["ReadyLanes"] > 0 for b in r), sum(b["Progress"] >= 3 for b in r),
                             sum(b["Next"] == "opponent" for b in r)])
        launches = read("origins" + str(v))
        shots = read("shots" + str(v), folder)
        assert len(shots) == len(launches)
        groups = defaultdict(list)
        for a, z in zip(launches, shots):
            assert all(a[k] == z[k] for k in ("Game", "Tick", "Side"))
            k = a["Restart"]
            if not k:
                k = "other"
                if a["Origin"] in ("intercept", "tackle"):
                    k = "high" if a["X"] > 128/3 else "middle" if a["X"] > 64/3 else "deep"
            for name in [k, "all"]:
                groups[name].append((a, z))
                item = per_game[name][z["Game"]-1]
                item[0] += 1 if v == 11 else -1
                if z["Goal"]:
                    item[1] += 1 if v == 11 else -1
        for name, items in sorted(groups.items()):
            origins.append([v, name, len(items), sum(z["Goal"] for a, z in items),
                            sum(z["Credited"] for a, z in items), sum(z["Distance"] < 8 for a, z in items),
                            sum(a["Pressure"] > 0 for a, z in items),
                            sum(a["Tick"]-a["Start"] <= 100 for a, z in items),
                            sum(a["Exchange"] >= 4 for a, z in items)])
    table("sources", "version origin shots directGoals credited under8 pressedDeep within5s fourExchanges", origins)
    table("source_changes", "origin shots low high directGoals lowGoals highGoals",
          [[name, *ci(s), *ci(g)] for name in sorted(per_game) for s, g in [zip(*per_game[name])]])
    table("wide", "version width compact switches finalThird gap3m outlet advance3m opponent", switches)


if __name__ == "__main__":
    if len(sys.argv) > 1:
        pack(Path(sys.argv[1]))
    windows()
    tactical()
    paths()
