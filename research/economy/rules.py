"""FIN-11 candidate parameters. Analysis only. All monetary state is integer cents."""

from dataclasses import dataclass
from functools import lru_cache

UNIT = 100  # cents per currency unit
SEEDS = (1222, 2026, 3903678, 869, 10007, 40567)
TIERS = (1, 2, 3, 3, 4, 4, 4, 4)
POSITIONS = ("GK", "DF", "MF", "FW")
ACADEMY = (5, 10, 15, 20, 25)
RETIRE = (8, 15, 25, 40, 60, 85)
PRIZE_RATE = (8, 6, 5, 4, 3, 2, 1, 0)
MAX_SQUAD = 18
MIN_SQUAD = 12
SEATS = 5500
GROUND_COST = 11 * UNIT
BUILD = 270 * UNIT
BUILD_COUNT = 1000
BUILD_DAYS = 14


@dataclass(frozen=True)
class League:
    # thousands, except for standard price and starter rating
    opening: int
    tv: int
    sponsor: int
    limit: int
    price: int
    core: int
    demand: int

    @property
    def base(self):
        return (self.tv + self.sponsor) * 1000 * UNIT

    @property
    def budget(self):
        return self.base + 7 * self.price * SEATS * UNIT * 80 // 100

    @property
    def cash(self):
        return self.opening * 1000 * UNIT


L = {
    1: League(1480, 735, 359, 1550, 14, 71, 6000),
    2: League(1300, 680, 325, 1430, 13, 69, 5780),
    3: League(1140, 615, 300, 1320, 12, 68, 5580),
    4: League(990, 545, 283, 1220, 11, 66, 5430),
}


@dataclass(frozen=True)
class Variant:
    name: str
    reserve: str = "none"
    cap_pct: int = 100
    cash_pct: int = 100
    wage_pct: int = 100
    fee_pct: int = 1
    ticket_pct: int = 100
    availability: int = 100
    youth_share: int = 85
    shock: bool = False
    tax_pct: int = 60
    hard_pct: int = 112
    turnover: bool = False
    pilot: bool = False
    bids: int = 100
    intake: bool = False
    windows: tuple = (2,)
    protect: bool = False
    cautious: bool = False
    # Sensitivity controls for paid trades only. Leave free signings unchanged.
    buyer_pct: int = 2
    seller_pct: int = 5


def nearest(n, d):
    return (2 * n + d) // (2 * d)


def scale(cents, pct):
    return nearest(cents * pct, 100)


def salary_day(wage, day):
    # Global day index, so a contract transferred intact never gains a cent.
    return nearest(wage * day, 28) - nearest(wage * (day - 1), 28)


def salary_span(wage, start, end):
    return nearest(wage * end, 28) - nearest(wage * (start - 1), 28)


@lru_cache(None)
def reference(ovr, age, years):
    # No private attributes, contract salary, owner, region or tier in the argument list.
    age_factor = (
        1.13 if age <= 21 else 1.06 if age <= 24 else 1 if age <= 28 else max(0.38, 1 - 0.075 * (age - 28))
    )
    term_factor = (1, 0.87, 1, 1.05, 1.08)[max(0, min(4, years))]
    return (
        max(
            25_000,
            round(520_000 * 1.085 ** (ovr - 66) * 1.043 ** max(0, ovr - 79) * age_factor * term_factor / 1000)
            * 1000,
        )
        * UNIT
    )


@lru_cache(None)
def expected_wage(ovr, pct=100):
    return round(67_000 * 1.052 ** (ovr - 66) * 1.035 ** max(0, ovr - 77) * pct / 100 / 100) * 100 * UNIT


def relief(*, eligible, necessary, balance, confirmed, approved, qualifying, already):
    if not eligible:
        return 0
    gap = max(0, necessary - balance - confirmed - approved)
    return min(gap, max(0, qualifying - already - approved))


def can_recover(cash, peak_deficit):
    return cash > 0 and cash >= peak_deficit


def cap(tier, v):
    return scale(L[tier].limit * 1000 * UNIT, v.cap_pct)


def luxury(payroll, tier, v, exempt=False):
    return 0 if exempt else scale(max(0, payroll - cap(tier, v)), v.tax_pct)


def qualifier(count, keepers, position):
    return count < MIN_SQUAD or (not keepers and position == "GK")


def academy_input(tier, grade, v):
    amount = scale(L[tier].budget, ACADEMY[grade])
    absolute = min(1, max(0, (amount / UNIT - 58_000) / 330_000))
    return amount, (v.youth_share * grade / 4 + (100 - v.youth_share) * absolute) / 100


def sell_seats(tier):
    demand = L[tier].demand
    count = min(SEATS, round(demand * 0.375))
    return count, scale(count * 7 * L[tier].price * UNIT, 82)


def box_office(tier, seats, sold, band, draw):
    # draw = number of potential admissions including season holders.
    assert 0 <= sold <= seats
    price = scale(L[tier].price * UNIT, (82, 100, 122)[band])
    seats_sold = min(seats - sold, max(0, round(draw * (1.16, 1, 0.84)[band]) - sold))
    assert seats_sold + sold <= seats
    return seats_sold, seats_sold * price


def spare_cash(cash, remaining_wage, remaining_fixed=0):
    return max(0, min(cash, cash + remaining_fixed - remaining_wage))


def buying_power(tier, v, cash, payroll, count, ovr=None):
    grade = ovr or L[tier].core
    wage = expected_wage(grade, v.wage_pct)
    price = reference(grade, 25, 2)
    # Benchmarks include the full first season of pay even if the deal is late.
    return max(
        0,
        min(
            MAX_SQUAD - count,
            cash // (price + scale(price, v.buyer_pct) + wage),
            (scale(cap(tier, v), v.hard_pct) - payroll) // wage,
        ),
    )


def adjustment(kind, end, tier, earned):
    # Candidate only. These policies never reach an existing database.
    if kind == "none":
        return 0
    base = L[tier].budget
    if kind == "adaptive":
        return min(scale(max(0, end - 2 * base), 22), scale(max(0, earned), 55))
    if kind == "annual":
        return scale(max(0, end - 2 * base), 15)
    if kind == "windfall":
        return min(scale(max(0, end - 2 * base), 25), scale(max(0, earned), 60))
    if kind == "buffer":
        return min(scale(max(0, end - base * 3 // 2), 35), scale(max(0, earned), 80))
    raise ValueError(kind)


def weak_win(delta):
    last, previous = 0, 0.37
    for gap, rate in ((3, 0.30), (5, 0.24), (10, 0.13), (15, 0.06), (20, 0.02), (40, 0.003)):
        if delta <= gap:
            return previous + (rate - previous) * (delta - last) / (gap - last)
        last, previous = gap, rate
    return previous
