"""Roster and career assumptions used only by the FIN-11 study."""

import csv
from collections import Counter
from dataclasses import dataclass
from pathlib import Path
from random import Random

from rules import (
    GROUND_COST,
    MAX_SQUAD,
    MIN_SQUAD,
    POSITIONS,
    RETIRE,
    SEATS,
    TIERS,
    UNIT,
    L,
    academy_input,
    buying_power,
    cap,
    expected_wage,
    luxury,
    qualifier,
    reference,
    salary_span,
    scale,
    sell_seats,
)

ROOT = Path(__file__).resolve().parents[2]
INJECT = ("tv", "sponsor", "performance", "subscriptions", "gate", "split", "rank", "cup", "aid")
SINK = ("wages", "academy", "upkeep", "build", "tax", "bonus", "dismissal", "medical", "excess", "levy")
TRANSFER = ("bought", "sold")
STYLES = ("balanced", "youth", "trade", "keep")
NAMES = ("auto", *STYLES, "trust")


@dataclass(slots=True, eq=False)
class Player:
    id: int
    pos: str
    age: int
    rating: float
    peak: int
    wage: int
    end: int
    announced: bool = False
    promoted: int = 0
    arrived: int = 0
    dropped: int = -1
    dropped_at: int = -1
    youth: int = 0
    listed: int = 0
    origin: int = -1
    entered: int = 0

    @property
    def ovr(self):
        return round(self.rating)

    def quote(self, s):
        return reference(self.ovr, self.age, max(0, self.end - s + 1))

    def next_year(self, minutes, rng, level=0):
        # A potential ceiling limits realised change. Scouts only see bands.
        curve = (0.86, 0.95, 1, 1.06, 1.13)[self.id % 5]
        if self.age <= 29:
            rate = 4.6 if self.age <= 21 else 3.2 if self.age <= 24 else 1.6 if self.age <= 27 else 0.55
            ceiling = max(0, self.peak - self.rating)
            gain = min(rate, ceiling * 0.54) * minutes * curve * rng.uniform(0.85, 1.15)
            self.rating = min(self.peak, self.rating + gain * (1 + 0.12 * level))
        elif self.age >= 31:
            self.rating = max(30, self.rating - min(4, (self.age - 30) * 0.53) * rng.uniform(0.8, 1.2))
        self.age += 1
        self.announced = False
        assert self.rating <= self.peak


def best(players):
    return max((p for p in players if p.pos == "GK"), key=lambda p: p.rating)


def starters(players):
    return [best(players)] + sorted((p for p in players if p.pos != "GK"), key=lambda p: -p.rating)[:7]


def strength(players):
    return sum(p.rating for p in starters(players)) / 8


