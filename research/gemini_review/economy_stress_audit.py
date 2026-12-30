"""Independent FIN-11 economy stress & long-run audit (read-only on repo; outputs to research/gemini_review/out/)."""

from __future__ import annotations

import csv
import json
import math
import sys
from collections import Counter, defaultdict
from concurrent.futures import ProcessPoolExecutor
from dataclasses import replace
from pathlib import Path
from random import Random
from statistics import mean, median

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "research/economy"))

from competition import Competition
from market import clear, renew
from rosters import INJECT, SINK, STYLES, Club, Player, opening, starters, strength
from rules import (
    BUILD,
    BUILD_COUNT,
    BUILD_DAYS,
    MAX_SQUAD,
    MIN_SQUAD,
    RETIRE,
    TIERS,
    UNIT,
    L,
    Variant,
    adjustment,
    buying_power,
    can_recover,
    cap,
    expected_wage,
    luxury,
    reference,
    relief,
    salary_day,
    salary_span,
    scale,
)

OUT_DIR = Path(__file__).resolve().parent / "out"
OUT_DIR.mkdir(parents=True, exist_ok=True)
CHECKPOINTS = (1, 3, 5, 10, 20, 30, 50, 100)
SEEDS = (1222, 2026, 869)


def gini(values: list[float]) -> float:
    """Standard Gini coefficient (clamps negative values to 0 for standard interpretation)."""
    arr = sorted(max(0.0, float(v)) for v in values)
    n = len(arr)
    total = sum(arr)
    if n == 0 or total <= 0:
        return 0.0
    weighted = sum((2 * i - n + 1) * x for i, x in enumerate(arr))
    return weighted / (n * total)


def quantile(values: list[float], q: float) -> float:
    if not values:
        return 0.0
    arr = sorted(values)
    idx = min(len(arr) - 1, max(0, int(math.ceil(q * len(arr))) - 1))
    return arr[idx]


def squad_value(club: Club, s: int) -> int:
    return sum(p.quote(s) for p in club.players)


