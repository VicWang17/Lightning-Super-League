"""Result sampling for pricing experiments only. No production match requests."""

import functools
import operator
from collections import Counter, defaultdict
from random import Random

from rules import PRIZE_RATE, TIERS, UNIT, L, box_office, scale, weak_win

LEAGUE_DAYS = (1, 2, 3, 5, 7, 9, 11, 13, 15, 16, 17, 18, 19, 20)
LIGHTNING = (4, 6, 8, 10, 12, 14, 21)
JENNY = (4, 6, 8, 10, 12, 14)


def pairing(group, k):
    arr = list(group)
    for _ in range(k % (len(arr) - 1)):
        arr.insert(1, arr.pop())
    for i in range(len(arr) // 2):
        a, b = arr[i], arr[-1 - i]
        yield (b, a) if (k >= len(arr) - 1) ^ bool(i % 2) else (a, b)


class Competition:
    def __init__(self, clubs, seed, v):
        self.pool = clubs
        self.v = v
        self.rng = Random(seed)
        self.groups = [[] for _ in range(32)]
        for c in clubs:
            self.groups[c.group].append(c)
            c.next_group = c.group
            c.wins = c.draws = c.cup = c.home_count = 0
            c.gates = c.occupied = c.inventory = 0
        self.points = defaultdict(Counter)
        self.results = {}
        self.games = Counter()
        self.seen = set()
        self.finals = []
        self.light = []
        self.jenny = []
        self.champions = []
        assert all(len(g) == 8 for g in self.groups)
        top = []
        for i in (0, 8, 16, 24):
            top.extend(self.groups[i])
            self.jenny.append(functools.reduce(operator.iadd, self.groups[i + 2 : i + 8], []))
        self.rng.shuffle(top)
        self.stages = [top[i : i + 4] for i in range(0, 32, 4)]

    def game(self, a, b, cup):
        for c in (a, b):
            assert c.id not in self.seen
            self.seen.add(c.id)
        self.games[cup] += 1
        league = cup == "league"
        scale_draw = (1.08 if not league else 1.0) * (1 + (4.5 - a.last_rank) * 0.042)
        tier = L[a.tier]
        demand = tier.demand * scale_draw * self.rng.uniform(0.87, 1.13) * self.v.ticket_pct / 100
        sales, gate = box_office(a.tier, a.seats, a.sold if league else 0, a.price, demand)
        if league:
            a.post("gate", gate)
            a.home_count += 1
            a.occupied += sales + a.sold
            a.inventory += a.seats
        else:
            a.post("split", gate // 2)
            b.post("split", gate - gate // 2)
        a.gates += gate
        diff = a.power - b.power
        p = weak_win(abs(diff))
        draw = max(0.06, 0.26 - 0.009 * abs(diff))
        roll = self.rng.random()
        weaker, stronger = (b, a) if diff >= 0 else (a, b)
        if roll < p:
            winner = weaker
        elif roll < p + draw:
            winner = None
        else:
            winner = stronger
        gap = 0 if winner is None else 1 + int(self.rng.random() < 0.32) + int(self.rng.random() < 0.16)
        level = self.rng.choice((0, 0, 1, 1, 1, 2, 2, 3))
        if cup in ("league", "group"):
            for c, d in [(a, b), (b, a)]:
                s = self.points[(c.id, cup)]
                score = 1 if not winner else 3 if winner is c else 0
                delta = gap if winner is c else -gap
                s["points"] += score
                s["gd"] += delta
                s["gf"] += level + max(0, delta)
                s["fair"] -= int(self.rng.random() < 0.65) + 3 * int(self.rng.random() < 0.025)
                self.results.setdefault((cup, c.id, d.id), []).append((score, delta))
                if league:
                    c.wins += score == 3
                    c.draws += score == 1
        return winner or self.rng.choice([a, b])

    def order(self, group, cup):
        def base(c):
            t = self.points[(c.id, cup)]
            return t["points"], t["gd"], t["gf"]

        tied = defaultdict(list)
        for c in group:
            tied[base(c)].append(c)

        def ranking(c):
            k = base(c)
            direct = [r for b in tied[k] if b != c for r in self.results[cup, c.id, b.id]]
            return (
                *k,
                sum(r[0] for r in direct),
                sum(r[1] for r in direct),
                self.points[(c.id, cup)]["fair"],
                self.rng.random(),
            )

        return sorted(group, key=ranking, reverse=True)

    def knock(self, group, cup, prize, bonus):
        self.rng.shuffle(group)
        winners = []
        for a, b in zip(group[::2], group[1::2]):
            w = self.game(a, b, cup)
            w.cup += prize * UNIT
            winners.append(w)
        if len(winners) == 1:
            winners[0].cup += bonus * UNIT
            self.champions.append(winners[0].id)
        return winners

    def run(self, day):
        self.seen.clear()
        if day in LEAGUE_DAYS:
            for group in self.groups:
                for a, b in pairing(group, LEAGUE_DAYS.index(day)):
                    self.game(a, b, "league")
            if day == LEAGUE_DAYS[-1]:
                for j, group in enumerate(self.groups):
                    ordered = self.order(group, "league")
                    self.groups[j] = ordered
                    for pos, c in enumerate(ordered):
                        c.rank = pos + 1
                        c.reward = scale(L[c.tier].base, PRIZE_RATE[pos])
        if day in LIGHTNING:
            i = LIGHTNING.index(day)
            if i < 3:
                for group in self.stages:
                    for a, b in pairing(group, i):
                        self.game(a, b, "group")
                    if i == 2:
                        for team in self.order(group, "group")[:2]:
                            team.cup += 12_000 * UNIT
                            self.light.append(team)
            else:
                self.light = self.knock(self.light, "lightning", 12_000, 28_000)
        if day in JENNY:
            for j, group in enumerate(self.jenny):
                self.jenny[j] = self.knock(group, "jenny", 6_000, 20_000)
                if day == 4:
                    self.jenny[j].extend(self.groups[j * 8 + 1])
        if day == 23:
            for idx in (0, 8, 16, 24):
                g = self.groups[idx : idx + 8]
                self.promote([g[0][7]], [g[1][0]])
                self.finals.append((g[0][6], g[1][1]))
                for parent, lo, hi in [(1, 2, 3), (2, 4, 5), (3, 6, 7)]:
                    self.promote(g[parent][-2:], [g[lo][0], g[hi][0]])
                    challenger = self.game(g[lo][1], g[hi][1], "playoff")
                    self.finals.append((g[parent][5], challenger))
        if day == 25:
            for defender, challenger in self.finals:
                if self.game(defender, challenger, "playoff") is challenger:
                    self.promote([defender], [challenger])
            assert self.games == {"league": 1792, "group": 48, "lightning": 15, "jenny": 220, "playoff": 28}
            assert len(self.champions) == 5 and all(c.home_count == 7 for c in self.pool)
            assert sum(c.flow["gate"] + c.flow["split"] for c in self.pool) == sum(c.gates for c in self.pool)
            assert Counter(c.next_group for c in self.pool) == Counter(c.group for c in self.pool)

    def promote(self, drop, rise):
        self.rng.shuffle(rise)
        for a, b in zip(drop, rise):
            assert TIERS[a.group % 8] + 1 == TIERS[b.group % 8]
            assert a.group == a.next_group and b.group == b.next_group
            a.next_group, b.next_group = b.group, a.group
