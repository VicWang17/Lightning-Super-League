"""Matched cohorts. Do not substitute conditional promotion time for a population median."""

from collections import Counter, defaultdict
from statistics import median

from analysis import OUT, ROOT, SEEDS, W, read, save
from experiment import GROUPS
from rosters import INJECT, SINK, TRANSFER


def panels():
    for mode in ["none", "adaptive", "candidate"]:
        for n in GROUPS:
            for seed in SEEDS:
                rows = list(read(ROOT / f".cache/fin11/long/{mode}-{n}-{seed}/clubs.csv"))
                assert len(rows) == 40 * 256
                clubs = defaultdict(list)
                for r in rows:
                    clubs[r["id"]].append(r)
                for t in [10, 20, 30, 40]:
                    club = [g[t - 1] for g in clubs.values()]
                    tail = [r for r in rows if t - 10 < r["s"] <= t]
                    entered = [r for r in club if r["original"] == 4]
                    strong = [r for r in club if r["original"] == 1]
                    champs = Counter(r["id"] for r in tail if r["tier"] == 1 and r["place"] == 1)
                    counts = Counter(r["id"] for r in tail if r["aid"] > 0)
                    assert len(entered) == 128 and sum(champs.values()) == 40
                    yield {
                        "method": mode,
                        "managers": n,
                        "seed": seed,
                        "s": t,
                        "top_from_low": sum(r["tier"] == 1 for r in entered),
                        "top_original": sum(r["tier"] == 1 for r in strong),
                        "ever_rise": sum(r["first_rise"] > 0 for r in entered),
                        "ever_top": sum(r["first_top"] > 0 for r in entered),
                        "champions": len(champs),
                        "max_titles": max(champs.values()),
                        "from_low_champs": sum(champs[r["id"]] for r in entered),
                        "median_cash": round(median(r["closing"] for r in club) / W, 2),
                        "aid_clubs": len(counts),
                        "chronic": sum(x >= 3 for x in counts.values()),
                        "worst": max(counts.values(), default=0),
                        "aid_wan": round(sum(r["aid"] for r in tail) / W, 3),
                        "need_keeper": sum(r["emergency_free"] for r in tail),
                        "outstanding": sum(r["closing"] < 0 for r in club),
                        "debt_max": round(max(0, -min(r["closing"] for r in club)) / W, 3),
                    }


def bills():
    sample = list(read(ROOT / f".cache/fin11/runs/none-256-{SEEDS[0]}/clubs.csv"))
    for i in range(1, 5):
        for s in (1, 10, 20):
            sub = [r for r in sample if r["tier"] == i and r["s"] == s]
            target = median(r["closing"] for r in sub)
            r = min(sub, key=lambda o: abs(o["closing"] - target))
            yield dict(
                tier=i,
                s=s,
                team=r["id"],
                style=r["style"],
                place=r["place"],
                **{
                    k: round(r[k] / W, 6)
                    for k in ("opening", *INJECT, "added", *SINK, "removed", *TRANSFER, "closing")
                },
                net=round((r["closing"] - r["opening"]) / W, 6),
            )


if __name__ == "__main__":
    save(OUT / "cohorts.csv", list(panels()))
    save(OUT / "statements.csv", list(bills()))
    print("216 cohorts + 12 statements")
