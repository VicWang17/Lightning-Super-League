"""FIN-11 Monte Carlo experiment. No DB, no balance changes, no gameplay imports."""

import argparse
import csv
from collections import Counter
from concurrent.futures import ProcessPoolExecutor
from pathlib import Path
from random import Random
from statistics import median

from competition import Competition
from market import clear, renew
from rosters import INJECT, ROOT, SINK, STYLES, TRANSFER, opening, starters, strength
from rules import (
    BUILD,
    BUILD_COUNT,
    BUILD_DAYS,
    SEEDS,
    TIERS,
    UNIT,
    L,
    Variant,
    adjustment,
    can_recover,
    luxury,
    relief,
    salary_day,
    salary_span,
    scale,
)

PILOT = Variant("pilot", pilot=True)
MAIN = [
    Variant("none"),
    Variant("annual", "annual"),
    Variant("windfall", "windfall"),
    Variant("buffer", "buffer"),
    Variant("adaptive", "adaptive"),
]
SENS = [
    Variant("cap_low", cap_pct=90),
    Variant("cap_high", cap_pct=110),
    Variant("pay_up", wage_pct=110),
    Variant("pay_down", wage_pct=90),
    Variant("cheap", cash_pct=80),
    Variant("deep", cash_pct=120),
    Variant("costly_free", fee_pct=5),
    Variant("gate_down", ticket_pct=85),
    Variant("market_quiet", availability=50),
    Variant("market_busy", availability=150),
    Variant("youth_equal", youth_share=100),
    Variant("youth_heavy", youth_share=60),
    Variant("shock", shock=True, turnover=True),
    Variant("soft_tax", tax_pct=30),
    Variant("high_tax", tax_pct=100),
    Variant("narrow", hard_pct=105),
    Variant("wide", hard_pct=120),
    Variant("weekly", windows=(2, 9, 16, 23)),
    Variant("weekly_guard", "adaptive", bids=55, intake=True, windows=(2, 9, 16, 23)),
]
PROBE = [
    Variant("bids", bids=55),
    Variant("supply", intake=True),
    Variant("candidate", "adaptive", bids=55, intake=True),
]
GROUPS = (0, 8, 256)


def save(path, rows):
    if not rows:
        return
    keys = list(dict.fromkeys(k for r in rows for k in r))
    with path.open("w", encoding="utf-8", newline="") as f:
        out = csv.DictWriter(f, fieldnames=keys, lineterminator="\n", restval=0)
        out.writeheader()
        out.writerows(rows)


