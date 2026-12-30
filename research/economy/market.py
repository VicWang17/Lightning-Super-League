"""Batched 24-hour auctions, D21 renewals. Analysis only."""

from collections import Counter, defaultdict

from rosters import starters
from rules import MAX_SQUAD, MIN_SQUAD, L, expected_wage, scale


def position_band(p):
    name = "u60" if p.ovr < 60 else "60-69" if p.ovr < 70 else "70-79" if p.ovr < 80 else "80+"
    return p.pos, name


def listings(clubs, rng, v, day):
    market = []
    for c in clubs:
        if c.style == "trust":
            continue
        regular = set(starters(c.players))
        supply = [p for p in c.players if c.may_sell(p, day - 1)]
        supply.sort(key=lambda p: (p not in regular, p.end == c.s, p.age >= 30, p.wage), reverse=True)
        if not supply:
            continue
        propensity = {"auto": 0.64, "balanced": 0.74, "trade": 1, "keep": 0.31, "youth": 0.72}[c.style]
        count = int(rng.random() < propensity * v.availability / 100) + int(c.style == "trade")
        selected = [p for p in supply if p.listed]
        for p in supply:
            if len(selected) >= count:
                break
            if p not in selected:
                selected.append(p)
        if c.style == "trade" and len(supply) > 3 and rng.random() < 0.40:
            p = rng.choice(supply)
            if p not in selected:
                selected.append(p)
        for p in selected:
            v0 = p.quote(c.s)
            if not p.listed:
                p.listed = rng.randint(80, 98) if p.end == c.s or p.age >= 31 else rng.randint(93, 112)
            market.append((p, c, v0, scale(v0, p.listed)))
    return market


def winner(valid, c, p, day):
    # ts is a fractional arrival time. Eligibility is checked again at settlement.
    for amount, ts, b, bonus in sorted(valid, key=lambda x: (-x[0], x[1])):
        if len(b.players) >= MAX_SQUAD or (c and b.pairs[c.id] >= 2):
            continue
        if b.can_pay((amount if c else 0) + bonus, p.wage if c else amount, day):
            return amount, ts, b, bonus
    return None


