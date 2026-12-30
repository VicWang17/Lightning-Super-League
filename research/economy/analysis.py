"""Independently re-read the FIN-11 files, reconcile them and write compact evidence."""

import argparse
import csv
from collections import Counter, defaultdict
from itertools import groupby
from pathlib import Path
from statistics import mean, median

from experiment import GROUPS, MAIN, PILOT, SENS, save
from rosters import INJECT, ROOT, SINK, STYLES, TRANSFER
from rules import SEEDS, UNIT, L, reference, scale

OUT = ROOT / "reports/2026-12-23/economy"
W = 10_000 * UNIT


def read(file):
    with file.open() as f:
        for d in csv.DictReader(f):
            yield Counter(
                {
                    k: v if k in ("style", "pos", "band") else float(v) if "." in v else int(v)
                    for k, v in d.items()
                }
            )


def pct(n, d):
    return round(100 * n / d, 3) if d else ""


def qt(values, f):
    values = sorted(values)
    i = (len(values) - 1) * f
    gap = i - int(i)
    return values[int(i)] if not gap else values[int(i)] * (1 - gap) + values[int(i) + 1] * gap


def stats(group):
    n = len(group)
    assert n
    cash = [x["closing"] for x in group]
    op = [(x["added"] - x["aid"] - x["removed"] - x["levy"] - x["build"]) / W for x in group]
    low = [x for x in group if x["original"] == 4]
    rises = [x["first_rise"] for x in low if x["first_rise"] > 0]
    sumk = lambda k: sum(x[k] for x in group)
    val = lambda k: median(x[k] for x in group)
    power = [x["opening_cash"] / reference(L[x["tier"]].core, 25, 2) for x in group]
    stars = sumk("initial_stars")
    return dict(
        n=n,
        start=round(val("opening") / W, 2),
        p10=round(qt(cash, 0.1) / W, 2),
        p50=round(median(cash) / W, 2),
        p90=round(qt(cash, 0.9) / W, 2),
        top10_share=pct(sum(sorted(cash)[-max(1, round(n * 0.1)) :]), sum(cash)),
        wage=round(-val("wages") / W, 2),
        cost_ratio=pct(-sumk("wages"), sumk("added") - sumk("aid")),
        cap_used=round(median(100 * x["final_pay"] / x["cap"] for x in group), 2),
        over_pct=pct(sum(x["final_pay"] > x["cap"] for x in group), n),
        pay_max=round(val("peak_wage") / W, 2),
        margin=round(median(op), 2),
        net=round((sum(cash) - sumk("opening")) / (n * W), 2),
        loss=pct(sum(x["closing"] < x["opening"] for x in group), n),
        aid_rate=pct(sum(x["aid"] > 0 for x in group), n),
        repeat_rate=pct(sumk("repeated"), n),
        bad_debt=pct(sum(x["closing"] < 0 for x in group), n),
        buy_any=pct(sum(x["standard_power"] >= 1 for x in group), n),
        buy_1_2=pct(sum(x["standard_power"] in (1, 2) for x in group), n),
        buy_star=pct(sum(x["star_power"] >= 1 for x in group), n),
        cash_over_base=round(median(power), 3),
        starters=round(val("roster_rating"), 2),
        star_rate=pct(stars, sumk("initial_size")),
        rating_gap=round(
            qt([x["roster_rating"] for x in group], 0.9) - qt([x["roster_rating"] for x in group], 0.1), 2
        ),
        core_price=round(val("core_value") / W, 2),
        core_share=round(median(x["core_value"] / max(1, x["opening_cash"]) * 100 for x in group), 2),
        first_up=pct(len(rises), len(low)),
        wait_if_up=median(rises) if rises else "",
        first_top=pct(sum(x["first_top"] > 0 for x in low), len(low)),
        stay=pct(sumk("stay_up"), sumk("up_last")),
        promoted=pct(sum(x["next"] < x["tier"] for x in group), n),
        points=round(mean(x["points"] for x in group), 2),
        first_pct=pct(sum(x["place"] == 1 for x in group), n),
        seat_use=pct(sumk("sold_seats"), sumk("capacity")),
        school_peak=round(sumk("rookie_quality") / (4 * n), 2),
        retirement_rate=pct(sumk("retired"), sumk("initial_size")),
        expiry_rate=pct(sumk("expired"), sumk("initial_size")),
        graduates=sumk("exited_school"),
        incubating=round(sumk("academy_left") / n, 3),
        injuries=round(sumk("injuries") / n, 3),
        roster=round(sumk("squad") / n, 2),
        mean_age=round(sumk("initial_age") / sumk("initial_size"), 2),
        wage_per_player=round(-sumk("wages") / (W * sumk("squad")), 3),
        normalized_prizes=pct(sumk("rank") + sumk("cup"), sumk("added") - sumk("aid")),
        renew=round(sumk("renew_n") / n, 2),
        sign=round(sumk("free_n") / n, 2),
        promote=round(sumk("promotions") / n, 2),
        deals=round(sumk("bought_n") / n, 2),
        youth_released=sumk("released_youth"),
        left=sumk("left_world"),
        emergency=sumk("emergency"),
        rescue_free=sumk("emergency_free"),
        **{k: round(sumk(k) / (W * n), 4) for k in ("added", "removed", *INJECT, *SINK, *TRANSFER)},
    )