def wage_charge(c: Club, day: int):
    if day in (4, 11, 18, 25):
        c.post("tv", c.tv)
    if day == 15:
        c.post("sponsor", c.guaranteed - c.guaranteed // 2)
    c.post("wages", -sum(salary_day(p.wage, day) for p in c.players))
    c.post("excess", -salary_day(luxury(c.wage, c.tier, c.v, c.exempt), day))


def apply_choices_and_shocks(c: Club, rng_choice: Random, rng_shock: Random, free: list[Player], spendthrift: bool = False):
    if c.style == "trust" or c.crisis:
        return
    if c.style in ("trade", "shark") and len(c.players) >= 15:
        candidates = [p for p in c.players if p.age >= 31 and c.may_sell(p) and not p.listed]
        if candidates:
            p = min(candidates, key=lambda x: x.rating)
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
    build_ok = (
        c.style in ("trade", "balanced", "spendthrift")
        and c.seats < 8500
        and (c.last_rank <= 3 or spendthrift)
        and c.s >= 2
        and (c.cash > L[c.tier].budget or spendthrift)
        and c.can_pay(BUILD * BUILD_COUNT, day=2)
    )
    if build_ok:
        c.post("build", -BUILD * BUILD_COUNT)
        c.building = True
    # Shocks (medical)
    hurts = sum(rng_shock.random() < 0.50 for _ in range(5))
    reduction = 0.0
    for _ in range(hurts):
        value = rng_shock.choice((1, 1, 2, 3))
        fee = UNIT * (5500, 13500, 25500)[value - 1]
        treat = c.style not in ("trust", "youth", "hoarder") and (value > 1 or c.style in ("keep", "spendthrift"))
        if treat and c.can_pay(fee, day=2):
            c.post("medical", -fee)
            reduction += 0.5 * value
        else:
            reduction += value
    c.reduction = 0.15 * reduction
    c.power = strength(c.players) - c.reduction


def finish_club(c: Club, enabled: bool):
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
    c.post("levy", -adjustment(method, c.cash, c.tier, earned))
    keeper = min((p for p in c.players if p.pos == "GK"), key=lambda p: p.wage)
    base = [keeper] + sorted((p for p in c.players if p != keeper), key=lambda p: p.wage)[:11]
    need = sum(salary_span(p.wage, 22, 28) for p in base)
    if c.cash < 0:
        c.crisis = True
        support = relief(eligible=True, necessary=0, balance=c.cash, confirmed=0, approved=0, qualifying=need, already=0)
        c.post("aid", support)
        c.reliefs += int(support > 0)
    if c.crisis and can_recover(c.cash, 0):
        c.crisis = False


def run_long_horizon(
    label: str,
    seed: int,
    managers: int,
    v: Variant,
    years: int = 100,
    extreme_mode: bool = False,
    late_join_season: int | None = None,
    fix_double_relegation_exempt: bool = False,
):
    clubs = opening(seed, managers, v, guard_initial_wage=v.protect)
    # Assign extreme archetypes if requested (16 clubs each across tiers)
    archetype_map: dict[int, str] = {}
    if extreme_mode:
        # Pick evenly across tiers (every 4th club)
        extremes = ("hoarder", "shark", "youth_max", "spendthrift")
        for idx in range(64):
            cid = idx * 4
            arch = extremes[idx % 4]
            archetype_map[cid] = arch
            # Map to base style understood by rosters/market where needed
            if arch == "hoarder":
                clubs[cid].owner = clubs[cid].style = "keep"
            elif arch == "shark":
                clubs[cid].owner = clubs[cid].style = "trade"
            elif arch == "youth_max":
                clubs[cid].owner = clubs[cid].style = "youth"
            elif arch == "spendthrift":
                clubs[cid].owner = clubs[cid].style = "trade"

    free: list[Player] = []
    ratios: list[float] = []
    enabled = False
    snapshots: dict[int, dict] = {}
    super_champs_history: list[tuple[int, int]] = []  # (season, club_id)
    relegation_records: list[dict] = []
    relegated_watch: dict[int, list[dict]] = defaultdict(list)  # club_id -> active watch records
    late_joiners: dict[int, dict] = {}  # club_id -> tracker
    prior_exempt: set[int] = set()

    for s in range(1, years + 1):
        if len(ratios) >= 2:
            if min(ratios[-2:]) >= 1.90:
                enabled = True
            if max(ratios[-2:]) <= 1.65:
                enabled = False

        key = seed * 10_000_000 + s * 10_000
        # Late-joining new managers at exact season
        if late_join_season is not None and s == late_join_season:
            t4_ai = [c for c in clubs if c.tier == 4 and c.owner == "auto"]
            t4_ai.sort(key=lambda x: x.cash)
            # Pick 8 from bottom half and 8 from upper half of Tier 4
            picks = t4_ai[:8] + t4_ai[len(t4_ai) // 2 : len(t4_ai) // 2 + 8]
            for j, c in enumerate(picks):
                c.owner = c.style = ("youth", "balanced", "trade")[j % 3]
                late_joiners[c.id] = {
                    "club_id": c.id,
                    "join_season": s,
                    "style": c.owner,
                    "join_cash_wan": round(c.cash / (10000 * UNIT), 2),
                    "join_ovr": round(strength(c.players), 2),
                    "first_promo_delta": None,
                    "first_super_delta": None,
                    "titles_after_join": 0,
                    "ever_crisis": False,
                }

        # Free agent retirement
        active_free = []
        for p in free:
            if p.age >= 34 and Random(key + 1000 + p.id).randrange(100) < RETIRE[min(p.age - 34, 5)]:
                continue
            active_free.append(p)
        free = active_free

        for c in clubs:
            c.style = c.owner
            was_exempt = c.id in prior_exempt
            c.open(s, v, Random(key + c.id))
            if fix_double_relegation_exempt and was_exempt and c.exempt:
                # Re-verify: only allow exempt if old wage wasn't already over prior tier cap
                c.exempt = False
            # Override behavior for extreme archetypes
            arch = archetype_map.get(c.id)
            if arch == "hoarder":
                # Minimal youth grade 0, stable sponsor, refund diff in opening
                old_fee = -c.flow["academy"]
                from rules import academy_input
                new_fee, c.input = academy_input(c.tier, 0, v)
                c.post("academy", old_fee - new_fee)
                c.grade = 0
                c.performance = False
            elif arch == "spendthrift":
                c.performance = True
                old_fee = -c.flow["academy"]
                from rules import academy_input
                new_fee, c.input = academy_input(c.tier, 4, v)
                c.post("academy", old_fee - new_fee)
                c.grade = 4

        prior_exempt = {c.id for c in clubs if c.exempt}

        league = Competition(clubs, key + 9000, v)
        season_deals = 0
        season_free_deals = 0
        season_trade_vol = 0
        season_ceiling = 0
        for day in range(1, 29):
            if day in v.windows:
                # For extreme hoarders, temporarily disable buying by marking style="trust" during market clear
                saved_styles = {}
                if extreme_mode:
                    for cid, arch in archetype_map.items():
                        if arch == "hoarder":
                            saved_styles[cid] = clubs[cid].style
                            clubs[cid].style = "trust"
                stats, _ = clear(clubs, free, s, Random(key + 4000 + day), v, [], day)
                for cid, st in saved_styles.items():
                    clubs[cid].style = st
                for (tier, _, _), row in stats.items():
                    if tier > 0:
                        season_deals += row["deals"]
                        season_trade_vol += row["fee"]
                        season_ceiling += row["ceiling"]
                    else:
                        season_free_deals += row["deals"]
                for c in clubs:
                    if day == 2:
                        arch = archetype_map.get(c.id)
                        apply_choices_and_shocks(
                            c,
                            Random(key + 1000 + c.id),
                            Random(key + 2000 + c.id),
                            free,
                            spendthrift=(arch == "spendthrift"),
                        )
                    c.power = strength(c.players) - c.reduction
            if day == 2 + BUILD_DAYS:
                for c in clubs:
                    if c.building:
                        c.seats += BUILD_COUNT
            if day == 22:
                for c in clubs:
                    arch = archetype_map.get(c.id)
                    if arch == "hoarder":
                        # Only urgent renewals to stay at 12
                        old = c.style
                        c.style = "trust"
                        renew(c, Random(key + 3000 + c.id))
                        c.style = old
                    else:
                        renew(c, Random(key + 3000 + c.id))
            for c in clubs:
                wage_charge(c, day)
            league.run(day)

        for p in free:
            p.next_year(0.20, Random(key + 5000 + p.id))

        preexisting = Counter(p.pos for p in free) if v.intake else len(free)
        for c in clubs:
            finish_club(c, enabled)
            c.close_careers(Random(key + 6000 + c.id), free, preexisting)

        # Track Super League champions (group % 8 == 0, rank == 1)
        for c in clubs:
            if c.tier == 1 and c.rank == 1:
                super_champs_history.append((s, c.id))
                if c.id in late_joiners:
                    late_joiners[c.id]["titles_after_join"] += 1

        # Track relegation watches
        for c in clubs:
            nxt = TIERS[c.next_group % 8]
            for rec in relegated_watch[c.id]:
                age_post = s - rec["rel_season"]
                if 1 <= age_post <= 5:
                    if c.crisis:
                        rec["crisis_seasons"] += 1
                    if c.flow["aid"] > 0:
                        rec["aid_seasons"] += 1
                    if nxt > c.tier:
                        rec["double_relegated"] = True
                    if nxt <= rec["from_tier"] and rec["bounced_back"] is None:
                        rec["bounced_back"] = age_post
            if nxt > c.tier and s <= years - 5:
                rec = {
                    "club_id": c.id,
                    "rel_season": s,
                    "from_tier": c.tier,
                    "to_tier": nxt,
                    "wage_at_rel_wan": round(c.wage / (10000 * UNIT), 2),
                    "cash_at_rel_wan": round(c.cash / (10000 * UNIT), 2),
                    "crisis_seasons": 0,
                    "aid_seasons": 0,
                    "double_relegated": False,
                    "bounced_back": None,
                }
                relegated_watch[c.id].append(rec)
                relegation_records.append(rec)

            # Track late joiners
            if c.id in late_joiners:
                lj = late_joiners[c.id]
                if c.crisis:
                    lj["ever_crisis"] = True
                if nxt < 4 and lj["first_promo_delta"] is None:
                    lj["first_promo_delta"] = s - lj["join_season"] + 1
                if nxt == 1 and lj["first_super_delta"] is None:
                    lj["first_super_delta"] = s - lj["join_season"] + 1

        # Compute season metrics BEFORE advancing tier
        cashes = [c.cash / (10000 * UNIT) for c in clubs]
        wealths = [(c.cash + squad_value(c, s)) / (10000 * UNIT) for c in clubs]
        ext_in = sum(sum(c.flow[k] for k in INJECT) for c in clubs) / (10000 * UNIT)
        ext_out = sum(-sum(c.flow[k] for k in SINK) for c in clubs) / (10000 * UNIT)
        wages_paid = sum(-c.flow["wages"] for c in clubs) / (10000 * UNIT)
        aid_clubs = sum(1 for c in clubs if c.flow["aid"] > 0)
        crisis_clubs = sum(1 for c in clubs if c.crisis)
        neg_clubs = sum(1 for c in clubs if c.cash < 0)
        buy_ok = sum(1 for c in clubs if buying_power(c.tier, v, c.cash, c.wage, len(c.players)) >= 1)
        all_vals = [p.quote(s) / (10000 * UNIT) for c in clubs for p in c.players]
        promoted_clubs = [c for c in clubs if c.up]
        promoted_stay = sum(1 for c in promoted_clubs if TIERS[c.next_group % 8] <= c.tier)
        t4_orig_in_t1 = sum(1 for c in clubs if c.original == 4 and c.tier == 1)

        if s in CHECKPOINTS:
            # Champion concentration over last 10 seasons (up to 40 titles)
            recent_champs = [cid for yr, cid in super_champs_history if s - 9 <= yr <= s]
            champ_counts = Counter(recent_champs)
            snapshots[s] = {
                "scenario": label,
                "seed": seed,
                "season": s,
                "total_cash_wan": round(sum(cashes), 1),
                "net_inject_wan": round(ext_in - ext_out, 1),
                "wage_to_income_pct": round(100 * wages_paid / max(1e-6, ext_in), 2),
                "cash_p10": round(quantile(cashes, 0.10), 2),
                "cash_p50": round(median(cashes), 2),
                "cash_p90": round(quantile(cashes, 0.90), 2),
                "cash_gini": round(gini(cashes), 4),
                "wealth_gini": round(gini(wealths), 4),
                "top10_cash_share_pct": round(100 * sum(sorted(cashes)[-26:]) / max(1e-6, sum(max(0.0, x) for x in cashes)), 2),
                "top10_wealth_share_pct": round(100 * sum(sorted(wealths)[-26:]) / max(1e-6, sum(wealths)), 2),
                "paid_deals": season_deals,
                "free_deals": season_free_deals,
                "ceiling_pct": round(100 * season_ceiling / max(1, season_deals), 1),
                "val_p25": round(quantile(all_vals, 0.25), 2),
                "val_p50": round(median(all_vals), 2),
                "val_p75": round(quantile(all_vals, 0.75), 2),
                "val_p95": round(quantile(all_vals, 0.95), 2),
                "free_pool": len(free),
                "crisis_pct": round(100 * crisis_clubs / 256, 2),
                "aid_pct": round(100 * aid_clubs / 256, 2),
                "neg_cash_pct": round(100 * neg_clubs / 256, 2),
                "can_buy_core_pct": round(100 * buy_ok / 256, 2),
                "levy_active": int(enabled),
                "unique_super_champs_10s": len(champ_counts),
                "max_titles_10s": max(champ_counts.values()) if champ_counts else 0,
                "promoted_stay_pct": round(100 * promoted_stay / max(1, len(promoted_clubs)), 1) if promoted_clubs else 0.0,
                "t4_orig_in_t1": t4_orig_in_t1,
            }

        # Advance club tiers & record ratio for adaptive levy
        ratios.append(median(c.cash / L[c.tier].budget for c in clubs))
        for c in clubs:
            nxt = TIERS[c.next_group % 8]
            c.up = nxt < c.tier
            c.down = nxt > c.tier
            c.last_rank = c.rank
            c.group = c.next_group
            c.tier = nxt

    # Extreme archetype summary at final season
    arch_summary = {}
    if extreme_mode:
        groups = defaultdict(list)
        for c in clubs:
            groups[archetype_map.get(c.id, "standard")].append(c)
        champ_counter = Counter(cid for _, cid in super_champs_history)
        for name, grp in groups.items():
            arch_summary[name] = {
                "count": len(grp),
                "cash_p50_wan": round(median(c.cash / (10000 * UNIT) for c in grp), 1),
                "wealth_p50_wan": round(median((c.cash + squad_value(c, years)) / (10000 * UNIT) for c in grp), 1),
                "ovr_mean": round(mean(strength(c.players) for c in grp), 2),
                "tier1_pct": round(100 * sum(1 for c in grp if c.tier == 1) / len(grp), 1),
                "super_titles_per_16": round(16 * sum(champ_counter[c.id] for c in grp) / len(grp), 2),
                "avg_reliefs": round(mean(c.reliefs for c in grp), 3),
                "crisis_end_pct": round(100 * sum(1 for c in grp if c.crisis) / len(grp), 1),
            }

    return snapshots, relegation_records, list(late_joiners.values()), arch_summary


def audit_age_valuation_distortion():
    """Analytical check of reference value & wage vs expected remaining career for ages 25-39."""
    # Compute expected remaining seasons from retirement Markov chain
    exp_rem = {}
    for age in range(42, 24, -1):
        if age < 34:
            p_ret = 0.0
        else:
            p_ret = RETIRE[min(age - 34, 5)] / 100.0
        # If player does not retire at start of season, they play 1 season + survive to age+1
        exp_rem[age] = (1.0 - p_ret) * (1.0 + exp_rem.get(age + 1, 0.0))

    rows = []
    for age in (25, 28, 30, 32, 34, 35, 36, 37, 38, 39):
        val = reference(72, age, 2) / (10000 * UNIT)
        wage = expected_wage(72, 82) / (10000 * UNIT)
        rem = exp_rem[age]
        rows.append({
            "age": age,
            "ovr": 72,
            "ref_value_2yr_wan": round(val, 2),
            "wage_82pct_wan": round(wage, 2),
            "retire_prob_pct": 0 if age < 34 else RETIRE[min(age - 34, 5)],
            "expected_rem_seasons": round(rem, 2),
            "value_per_expected_season_wan": round(val / max(0.01, rem), 2),
        })
    return rows


def _worker(job):
    return job[0], run_long_horizon(*job[1:])


def main():
    base_v = Variant("base82_1w", reserve="adaptive", wage_pct=82, bids=55, intake=True, protect=True, cautious=True, windows=(2,))
    weekly_v = replace(base_v, name="base82_4w", windows=(2, 9, 16, 23))
    highfreq_cautious = replace(base_v, name="hf82_9w_cautious", windows=(2, 5, 8, 11, 14, 17, 20, 23, 26))
    highfreq_nocautious = replace(highfreq_cautious, name="hf82_9w_nocautious", cautious=False)
    highfreq_80 = replace(highfreq_nocautious, name="hf80_9w_nocautious", wage_pct=80)

    scenarios = [
        ("A1_82_cautious_1w_256m", 256, base_v, 100),
        ("A2_82_cautious_4w_256m", 256, weekly_v, 100),
        ("A3a_82_cautious_9w_256m", 256, highfreq_cautious, 100),
        ("A3b_82_nocautious_9w_256m", 256, highfreq_nocautious, 100),
        ("A3c_80_nocautious_9w_256m", 256, highfreq_80, 100),
        ("A4_all_AI_82_1w_0m", 0, base_v, 100),
    ]

    jobs = []
    for label, mgrs, var, yrs in scenarios:
        for seed in SEEDS:
            jobs.append((("exp1", label, seed), label, seed, mgrs, var, yrs, False, None, False))
    for seed in SEEDS:
        jobs.append((("exp2", seed), "extreme_50s", seed, 256, weekly_v, 50, True, None, False))
    for join_s in (20, 50):
        for seed in SEEDS:
            jobs.append((("exp4", join_s, seed), f"late_join_s{join_s}", seed, 8, weekly_v, join_s + 20, False, join_s, False))

    exp1_by_label = defaultdict(lambda: defaultdict(list))
    all_rows = []
    rel_all = []
    ext_agg = defaultdict(list)
    lj_by_s = defaultdict(list)

    with ProcessPoolExecutor(max_workers=6) as pool:
        for tag, (snaps, rels, ljs, arch) in pool.map(_worker, jobs):
            kind = tag[0]
            if kind == "exp1":
                _, label, _ = tag
                for s, row in snaps.items():
                    all_rows.append(row)
                    exp1_by_label[label][s].append(row)
                if label == "A2_82_cautious_4w_256m":
                    rel_all.extend(rels)
            elif kind == "exp2":
                for k, d in arch.items():
                    ext_agg[k].append(d)
            elif kind == "exp4":
                _, join_s, _ = tag
                lj_by_s[join_s].extend(ljs)

    print("=== EXP 1: 100-SEASON CONVERGENCE & HIGH-FREQUENCY MARKET STRESS (3 seeds) ===", flush=True)
    summary_by_scn = {}
    for label, _, _, _ in scenarios:
        by_s = exp1_by_label[label]
        summary_by_scn[label] = {}
        print(f"\n--- {label} (mean of {len(SEEDS)} seeds) ---", flush=True)
        print("  S  | CashTot | NetInj | Wage/In | P10/P50/P90 | CGini | WGini | Deals | FreePool | Crisis% | Aid% | Buy% | Levy | UChmp | StUp%")
        for s in CHECKPOINTS:
            rows = by_s[s]
            avg = lambda k: mean(r[k] for r in rows)
            summary_by_scn[label][s] = {k: round(avg(k), 3) for k in rows[0] if k not in ("scenario", "seed", "season")}
            print(
                f" {s:3d} | {avg('total_cash_wan'):7.0f} | {avg('net_inject_wan'):+6.0f} | {avg('wage_to_income_pct'):6.1f}% | "
                f"{avg('cash_p10'):3.0f}/{avg('cash_p50'):3.0f}/{avg('cash_p90'):4.0f} | {avg('cash_gini'):.3f} | {avg('wealth_gini'):.3f} | "
                f"{avg('paid_deals'):5.0f} | {avg('free_pool'):8.0f} | {avg('crisis_pct'):6.2f}% | {avg('aid_pct'):4.2f}% | "
                f"{avg('can_buy_core_pct'):4.1f}% | {avg('levy_active'):.2f} | {avg('unique_super_champs_10s'):5.1f} | {avg('promoted_stay_pct'):5.1f}%"
            )

    with (OUT_DIR / "long_horizon_100s.csv").open("w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=list(all_rows[0].keys()))
        w.writeheader()
        w.writerows(all_rows)

    print("\n=== EXP 2: EXTREME HUMAN STRATEGIES SHOWDOWN (50 seasons, 4w market, 3 seeds) ===")
    ext_summary = {}
    for k, lst in ext_agg.items():
        ext_summary[k] = {m: round(mean(x[m] for x in lst), 2) for m in lst[0]}
        print(f"  {k:12s}: {ext_summary[k]}")

    print("\n=== EXP 3: RELEGATION DEATH SPIRAL TRACKER (50-95s, 4w market, 3 seeds) ===")
    rel_summary = {}
    for from_tier in (1, 2, 3):
        sub = [r for r in rel_all if r["from_tier"] == from_tier]
        rel_summary[f"tier_{from_tier}_to_{from_tier+1}"] = {
            "count": len(sub),
            "ever_crisis_5s_pct": round(100 * sum(1 for r in sub if r["crisis_seasons"] > 0) / max(1, len(sub)), 2),
            "ever_aid_5s_pct": round(100 * sum(1 for r in sub if r["aid_seasons"] > 0) / max(1, len(sub)), 2),
            "double_relegated_pct": round(100 * sum(1 for r in sub if r["double_relegated"]) / max(1, len(sub)), 2),
            "bounce_back_5s_pct": round(100 * sum(1 for r in sub if r["bounced_back"] is not None) / max(1, len(sub)), 2),
        }
        print(f"  Tier {from_tier}->{from_tier+1}: {rel_summary[f'tier_{from_tier}_to_{from_tier+1}']}")

    print("\n=== EXP 4: LATE-JOINING NEW MANAGER CATCH-UP (Join at S20 & S50 in 8-manager mature AI world) ===")
    lj_summary = {}
    for join_s in (20, 50):
        joined = lj_by_s[join_s]
        promo_deltas = [x["first_promo_delta"] for x in joined if x["first_promo_delta"] is not None]
        super_deltas = [x["first_super_delta"] for x in joined if x["first_super_delta"] is not None]
        lj_summary[f"join_s{join_s}"] = {
            "sample_clubs": len(joined),
            "avg_join_cash_wan": round(mean(x["join_cash_wan"] for x in joined), 1),
            "avg_join_ovr": round(mean(x["join_ovr"] for x in joined), 2),
            "promoted_within_20s_pct": round(100 * len(promo_deltas) / max(1, len(joined)), 1),
            "median_seasons_to_promo": round(median(promo_deltas), 1) if promo_deltas else None,
            "reached_super_within_20s_pct": round(100 * len(super_deltas) / max(1, len(joined)), 1),
            "median_seasons_to_super": round(median(super_deltas), 1) if super_deltas else None,
            "won_super_title_pct": round(100 * sum(1 for x in joined if x["titles_after_join"] > 0) / max(1, len(joined)), 1),
            "ever_crisis_pct": round(100 * sum(1 for x in joined if x["ever_crisis"]) / max(1, len(joined)), 1),
        }
        print(f"  Join S{join_s}: {lj_summary[f'join_s{join_s}']}")

    print("\n=== EXP 5: HIGH-AGE VALUATION & WAGE DISTORTION (OVR 72) ===")
    age_rows = audit_age_valuation_distortion()
    for r in age_rows:
        print(f"  Age {r['age']}: RefVal={r['ref_value_2yr_wan']:5.2f}万  Wage={r['wage_82pct_wan']:4.2f}万  RetProb={r['retire_prob_pct']:2d}%  ExpRem={r['expected_rem_seasons']:4.2f}s  Val/ExpSeason={r['value_per_expected_season_wan']:5.2f}万")

    report = {
        "exp1_long_horizon": summary_by_scn,
        "exp2_extreme_strategies": ext_summary,
        "exp3_relegation_spiral": rel_summary,
        "exp4_late_joiners": lj_summary,
        "exp5_age_valuation": age_rows,
    }
    (OUT_DIR / "economy_stress_summary.json").write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"\nSaved results to {OUT_DIR}")


if __name__ == "__main__":
    main()
