"""Check late career replacement, market congestion and policy hysteresis."""

from collections import Counter, defaultdict
from itertools import groupby
from statistics import mean

from analysis import OUT, ROOT, SEEDS, W, check, flags, pct, read, stats
from experiment import GROUPS, MAIN, PROBE, save


def main():
    summaries = []
    periods = []
    for v in [MAIN[0], MAIN[-1], *PROBE]:
        for n in GROUPS:
            seasons = defaultdict(list)
            by_window = defaultdict(Counter)
            for seed in SEEDS:
                d = ROOT / ".cache/fin11/long" / f"{v.name}-{n}-{seed}"
                by_s = defaultdict(list)
                for x in read(d / "transfers.csv"):
                    by_s[x["s"]].append(x)
                for x in read(d / "supply.csv"):
                    k = "paid_" if x["tier"] else "free_"
                    by_window[(x["s"] - 1) // 10].update(
                        {
                            k + col: x[col]
                            for col in (
                                "listings",
                                "empty",
                                "floor",
                                "ceiling",
                                "deals",
                                "premium_bp",
                                "valid",
                                "failed",
                                "cross_tier",
                            )
                        }
                    )
                previous = {}
                for s, group in groupby(read(d / "clubs.csv"), lambda x: x["s"]):
                    rows = list(group)
                    check(rows, by_s[s])
                    for x in rows:
                        if previous:
                            old = previous[x["id"]]
                            assert old["closing"] == x["opening"] and old["next_size"] == x["initial_size"]
                    previous = {x["id"]: x for x in rows}
                    seasons[s].extend(rows)
                    by_window[(s - 1) // 10]["reviews"] += flags(by_s[s])
            assert len(seasons) == 40
            for s, rows in seasons.items():
                summaries.append(
                    dict(
                        method=v.name,
                        managers=n,
                        s=s,
                        activated=sum(r["enabled"] for r in rows) // 256,
                        pool=round(mean(r["free_pool"] for r in rows), 2),
                        stars=round(sum(r["initial_stars"] for r in rows) / 6, 2),
                        total_wan=round(sum(r["closing"] for r in rows) / (W * 6), 3),
                        transfers=round(sum(r["bought_n"] for r in rows) / 6, 2),
                        **stats(rows),
                    )
                )
            for j, m in by_window.items():
                cohort = [r for i in range(1 + j * 10, 11 + j * 10) for r in seasons[i]]
                periods.append(
                    dict(
                        method=v.name,
                        managers=n,
                        first=j * 10 + 1,
                        last=j * 10 + 10,
                        hit_limit=pct(m["paid_ceiling"], m["paid_deals"]),
                        unsold=pct(m["free_empty"], m["free_listings"]),
                        transfers=round(m["paid_deals"] / 60, 2),
                        index=round(m["paid_premium_bp"] / 100 / m["paid_deals"], 2),
                        **m,
                        **stats(cohort),
                    )
                )
            print("long", v.name, n, flush=True)
    save(OUT / "long.csv", summaries)
    save(OUT / "long_windows.csv", periods)


if __name__ == "__main__":
    main()
