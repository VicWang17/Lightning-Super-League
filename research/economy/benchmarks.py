"""Auditable static comparisons for FIN-11. Money outputs in 10,000 units."""

from collections import defaultdict
from random import Random
from statistics import median

from analysis import OUT, W, pct, qt, save
from rosters import opening, strength
from rules import (
    ACADEMY,
    BUILD,
    BUILD_COUNT,
    GROUND_COST,
    SEATS,
    SEEDS,
    L,
    Variant,
    academy_input,
    box_office,
    cap,
    expected_wage,
    reference,
    salary_span,
    scale,
    sell_seats,
)

V = Variant("comparison", wage_pct=85)


def amounts():
    out = defaultdict(list)
    for ovr in (48, 55, 60, 64, 66, 68, 69, 71, 74, 76, 78, 80, 82, 85, 88, 90, 93, 96):
        wage = expected_wage(ovr, 85)
        for age in (18, 21, 24, 25, 29, 32, 35, 38):
            for years in (0, 1, 2, 3, 4):
                value = reference(ovr, age, years)
                bonus = scale(value, 2 if years else 1)
                out["prices"].append(
                    {
                        "ovr": ovr,
                        "age": age,
                        "years": years,
                        "wage": wage / W,
                        "value": value / W,
                        "start": scale(value, 80) / W,
                        "end": scale(value, 120) / W,
                        "signing": bonus / W,
                        "renewal_target": wage / W,
                        "proposed_floor": scale(wage, 90) / W,
                        "day15": salary_span(wage, 15, 28) / W,
                        "buy": ((value if years else 0) + bonus + wage) / W,
                        "sale_net": (value - scale(value, 5)) / W,
                        "comp_14": scale(salary_span(wage, 15, 28), 50) / W,
                    }
                )
    for t, x in L.items():
        for grade, share in enumerate(ACADEMY):
            amount, index = academy_input(t, grade, V)
            out["academy"].append(
                {
                    "tier": t,
                    "share": share,
                    "amount": amount / W,
                    "input": round(index, 4),
                    "entry_mean": round(48 + 5 * index, 3),
                    "potential_mean": round(65 + 9 * index, 3),
                    "extra_roll_pct": round(0.1 + 0.7 * index, 4),
                    "annual_multiplier": round(1 + 0.12 * index, 4),
                }
            )
        sold, subscriptions = sell_seats(t)
        # Same match demand at each capacity. No additional cup or play-off income.
        for band in range(3):
            for demand in sorted({4500, x.demand, 6000, 6500, 8000}):
                sales, gate = box_office(t, SEATS, sold, band, demand)
                added, surplus = box_office(t, SEATS + BUILD_COUNT, sold, band, demand)
                residual = (surplus - gate) * 7 - BUILD_COUNT * GROUND_COST
                out["attendance"].append(
                    {
                        "tier": t,
                        "band": band,
                        "draw": demand,
                        "sold": sold,
                        "crowd": sales + sold,
                        "subscriptions": subscriptions / W,
                        "gate": 7 * gate / W,
                        "total": (subscriptions + 7 * gate) / W,
                        "new_crowd": added + sold,
                        "return_wan": residual / W,
                        "payback_seasons": round(BUILD * BUILD_COUNT / residual, 2) if residual > 0 else "",
                    }
                )
    return out


def clubs(guard, variant=V):
    teams = defaultdict(list)
    for seed in SEEDS:
        group = opening(seed, 0, variant, guard_initial_wage=guard)
        elite = []
        for c in group:
            c.sample_seed = seed
            c.open(1, variant, Random(seed + c.id))
            teams[c.tier].append(c)
            elite.extend(p for p in c.players if p.ovr >= 90)
        assert len(elite) == 24
    for t, group in teams.items():
        x = L[t]
        value = reference(x.core, 25, 2)
        wage = expected_wage(x.core, variant.wage_pct)
        open_cash = group[0].cash
        bill = group[0].flow
        guaranteed = x.base + bill["subscriptions"] + bill["academy"] + bill["upkeep"]

        def count(c, pct_, value=value, wage=wage):
            bill = scale(value, pct_) + scale(value, 2)
            return max(
                [j for j in (1, 2, 3) if c.can_pay(j * bill, j * wage) and c.cash >= (bill + wage) * j] or [0]
            )

        cases = [count(c, 100) for c in group]
        if guard:
            assert set(cases) == {1}
        else:
            misses = [
                (c.sample_seed, c.id, c.info["initial_stars"]) for i, c in enumerate(group) if not cases[i]
            ]
            assert misses == ([(869, 128, 2)] if t == 1 else []), misses
        assert all(c.info["star_power"] == 0 for c in group)
        yield {
            "tier": t,
            "n": len(group),
            "cash": x.cash / W,
            "after": open_cash / W,
            "budget": x.budget / W,
            "soft": cap(t, V) / W,
            "hard": scale(cap(t, V), 112) / W,
            "core": x.core,
            "value": value / W,
            "expected": wage / W,
            "cost": (value + scale(value, 2) + wage) / W,
            "power": open_cash / (value + scale(value, 2) + wage),
            "one": sum(k == 1 for k in cases),
            "two_bargain": pct(sum(count(c, 80) >= 2 for c in group), len(group)),
            "ovr": median(strength(c.players) for c in group),
            "elite": sum(c.info["initial_stars"] for c in group),
            "payroll": median(c.wage for c in group) / W,
            "p90": qt([c.wage for c in group], 0.9) / W,
            "fixed_net": (guaranteed - median(c.wage for c in group)) / W,
            "seats": group[0].sold,
            "upkeep": -bill["upkeep"] / W,
            "subscriptions": bill["subscriptions"] / W,
            "tv": x.tv / 10,
            "stable": x.sponsor / 10,
        }


if __name__ == "__main__":
    out = amounts()
    out["opening_unprotected"] = list(clubs(False))
    out["opening"] = list(clubs(True))
    out["opening82"] = list(clubs(True, Variant("alt", wage_pct=82)))
    for name, batch in out.items():
        save(OUT / f"{name}.csv", batch)
        print(name, len(batch))