def flags(rows):
    # A review list, not automatic determinations. One season per call.
    benefits = Counter()
    direction = defaultdict(set)
    flagged = set()
    for x in rows:
        a, b = x["seller"], x["buyer"]
        r = x["amount"] / x["value"]
        if 0.85 < r < 1.15:
            continue
        if r < 1:
            a, b = b, a
        benefits[(a, b)] += 1
        direction[a].add(b)
    for pair, count in benefits.items():
        if count >= 2 or len(direction[pair[0]]) >= 3:
            flagged.add(pair[0])
    return len(flagged)


def check(group, sales):
    assert len(group) == 256 and len({x["id"] for x in group}) == 256
    assert Counter(x["tier"] for x in group) == Counter({1: 32, 2: 32, 3: 64, 4: 128})
    assert Counter(x["tier"] for x in group) == Counter(x["next"] for x in group)
    assert len(sales) == sum(x["bought_n"] for x in group) == sum(x["sold_n"] for x in group)
    times = {}
    pairs = Counter()
    for x in sales:
        pairs[tuple(sorted((x["buyer"], x["seller"])))] += 1
        assert x["day"] - times.get(x["player"], -10) >= 7
        times[x["player"]] = x["day"]
    assert all(total <= 2 for total in pairs.values())
    for x in group:
        assert x["opening"] + sum(x[k] for k in INJECT + SINK + TRANSFER) == x["closing"]
        assert sum(x[k] for k in INJECT) == x["added"] and -sum(x[k] for k in SINK) == x["removed"]
        assert 0 <= x["sold_seats"] <= x["capacity"]
        assert 12 <= x["squad"] <= 18 and 12 <= x["next_size"] <= 18
        assert x["academy_left"] <= 4
    assert sum(x["sold"] + x["bought"] for x in group) == 0
    assert sum(x["amount"] for x in sales) == sum(x["sold"] for x in group)
    assert sum(scale(x["amount"], 5) for x in sales) == -sum(x["tax"] for x in group)
    assert all(scale(x["value"], 80) <= x["amount"] <= scale(x["value"], 120) for x in sales)
    assert sum(x["opening"] + x["added"] - x["removed"] - x["closing"] for x in group) == 0


def period(n):
    return "01" if n == 1 else ("02-10" if n <= 10 else "11-20")