def clear(clubs, free, s, rng, v, trade_log, day=2):
    offers = listings(clubs, rng, v, day)
    listed_count = len(offers)
    offers.extend((p, None, p.quote(s), expected_wage(p.ovr, v.wage_pct)) for p in free)
    bids = defaultdict(list)
    stat = defaultdict(Counter)
    scans = defaultdict(Counter)
    sold = set()

    def listing_key(p, c):
        return (c.tier if c else 0, *position_band(p))

    for p, c, quote, ask in offers:
        stat[listing_key(p, c)]["listings"] += 1
    for b in clubs:
        if b.style == "trust" or b.crisis or len(b.players) >= MAX_SQUAD:
            continue
        core = starters(b.players)
        line = sorted(p.rating for p in core if p.pos != "GK")
        # Managers have finite scouting attention. All use the same financial checks.
        sample = min(len(offers), {"auto": 18, "balanced": 30, "trade": 52, "keep": 14, "youth": 20}[b.style])
        shortlist = []
        if v.pilot:
            considered = rng.sample(offers, sample)
        else:
            market_n = min(listed_count, max(round(sample * 0.60), sample - len(free)))
            indices = rng.sample(range(listed_count), market_n) + rng.sample(
                range(listed_count, len(offers)), sample - market_n
            )
            considered = [offers[i] for i in indices]
        for p, c, quote, ask in considered:
            if c is b or (p.dropped == b.id and (s - 1) * 28 + day - 1 - p.dropped_at < 7):
                continue
            if c and b.pairs[c.id] >= 2:
                continue
            if p.announced:
                continue
            key = (b.tier, *position_band(p))
            scans[key]["viewed"] += 1
            wage = p.wage if c else ask
            bonus = scale(quote, v.buyer_pct if c else v.fee_pct)
            if not b.can_pay(bonus + (ask if c else 0), wage, day):
                continue
            scans[key]["affordable"] += 1
            # Behavioural sensitivity only. No additional contractual restriction.
            if (
                v.cautious
                and len(b.players) >= 15
                and b.cash < L[b.tier].budget
                and b.wage + wage > scale(b.soft, 90)
            ):
                scans[key]["saved"] += 1
                continue
            need = core[0].rating if p.pos == "GK" else line[0]
            if p.pos == "GK" and b.keepers >= 2 and p.rating < need:
                continue
            grade = p.rating - need + min(4, max(-4, (27 - p.age) * 0.47))
            if not v.pilot and c:
                grade += 1.75 if b.style == "trade" else 0.75
            if len(b.players) < 14:
                grade += 3
            if p.age <= 21 and b.style == "youth":
                grade += 1.8
            if c:
                grade += (100 - p.listed) * 0.13
                if b.style == "trade":
                    grade += 2
            grade += rng.uniform(-2, 2)
            if grade < -1:
                continue
            # Private wage and potential are excluded from the reference price.
            pressure = min(9, max(-5, (b.cash / L[b.tier].budget - 1) * 4))
            if c:
                pct = max(
                    80, min(120, round(95 + (grade * 1.45 + pressure) * v.bids / 100 + rng.gauss(0, 6)))
                )
                amount = scale(quote, pct)
                if amount < ask or not b.can_pay(amount + bonus, wage, day):
                    continue
            else:
                amount = scale(
                    wage, max(100, min(160, round(103 + grade * 1.7 + pressure + rng.gauss(0, 7))))
                )
                if not b.can_pay(bonus, amount, day):
                    continue
            shortlist.append((grade, rng.random(), p, amount, bonus))
        max_bids = {"auto": 1, "balanced": 2, "trade": 2, "keep": 1, "youth": 1}[b.style]
        for grade, ts, p, amount, bonus in sorted(shortlist, reverse=True)[:max_bids]:
            bids[p.id].append((amount, ts, b, bonus))
            scans[(b.tier, *position_band(p))]["bids"] += 1
    rng.shuffle(offers)
    for p, c, quote, ask in offers:
        key = listing_key(p, c)
        entry = stat[key]
        valid = bids[p.id]
        entry["valid"] += len(valid)
        entry["empty"] += int(not valid)
        if not valid:
            continue
        if c:
            p.listed = 0
            if not c.may_sell(p, day) or p not in c.players:
                entry["withdrawn"] += 1
                continue
        chosen = winner(valid, c, p, day)
        if chosen is None:
            entry["failed"] += 1
            continue
        amount, ts, b, bonus = chosen
        entry["fallback"] += int(chosen != min(valid, key=lambda x: (-x[0], x[1])))
        assert p.id not in sold
        sold.add(p.id)
        if c:
            assert scale(quote, 80) <= ask <= amount <= scale(quote, 120)
            tax = scale(amount, v.seller_pct)
            old_terms = p.end, p.wage
            c.remove(p)
            b.post("bought", -amount)
            c.post("sold", amount)
            c.post("tax", -tax)
            assert (p.end, p.wage) == old_terms
            entry["cross_tier"] += c.tier != b.tier
            entry["floor"] += amount == scale(quote, 80)
            entry["ceiling"] += amount == scale(quote, 120)
            entry["premium_bp"] += round(amount * 10000 / quote)
            entry["fee"] += amount
            b.info["bought_n"] += 1
            c.info["sold_n"] += 1
            b.pairs[c.id] += 1
            c.pairs[b.id] += 1
            trade_log.append((s, c.id, b.id, p.id, quote, amount, day))
        else:
            p.wage = amount
            p.end = s + (2 if p.entered else rng.randint(1, 4))
            entry["premium_bp"] += round(amount * 10000 / ask)
            entry["fee"] += bonus
            b.info["free_n"] += 1
        p.arrived = (s - 1) * 28 + day
        b.post("bonus", -bonus)
        b.add(p)
        assert 0 <= b.cash and b.wage <= b.limit
        entry["deals"] += 1
        scans[(b.tier, *position_band(p))]["won"] += 1
    free[:] = [p for p in free if p.id not in sold]
    assert sum(c.flow["bought"] + c.flow["sold"] for c in clubs) == 0
    return stat, scans


def renew(c, rng):
    # Decision after D21 settlement. Existing deals persist at the last agreed wage.
    ending = [p for p in c.players if p.end == c.s and not p.announced]
    preserved = [p for p in c.players if p.end > c.s and not p.announced]
    need_keeper = not any(p.pos == "GK" for p in preserved + c.academy)
    deficit = max(0, MIN_SQUAD - len(preserved) - len(c.academy))
    regular = set(starters(c.players))
    order = sorted(ending, key=lambda p: (need_keeper and p.pos == "GK", p in regular, p.ovr), reverse=True)
    for p in order:
        urgent = deficit > 0 or (need_keeper and p.pos == "GK")
        if urgent and p.pos != "GK" and need_keeper and not deficit:
            continue
        choose = (
            p in regular
            or p.age < 23
            or rng.random()
            < {
                "trade": 0.19,
                "keep": 0.96,
                "balanced": 0.51,
                "youth": 0.20,
                "auto": 0.60,
                "trust": 0,
            }[c.style]
        )
        if not urgent and (not choose or c.style == "trust"):
            continue
        wage = expected_wage(p.ovr, c.v.wage_pct)
        if not urgent and not c.can_pay(0, wage - p.wage, 22):
            continue
        term = 1 if urgent else 4 if c.style == "keep" else rng.randint(1, 3)
        c.wage += wage - p.wage
        p.wage = wage
        p.end = c.s + term
        c.info["renew_n"] += 1
        deficit = max(0, deficit - 1)
        if p.pos == "GK":
            need_keeper = False