def wage_charge(c, day):
    if day in (4, 11, 18, 25):
        c.post("tv", c.tv)
    if day == 15:
        c.post("sponsor", c.guaranteed - c.guaranteed // 2)
    c.post("wages", -sum(salary_day(p.wage, day) for p in c.players))
    c.post("excess", -salary_day(luxury(c.wage, c.tier, c.v, c.exempt), day))


def choices(c, rng, free):
    if c.style in ("trust",) or c.crisis:
        return
    if c.style == "trade" and len(c.players) >= 15:
        candidates = [p for p in c.players if p.age >= 31 and c.may_sell(p) and not p.listed]
        if candidates:
            p = min(candidates, key=lambda p: p.rating)
            if p not in starters(c.players):
                remaining = (p.end - c.s) * p.wage + salary_span(p.wage, 2, 28)
                amount = scale(remaining, 50)
                if c.can_pay(amount, -p.wage, 2):
                    c.post("dismissal", -amount)
                    c.remove(p)
                    p.dropped = c.id
                    p.dropped_at = (c.s - 1) * 28 + 2
                    p.wage = p.end = 0
                    free.append(p)
    if (
        c.style in ("trade", "balanced")
        and c.seats < 8500
        and c.last_rank <= 3
        and c.s >= 2
        and c.cash > L[c.tier].budget
        and c.can_pay(BUILD * BUILD_COUNT, day=2)
    ):
        c.post("build", -BUILD * BUILD_COUNT)
        c.building = True


def shocks(c, rng, abnormal):
    series = 8 if abnormal else 5
    chance = 0.80 if abnormal else 0.50
    hurts = sum(rng.random() < chance for _ in range(series))
    c.info["injuries"] = hurts
    reduction = 0
    for _ in range(hurts):
        value = rng.choice((1, 1, 2, 3))
        fee = UNIT * (5500, 13500, 25500)[value - 1]
        treat = c.style not in ("trust", "youth") and (value > 1 or c.style == "keep")
        if treat and c.can_pay(fee, day=2):
            c.post("medical", -fee)
            reduction += 0.5 * value
        else:
            reduction += value
    c.reduction = 0.15 * reduction
    c.power = strength(c.players) - c.reduction


def finish(c, enabled):
    c.post("rank", c.reward)
    c.post("cup", c.cup)
    if c.performance:
        score = c.wins * 3 + c.draws
        rate = min(65, score * 2)
        c.post("performance", scale(c.sponsorship, rate))
    earned = c.cash - c.opening
    method = c.v.reserve
    if method == "adaptive" and not enabled:
        method = "none"
    c.info["enabled"] = int(method != "none")
    c.post("levy", -adjustment(method, c.cash, c.tier, earned))
    keeper = min((p for p in c.players if p.pos == "GK"), key=lambda p: p.wage)
    base = [keeper] + sorted((p for p in c.players if p != keeper), key=lambda p: p.wage)[:11]
    need = sum(salary_span(p.wage, 22, 28) for p in base)
    if c.cash < 0:
        c.crisis = True
        support = relief(
            eligible=True, necessary=0, balance=c.cash, confirmed=0, approved=0, qualifying=need, already=0
        )
        c.post("aid", support)
        c.reliefs += int(support > 0)
    if c.crisis and can_recover(c.cash, 0):
        c.crisis = False


def simulate(seed, managers, v, years, out):
    clubs = opening(seed, managers, v, guard_initial_wage=v.protect)
    free = []
    accounts, markets, observations, trades = [], [], [], []
    before = sum(c.cash for c in clubs)
    ratios = []
    enabled = False
    for s in range(1, years + 1):
        if len(ratios) >= 2:
            if min(ratios[-2:]) >= 1.90:
                enabled = True
            if max(ratios[-2:]) <= 1.65:
                enabled = False
        key = seed * 10_000_000 + s * 10_000
        start = sum(c.cash for c in clubs)
        assert start == before
        active_free = []
        for p in free:
            if (
                p.age >= 34
                and Random(key + 1000 + p.id).randrange(100) < (8, 15, 25, 40, 60, 85)[min(p.age - 34, 5)]
            ):
                continue
            active_free.append(p)
        free = active_free
        for c in clubs:
            c.style = c.owner
            if v.turnover and c.id % 5 == 0 and s in (4, 5):
                c.style = "trust"
            if v.turnover and c.id % 5 == 0 and s == 6 and c.tier != 1:
                c.style = c.owner = STYLES[c.id % 4]
            c.open(s, v, Random(key + c.id))
        league = Competition(clubs, key + 9000, v)
        for day in range(1, 29):
            if day in v.windows:
                stats, scans = clear(clubs, free, s, Random(key + 4000 + day), v, trades, day)
                for (tier, pos, band), row in stats.items():
                    markets.append(dict(s=s, day=day, tier=tier, pos=pos, band=band, **row))
                for (tier, pos, band), row in scans.items():
                    observations.append(dict(s=s, day=day, tier=tier, pos=pos, band=band, **row))
                for c in clubs:
                    if day == 2:
                        choices(c, Random(key + 1000 + c.id), free)
                        shocks(c, Random(key + 2000 + c.id), v.shock and s in (3, 4, 7))
                    c.power = strength(c.players) - c.reduction
                    c.info["roster_rating"] = round(strength(c.players), 3)
                    c.info["core_value"] = int(median(p.quote(s) for p in starters(c.players)))
                    c.info["mean_age"] = round(sum(p.age for p in c.players) / len(c.players), 3)
                    c.info["peak_wage"] = max(p.wage for p in c.players)
                    c.info["squad"] = len(c.players)
            if day == 2 + BUILD_DAYS:
                for c in clubs:
                    if c.building:
                        c.seats += BUILD_COUNT
            if day == 22:
                for c in clubs:
                    renew(c, Random(key + 3000 + c.id))
            for c in clubs:
                wage_charge(c, day)
            league.run(day)
        for p in free:
            p.next_year(0.20, Random(key + 5000 + p.id))
        # Inspect unsold stock separately. Leaving the youth system never recycles IDs.
        preexisting = Counter(p.pos for p in free) if v.intake else len(free)
        for c in clubs:
            finish(c, enabled)
            c.info["final_pay"] = c.wage
            assert c.wage == sum(p.wage for p in c.players)
            assert c.flow["tv"] == L[c.tier].tv * 1000 * UNIT and c.flow["sponsor"] == c.guaranteed
            assert c.cash == c.opening + sum(c.flow.values())
            assert set(c.flow) <= set(INJECT + SINK + TRANSFER)
            c.close_careers(Random(key + 6000 + c.id), free, preexisting)
        players = [p.id for c in clubs for p in c.players + c.academy] + [p.id for p in free]
        assert len(players) == len(set(players))
        for c in clubs:
            nxt = TIERS[c.next_group % 8]
            if nxt < c.original and not c.first_rise:
                c.first_rise = s
            if nxt == 1 and c.original != 1 and not c.reached_top:
                c.reached_top = s
            if c.cash < 0 and not c.crisis:
                raise AssertionError("unrestricted overdraft")
            incoming = sum(c.flow[k] for k in INJECT)
            costs = -sum(c.flow[k] for k in SINK)
            row = dict(
                s=s,
                id=c.id,
                tier=c.tier,
                original=c.original,
                style=c.style,
                place=c.rank,
                next=nxt,
                up_last=int(c.up),
                stay_up=int(c.up and nxt <= c.tier),
                down_last=int(c.down),
                first_rise=c.first_rise,
                first_top=c.reached_top,
                partial=int(c.building),
                points=c.wins * 3 + c.draws,
                opening=c.opening,
                closing=c.cash,
                low=c.worst,
                cap=c.soft,
                floor=int(c.crisis),
                repeated=int(c.reliefs >= 2 and c.flow["aid"] > 0),
                sold_seats=c.occupied,
                capacity=c.inventory,
                paid_seats=c.sold,
                ground=c.seats,
                added=incoming,
                removed=costs,
                free_pool=len(free),
                academy_left=len(c.academy),
                next_size=len(c.players),
                next_power=round(strength(c.players), 3),
                **c.info,
                **{k: c.flow[k] for k in INJECT + SINK + TRANSFER},
            )
            accounts.append(row)
            c.up = nxt < c.tier
            c.down = nxt > c.tier
            c.last_rank = c.rank
            c.group = c.next_group
            c.tier = nxt
        ratios.append(median(r["closing"] / L[r["tier"]].budget for r in accounts[-256:]))
        before = sum(c.cash for c in clubs)
        assert before == start + sum(r["added"] - r["removed"] for r in accounts[-256:])
    path = out / f"{v.name}-{managers}-{seed}"
    path.mkdir(parents=True, exist_ok=True)
    for name, rows in [
        ("clubs", accounts),
        ("supply", markets),
        ("demand", observations),
        (
            "transfers",
            [dict(zip(("s", "seller", "buyer", "player", "value", "amount", "day"), r)) for r in trades],
        ),
    ]:
        save(path / f"{name}.csv", rows)
    return v.name, managers, seed, len(trades), len(free)


def launch(args):
    from dataclasses import replace

    seed, n, v, y, out = args
    if not v.pilot:
        v = replace(v, wage_pct=round(v.wage_pct * 0.85))
    return simulate(seed, n, v, y, out)


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("--only", nargs="+")
    p.add_argument("--pay", type=int, default=100)
    p.add_argument("--out", type=Path, default=ROOT / ".cache/fin11/runs")
    p.add_argument("--years", type=int, default=20)
    p.add_argument("--jobs", type=int, default=4)
    p.add_argument("--seeds", type=int, nargs="+", default=SEEDS)
    p.add_argument(
        "--matrix", choices=["single", "main", "pilot", "sensitivity", "probe", "all"], default="all"
    )
    args = p.parse_args()
    main = [(i, v) for i in GROUPS for v in MAIN]
    sens = [(256, v) for v in SENS]
    targets = {
        "probe": [(i, v) for i in GROUPS for v in [MAIN[0], MAIN[-1], *PROBE]],
        "single": [(256, Variant("none", wage_pct=args.pay))],
        "pilot": [(256, PILOT)],
        "main": main,
        "sensitivity": sens,
        "all": main + sens,
    }[args.matrix]
    tasks = [(seed, n, v, args.years, args.out) for seed in args.seeds for n, v in targets]
    if args.only:
        tasks = [a for a in tasks if a[2].name in args.only]
        if not tasks:
            raise ValueError("Unknown variant")
    with ProcessPoolExecutor(args.jobs) as workers:
        for j, result in enumerate(workers.map(launch, tasks)):
            print(j + 1, len(tasks), *result, flush=True)