class Club:
    def __init__(self, i, squad, style, v):
        self.id = i
        self.group = i // 8
        self.tier = self.original = TIERS[self.group % 8]
        self.cash = scale(L[self.tier].cash, v.cash_pct)
        self.players = squad
        self.academy = []
        self.style = self.owner = style
        self.last_rank = 4
        self.crisis = False
        self.seats = SEATS
        self.down = self.up = False
        self.reliefs = 0
        self.worst = self.cash
        self.first_rise = 0
        self.reached_top = 0
        self.regain = 0
        self.price = 1

    def post(self, key, amount):
        assert type(amount) is int
        self.flow[key] += amount
        self.cash += amount
        self.worst = min(self.cash, self.worst)

    def open(self, s, v, rng):
        self.s = s
        self.v = v
        self.opening = self.cash
        self.worst = self.cash
        self.flow = Counter()
        self.info = Counter()
        self.pairs = Counter()
        self.reduction = 0
        self.played = set()
        self.building = False
        self.wage = sum(p.wage for p in self.players)
        self.keepers = sum(p.pos == "GK" for p in self.players)
        self.soft = cap(self.tier, v)
        self.hard = scale(self.soft, v.hard_pct)
        self.exempt = self.down and self.wage > self.soft
        self.locked = self.exempt
        self.limit = min(self.hard, self.soft) if self.locked else self.hard
        self.performance = self.style == "trade" or (
            self.last_rank <= 3 and self.style in ("keep", "balanced")
        )
        self.grade = (
            1
            if s == 1 or self.crisis or self.style == "trust"
            else {
                "youth": 4,
                "auto": 1,
                "keep": 1,
                "trade": 0,
                "balanced": 2,
            }[self.style]
        )
        self.price = 1 if self.style != "trade" else (2 if self.last_rank <= 3 else 0)
        self.sold, subs = sell_seats(self.tier)
        self.post("subscriptions", subs)
        self.sponsorship = L[self.tier].sponsor * 1000 * UNIT
        self.guaranteed = scale(self.sponsorship, 65) if self.performance else self.sponsorship
        self.post("sponsor", self.guaranteed // 2)
        self.tv = L[self.tier].tv * 1000 * UNIT // 4
        self.fixed = self.tv * 4 + self.guaranteed - self.guaranteed // 2
        fee, self.input = academy_input(self.tier, self.grade, v)
        self.post("academy", -fee)
        self.post("upkeep", -self.seats * GROUND_COST)
        self.academy_selection(s, rng)
        for p in self.players:
            p.announced = p.age >= 34 and rng.randrange(100) < RETIRE[min(p.age - 34, 5)]
            if p.announced:
                p.listed = 0
        self.info["opening_rating"] = round(strength(self.players), 3)
        self.info["opening_pay"] = self.wage
        self.info["opening_cash"] = self.cash
        self.info["standard_power"] = buying_power(self.tier, v, self.cash, self.wage, len(self.players))
        self.info["star_power"] = buying_power(self.tier, v, self.cash, self.wage, len(self.players), 90)
        self.info["initial_stars"] = sum(p.ovr >= 90 for p in self.players)
        self.info["initial_size"] = len(self.players)
        self.info["initial_age"] = sum(p.age for p in self.players)
        self.info["prior_crisis"] = int(self.crisis)
        self.info["rookie_quality"] = sum(p.peak for p in self.academy if p.entered == s)
        self.power = strength(self.players)

    def can_pay(self, fee, delta=0, day=1):
        if (
            self.crisis
            or self.style == "trust"
            or self.cash < fee
            or (delta > 0 and self.wage + delta > self.limit)
        ):
            return False
        # Stress test the remaining guaranteed instalments at every due date.
        bill = self.wage + delta + luxury(self.wage + delta, self.tier, self.v, self.exempt)
        reserve = remaining = 0
        for due in (4, 11, 15, 18, 25, 29):
            if due < day:
                continue
            reserve = max(reserve, salary_span(bill, day, due - 1) - remaining)
            if due == 15:
                remaining += self.guaranteed - self.guaranteed // 2
            elif due != 29:
                remaining += self.tv
        return self.cash - fee >= reserve

    def academy_selection(self, s, rng):
        assert len(self.academy) <= 4
        candidates = []
        for i in range(8):
            pos = "GK" if i == 0 else rng.choice(("DF", "MF", "FW", "MF", "DF", "GK", "FW"))
            age = rng.choice((17, 18))
            ovr = round(min(66, max(40, rng.gauss(48 + 5 * self.input, 4))))
            ceiling = round(min(96, max(ovr, rng.gauss(65 + 9 * self.input, 6))))
            if not self.v.pilot and rng.random() < (0.001 + 0.007 * self.input):
                ceiling = rng.randint(91, 96)
                ovr = max(ovr, rng.randint(57, 64))
            p = Player(s * 100000 + self.id * 10 + i, pos, age, ovr, ceiling, 0, 0, origin=self.id, entered=s)
            # Public band, not the private ceiling.
            priority = ovr * 0.53 + 5 * (ceiling // 5) * 0.47 + rng.uniform(-2, 2)
            if pos == "GK" and self.keepers < 2:
                priority += 5
            candidates.append((priority, p))
        self.academy.extend(p for _, p in sorted(candidates, key=lambda x: -x[0])[:4])
        assert len(self.academy) <= 8

    def promote(self, p, emergency=False):
        assert p in self.academy
        if len(self.players) >= MAX_SQUAD:
            return False
        wage = expected_wage(p.ovr, self.v.wage_pct)
        if emergency:
            assert qualifier(len(self.players), self.keepers, p.pos)
        elif not self.can_pay(0, wage, 28):
            return False
        self.academy.remove(p)
        p.promoted = self.s
        p.wage = wage
        p.end = self.s + 2
        self.add(p)
        self.info["emergency" if emergency else "promotions"] += 1
        return True

    def add(self, p):
        assert len(self.players) < MAX_SQUAD and p not in self.players
        self.players.append(p)
        self.wage += p.wage
        self.keepers += p.pos == "GK"

    def remove(self, p):
        self.players.remove(p)
        self.wage -= p.wage
        self.keepers -= p.pos == "GK"

    def may_sell(self, p, day=2):
        return (
            len(self.players) > MIN_SQUAD
            and (p.pos != "GK" or self.keepers > 1)
            and p.promoted != self.s
            and not p.announced
            and (not p.arrived or (self.s - 1) * 28 + day - p.arrived >= 7)
        )

    def close_careers(self, rng, free, preexisting):
        s = self.s
        active = set(starters(self.players))
        for p in self.players[:]:
            if p.announced:
                self.remove(p)
                self.info["retired"] += 1
                continue
            p.next_year(1 if p in active else 0.48, rng)
            if p.end <= s:
                self.remove(p)
                self.info["expired"] += 1
                p.end = p.wage = p.listed = 0
                free.append(p)
        for p in self.academy:
            p.next_year(0.75, rng, self.input)
            p.youth += 1
        self.cover(rng)
        if self.style != "trust" and not self.crisis:
            target = 16 if self.style == "youth" else (14 if self.style == "trade" else 15)
            for p in sorted(
                self.academy, key=lambda x: x.rating + (x.pos == "GK" and self.keepers <= 1) * 3, reverse=True
            ):
                if len(self.players) >= target:
                    break
                if p.youth >= 2 or self.style == "youth":
                    self.promote(p)
        for p in self.academy[:]:
            if p.youth >= 2:
                self.academy.remove(p)
                self.info["exited_school"] += 1
                # Supply pressure adjusts the admission threshold, never deletes active listings.
                congested = min(5, (preexisting.total() if self.v.intake else preexisting) // 600)
                eligible = (
                    (p.ovr >= 56 and p.peak >= 71)
                    if self.v.pilot
                    else (p.ovr >= 57 + congested and p.peak >= 74 + congested or p.peak >= 87)
                )
                if self.v.intake:
                    # Position-specific 28-day supply, applied only to unsigned graduates.
                    congested = min(8, preexisting[p.pos] // (40 if p.pos == "GK" else 85))
                    eligible = p.ovr >= 58 + congested and p.peak >= 77 + congested or p.peak >= 89
                if eligible:
                    free.append(p)
                    self.info["released_youth"] += 1
                else:
                    self.info["left_world"] += 1
        assert len(self.academy) <= 4 and all(p.youth == 1 for p in self.academy)
        assert MIN_SQUAD <= len(self.players) <= MAX_SQUAD and self.keepers >= 1

    def cover(self, rng):
        while len(self.players) < MIN_SQUAD or not self.keepers:
            eligible = [p for p in self.academy if self.keepers or p.pos == "GK"]
            if eligible:
                assert self.promote(max(eligible, key=lambda p: p.rating), True)
            else:
                # Explicit emergency contract only when no academy player can meet the minimum.
                pos = "GK" if not self.keepers else rng.choice(POSITIONS[1:])
                wage = expected_wage(48, self.v.wage_pct)
                self.add(
                    Player(
                        10_000_000 + self.s * 100000 + self.id * 20 + len(self.players),
                        pos,
                        20,
                        48,
                        56,
                        wage,
                        self.s + 1,
                        promoted=self.s,
                    )
                )
                self.info["emergency_free"] += 1


def opening(seed, managers, v, cache=ROOT / ".cache/fin11", guard_initial_wage=False):
    rng = Random(seed)
    squads = [[] for _ in range(256)]
    with (cache / f"seed-{seed}.csv").open() as f:
        for r in csv.DictReader(f):
            i, tier, age = int(r["club"]), int(r["tier"]), int(r["age"])
            raw = int(r["ovr"])
            centre = (69.25, 66.25, 60.56, 53.63)[tier - 1]
            rating = round(max(43, min(87, L[tier].core + (raw - centre) * 0.55)))
            peak = min(95, rating + max(0, min(18, int(r["potential"]) - raw)))
            p = Player(
                int(r["id"]),
                r["position"],
                age,
                rating,
                peak,
                expected_wage(rating, v.wage_pct),
                int(r["end"]),
            )
            squads[i].append(p)
    # Redistribute 24 elite places across four systems, without fixing one per club.
    pool = [p for squad in squads for p in squad if 22 <= p.age <= 30]
    ranked = sorted(pool, key=lambda p: p.rating + rng.uniform(-4, 4), reverse=True)
    top = []
    for p in ranked:
        if len(top) == 24:
            break
        if not v.pilot:
            c = squads[p.id // 15]
            projected = sum(a.wage for a in c) - p.wage + expected_wage(93, v.wage_pct)
            base = TIERS[(p.id // 15) % 64 // 8]
            if guard_initial_wage and projected > cap(base, v):
                continue
            if projected + expected_wage(L[base].core, v.wage_pct) > scale(cap(base, v), v.hard_pct):
                continue
        top.append(p)
        if not v.pilot:
            p.wage = expected_wage(93, v.wage_pct)
    assert len(top) == 24
    for p in top:
        p.rating = rng.randint(90, 93)
        p.peak = max(p.peak, p.rating)
        p.wage = expected_wage(p.ovr, v.wage_pct)
    assignment = list(range(256))
    rng.shuffle(assignment)
    styles = {id_: STYLES[j % 4] for j, id_ in enumerate(assignment[:managers])}
    return [Club(i, squad, styles.get(i, "auto"), v) for i, squad in enumerate(squads)]