def run(folder):
    summary = defaultdict(list)
    windows = defaultdict(Counter)
    results = [(v, n) for v in MAIN for n in GROUPS] + [(v, 256) for v in SENS] + [(PILOT, 256)]
    count = 0
    for variant, managers in results:
        name = variant.name
        annual, price, reviews = defaultdict(list), defaultdict(list), Counter()
        seed_list = SEEDS if not variant.pilot else SEEDS[:1]
        for seed in seed_list:
            path = folder / f"{name}-{managers}-{seed}"
            by_season = defaultdict(list)
            for x in read(path / "transfers.csv"):
                by_season[x["s"]].append(x)
            previous = {}
            for season, rows in groupby(read(path / "clubs.csv"), lambda r: r["s"]):
                group = list(rows)
                sales = by_season[season]
                check(group, sales)
                count += 1
                for row in group:
                    row["seed"] = seed
                    if season > 1:
                        last = previous[row["id"]]
                        assert last["closing"] == row["opening"] and last["next"] == row["tier"]
                        assert last["next_size"] == row["initial_size"]
                    previous[row["id"]] = row
                ratios = [x["amount"] / x["value"] for x in sales]
                annual[season].extend(group)
                price[season].extend(ratios)
                reviews[season] += flags(sales)
                if variant in MAIN and season in (1, 10, 20):
                    summary["seeds"].append(
                        dict(
                            method=name,
                            managers=managers,
                            seed=seed,
                            s=season,
                            total_wan=round(sum(x["closing"] for x in group) / W, 3),
                            price_index=round(mean(ratios) * 100, 3) if ratios else "",
                            transfers=len(ratios),
                            **stats(group),
                        )
                    )
                if name == "none" and seed == SEEDS[0] and managers == 256 and season in (1, 10, 20):
                    summary["clubs"].extend(group)
            if name == "none":
                for label in ("supply", "demand"):
                    for x in read(path / f"{label}.csv"):
                        window = period(x["s"])
                        key = (label, managers, window, x["tier"], x["pos"], x["band"])
                        windows[key].update(
                            {k: v for k, v in x.items() if k not in ("s", "day", "tier", "pos", "band")}
                        )
        assert len(annual) == (12 if variant.pilot else 20)
        for season, group in annual.items():
            if variant not in MAIN and not variant.pilot and season not in (1, 4, 10, 20):
                continue
            k = len(seed_list)
            card = dict(
                method=name,
                managers=managers,
                s=season,
                total_wan=round(sum(r["closing"] for r in group) / (k * W), 2),
                price_index=round(mean(price[season]) * 100, 3) if price[season] else "",
                transfers=round(len(price[season]) / k, 2),
                free_deals=round(sum(r["free_n"] for r in group) / k, 2),
                flags=round(reviews[season] / k, 2),
                activated=sum(r["enabled"] for r in group) / 256,
                stars=round(sum(r["initial_stars"] for r in group) / k, 2),
                pool=round(mean(r["free_pool"] for r in group), 2),
                **stats(group),
            )
            summary[
                "trajectories" if variant in MAIN else "sensitivity" if not variant.pilot else "pilot"
            ].append(card)
            if variant in MAIN and season in (1, 5, 10, 15, 20):
                for tier in range(1, 5):
                    g = [x for x in group if x["tier"] == tier]
                    summary["levels"].append(
                        dict(method=name, managers=managers, s=season, tier=tier, **stats(g))
                    )
            if name == "none" and managers == 256 and season in (1, 5, 10, 15, 20):
                for style in STYLES:
                    g = [r for r in group if r["style"] == style]
                    summary["styles"].append(
                        dict(
                            s=season, style=style, top=pct(sum(x["tier"] == 1 for x in g), len(g)), **stats(g)
                        )
                    )
        if variant in MAIN:
            for first, last in [(1, 10), (11, 20)]:
                g = [x for s in range(first, last + 1) for x in annual[s]]
                rx = [i for s in range(first, last + 1) for i in price[s]]
                summary["windows"].append(
                    dict(
                        method=name,
                        managers=managers,
                        first=first,
                        last=last,
                        transfers=round(len(rx) / (len(seed_list) * (last - first + 1)), 2),
                        price_index=round(mean(rx) * 100, 3),
                        **stats(g),
                    )
                )
        print("verified", name, managers, count, flush=True)
    for (label, managers, window, tier, pos, band), row in sorted(windows.items()):
        summary[label].append(dict(managers=managers, period=window, tier=tier, pos=pos, band=band, **row))
    assert count == (len(MAIN) * len(GROUPS) + len(SENS)) * len(SEEDS) * 20 + 12
    for key, rows in summary.items():
        save(OUT / f"{key}.csv", rows)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", type=Path, default=ROOT / ".cache/fin11/runs")
    run(parser.parse_args().out)
