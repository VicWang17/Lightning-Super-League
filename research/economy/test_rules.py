"""Run from root: python -m unittest discover -s research/economy."""

import unittest
from random import Random

from analysis import flags
from competition import pairing
from market import winner
from rosters import Club, Player
from rules import (
    UNIT,
    L,
    Variant,
    academy_input,
    adjustment,
    box_office,
    buying_power,
    can_recover,
    cap,
    luxury,
    qualifier,
    reference,
    relief,
    salary_day,
    salary_span,
    scale,
    sell_seats,
    weak_win,
)

V = Variant("baseline", wage_pct=85)


class Money(unittest.TestCase):
    def test_salary_cent_conservation(self):
        for w in [1, 27, 28, 29, 100_000 * UNIT, 100_000 * UNIT + 1]:
            paid = [salary_day(w, d) for d in range(1, 29)]
            self.assertEqual(sum(paid), w)
            for d in range(29):
                self.assertEqual(sum(paid[:d]), salary_span(w, 1, d))
                self.assertEqual(sum(paid[d:]), salary_span(w, d + 1, 28))
        self.assertEqual(salary_span(280000, 1, 14) + salary_span(420000, 15, 28), 350000)

    def test_private_values_excluded(self):
        a = Player(0, "GK", 25, 66, 70, 1, 2)
        b = Player(1, "FW", 25, 66, 96, 1_000_000, 2)
        self.assertEqual(a.quote(1), b.quote(1))
        self.assertEqual(a.quote(1), 520_000 * UNIT)
        self.assertGreater(a.quote(1), a.quote(2))
        self.assertGreater(reference(90, 25, 2), max(x.cash for x in L.values()))
        self.assertEqual(scale(1_000_000 * UNIT, 5), 50_000 * UNIT)

    def test_rescue(self):
        def support(cash, confirmed, paid, authorized, eligible=True):
            return relief(
                eligible=eligible,
                necessary=7,
                balance=cash,
                confirmed=confirmed,
                approved=authorized,
                qualifying=7,
                already=paid,
            )

        self.assertEqual(support(2, 1, 0, 0), 4)
        self.assertEqual(support(2, 1, 0, 4), 0)
        self.assertEqual(support(-20, 0, 0, 0), 7)
        self.assertEqual(support(-20, 0, 7, 0), 0)
        self.assertEqual(support(-20, 0, 0, 0, False), 0)
        self.assertEqual(support(7, 0, 0, 0), 0)
        self.assertFalse(can_recover(0, 0))
        self.assertFalse(can_recover(8, 9))
        self.assertTrue(can_recover(9, 9))

    def test_market_control(self):
        self.assertTrue(qualifier(12, 0, "GK"))
        self.assertFalse(qualifier(12, 0, "FW"))
        self.assertFalse(qualifier(12, 1, "MF"))
        self.assertTrue(qualifier(11, 2, "DF"))
        for t, l in L.items():
            soft = cap(t, V)
            self.assertEqual(luxury(soft, t, V), 0)
            self.assertEqual(luxury(soft + 100, t, V), 60)
            self.assertEqual(luxury(soft + 100, t, V, True), 0)
            self.assertEqual(buying_power(t, V, l.cash, soft, 18), 0)
            self.assertEqual(buying_power(t, V, l.cash, 0, 15, 90), 0)
            self.assertIn(buying_power(t, V, l.cash, 0, 15), (1, 2))

    def test_cost_guard(self):
        a = Club(0, [], "auto", V)
        a.limit = a.soft = cap(a.tier, V)
        a.v = V
        a.wage = 0
        a.tv = a.guaranteed = 0
        a.exempt = False
        a.cash = 100
        self.assertFalse(a.can_pay(101))
        self.assertTrue(a.can_pay(99, 1))
        self.assertFalse(a.can_pay(99, 2))
        a.crisis = True
        self.assertFalse(a.can_pay(1))

    def test_impact_controls(self):
        for t, info in L.items():
            budget = info.budget
            self.assertEqual(adjustment("none", 4 * budget, t, 1), 0)
            self.assertEqual(adjustment("adaptive", 4 * budget, t, -100), 0)
            self.assertEqual(adjustment("adaptive", 2 * budget, t, 100), 0)
            self.assertEqual(adjustment("adaptive", 4 * budget, t, 100), 55)
            self.assertGreater(adjustment("annual", 4 * budget, t, -100), 0)

    def test_seats(self):
        for t, l in L.items():
            sold, amount = sell_seats(t)
            self.assertLess(amount, sold * 7 * l.price * UNIT)
            for band in range(3):
                for actual in (0, 100, 5000, 100000):
                    sold_day, gate = box_office(t, 5500, sold, band, actual)
                    self.assertLessEqual(sold + sold_day, 5500)
                    self.assertGreaterEqual(gate, 0)
                    self.assertEqual(gate // 2 + gate - gate // 2, gate)
            self.assertEqual(box_office(t, 5500, 5500, 1, 55000), (0, 0))

    def test_youth_leverage(self):
        self.assertGreater(academy_input(4, 4, V)[1], academy_input(1, 3, V)[1])
        p = Player(2, "DF", 18, 60, 85, 0, 0)
        for _ in range(5):
            p.next_year(1, Random(1))
            self.assertLessEqual(p.rating, 85)
        self.assertGreaterEqual(p.ovr, 79)
        self.assertEqual(p.age, 23)

    def test_review(self):
        row = {"seller": 1, "buyer": 2, "value": 1_000_000, "amount": 1_190_000}
        self.assertEqual(flags([row]), 0)
        self.assertEqual(flags([row] * 2), 1)
        self.assertEqual(flags([{**row, "buyer": i} for i in range(2, 5)]), 1)

    def test_schedule(self):
        for size in (4, 8):
            teams = list(range(size))
            pairs = [p for k in range(2 * (size - 1)) for p in pairing(teams, k)]
            self.assertEqual(len(pairs), size * (size - 1))
            self.assertEqual(len(set(pairs)), len(pairs))
        self.assertEqual([round(weak_win(i) * 100) for i in (0, 3, 5, 10, 15, 20)], [37, 30, 24, 13, 6, 2])

    def test_resale_and_drop_back(self):
        names = [
            Club(
                i,
                [Player(j, "DF" if j != 13 else "GK", 25, 66, 74, 5000000, 3) for j in range(14)],
                "balanced",
                V,
            )
            for i in range(4)
        ]
        for c in names:
            c.open(1, V, Random(c.id))
        seller, high, slow, fast = names
        high.cash = 0
        p = seller.players[0]
        p.arrived = 2
        self.assertFalse(seller.may_sell(p, 8))
        self.assertTrue(seller.may_sell(p, 9))
        offers = [(1000000, 0.9, slow, 100), (1200000, 0.3, high, 100), (1000000, 0.5, fast, 100)]
        self.assertIs(winner(offers, seller, p, 9)[2], fast)
        fast.pairs[seller.id] = 2
        self.assertIs(winner(offers, seller, p, 9)[2], slow)
        slow.crisis = True
        self.assertIsNone(winner(offers, seller, p, 9))

    def test_opening_candidates(self):
        from rosters import ROOT, opening

        if not (ROOT / ".cache/fin11/seed-1222.csv").exists():
            self.skipTest("Run baseline.py to create generator samples")
        clubs = opening(1222, 256, V)
        for c in clubs:
            c.open(1, V, Random(c.id))
            self.assertEqual(c.info["standard_power"], 1)
            self.assertEqual(c.info["star_power"], 0)
        self.assertEqual(sum(c.info["initial_stars"] for c in clubs), 24)
