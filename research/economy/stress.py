"""Test the complete policy bundle across activity levels and payroll responses."""

import argparse
from collections import Counter, defaultdict
from concurrent.futures import ProcessPoolExecutor
from dataclasses import replace
from itertools import groupby
from statistics import mean

from analysis import OUT, ROOT, check, flags, pct, read, stats
from experiment import save, simulate
from rules import SEEDS, Variant

FOLDER = ROOT / ".cache/fin11/stress"
COMMON = Variant("integrated", "adaptive", wage_pct=85, bids=55, intake=True, protect=True)
WEEK = (2, 9, 16, 23)
MATRIX = [
    replace(COMMON, name=f"{v}_" + label, windows=w, wage_pct=p, cautious=c)
    for v, w in [("single", (2,)), ("weekly", WEEK)]
    for label, p, c in [("85", 85, False), ("82", 82, False), ("careful", 85, True)]
]
FOLLOWUP = [
    replace(COMMON, name=f"{v}_" + label, windows=w, wage_pct=p, cautious=c)
    for v, w in [("single", (2,)), ("weekly", WEEK)]
    for label, p, c in [("combined", 82, True), ("80", 80, False)]
]
YEARS = 30


def run(a):
    seed, n, v = a
    return simulate(seed, n, v, YEARS, FOLDER)


def aggregate(spec=MATRIX, managers=(0, 256), table="stress"):
    result = []
    for v in spec:
        for n in managers:
            groups = defaultdict(list)
            market = defaultdict(Counter)
            for seed in SEEDS:
                path = FOLDER / f"{v.name}-{n}-{seed}"
                transfers = defaultdict(list)
                for sale in read(path / "transfers.csv"):
                    transfers[sale["s"]].append(sale)
                for row in read(path / "supply.csv"):
                    q = market[(row["s"] - 1) // 10]
                    prefix = "paid_" if row["tier"] else "free_"
                    q.update(
                        {
                            prefix + k: row[k]
                            for k in (
                                "listings",
                                "empty",
                                "deals",
                                "ceiling",
                                "fallback",
                                "failed",
                                "premium_bp",
                            )
                        }
                    )
                previous = {}
                for s, season in groupby(read(path / "clubs.csv"), lambda r: r["s"]):
                    g = list(season)
                    check(g, transfers[s])
                    if previous:
                        for x in g:
                            old = previous[x["id"]]
                            assert x["opening"] == old["closing"] and x["initial_size"] == old["next_size"]
                            assert x["tier"] == old["next"]
                    previous = {x["id"]: x for x in g}
                    market[(s - 1) // 10]["reviews"] += flags(transfers[s])
                    groups[s].extend(g)
            assert len(groups) == YEARS
            for j, m in market.items():
                rows = [r for i in range(1 + j * 10, 11 + j * 10) for r in groups[i]]
                result.append(
                    dict(
                        method=v.name,
                        managers=n,
                        first=j * 10 + 1,
                        last=j * 10 + 10,
                        hit_limit=pct(m["paid_ceiling"], m["paid_deals"]),
                        activated=pct(sum(x["enabled"] for x in rows), len(rows)),
                        pool=round(mean(x["free_pool"] for x in rows), 2),
                        transfers=round(m["paid_deals"] / 60, 2),
                        index=round(m["paid_premium_bp"] / 100 / m["paid_deals"], 2),
                        **m,
                        **stats(rows),
                    )
                )
            print("checked", v.name, n, flush=True)
    save(OUT / (table + ".csv"), result)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--followup", action="store_true")
    args = parser.parse_args()
    spec, managers, table = (
        (FOLLOWUP, (0, 8, 256), "combined") if args.followup else (MATRIX, (0, 256), "stress")
    )
    tasks = [(seed, n, v) for v in spec for n in managers for seed in SEEDS]
    with ProcessPoolExecutor(3) as workers:
        for i, r in enumerate(workers.map(run, tasks)):
            print(i + 1, len(tasks), *r, flush=True)
    aggregate(spec, managers, table)
