"""Read-only design study. Run this script with the backend Python 3.12 environment.
No real database or network calls. Outputs aggregate results on stdout.
"""
import asyncio
import csv
import random
import sys
from decimal import Decimal as D
from pathlib import Path
from statistics import median
from types import SimpleNamespace as NS

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "backend"))
from app.core.economy_config import EconomyConfig
from app.services.player_generator import PlayerGenerator, calculate_initial_team_overall
from app.services.transfer_service import TransferService, _quantize

SEEDS = (1222, 2026, 3903678)
ECON = EconomyConfig()


class MemoryMarket(TransferService):
    """Use production calculations, supply reads from the generated squad."""
    def __init__(self):
        self.db = self
        self.season = NS(season_number=1, total_days=28, current_day=14)

    async def _get_current_season(self):
        return self.season

    async def _get_team_league_level(self, team_id):
        return self.level

    async def _get_team_roster_count(self, team_id):
        return 15

    async def _get_player(self, player_id):
        return self.player

    async def _get_active_contract(self, player_id):
        return self.contract

    async def execute(self, query):
        return NS(scalar_one_or_none=lambda: NS(balance=self.cash))


def pct(rows, test):
    return round(100 * sum(test(r) for r in rows) / len(rows), 2)


def mid(rows, f):
    return round(float(median(f(r) for r in rows)), 3)


async def sample(seed):
    random.seed(seed)
    gen = PlayerGenerator()
    svc = MemoryMarket()
    rows = []
    for level, clubs in enumerate((32, 32, 64, 128), 1):
        income = sum(x.base_by_level[level] for x in (ECON.broadcast, ECON.sponsor, ECON.season_ticket))
        svc.level = level
        svc.cash = D(10000000 + (4 - level) * 5000000)
        for i in range(clubs):
            team = NS(id=f"{level}-{i}", overall_rating=calculate_initial_team_overall(level, i % 8 + 1))
            squad = gen.generate_squad(team, size=15, league_level=level)
            squad.sort(key=lambda p: p.ovr)
            for rank, p in enumerate(squad):
                svc.player = p
                value = await svc.calculate_market_value(p.id, team.id)
                svc.contract = NS(contract_type=p.contract_type, end_season_number=p.contract_end_season)
                old = await svc.preview_release_penalty(p.id, team.id)
                svc.contract = None
                missing = await svc.preview_release_penalty(p.id, team.id)
                days = 14 + 28 * (p.contract_end_season - 1)
                unpaid = p.wage * days / 28
                assert _quantize(unpaid) == _quantize(old["unpaid_wages"])
                rows.append(NS(level=level, rank=rank, cash=svc.cash, income=income, w=p.wage,
                               value=value, profile_value=p.market_value, left=unpaid, days=days, old=D(str(old["final_penalty"])),
                               floor=D(str(old["min_penalty"])), missing=D(str(missing["final_penalty"]))))
    assert len(rows) == 3840
    return rows


def describe(label, rows):
    print(label, len(rows), "median: wage, value, value/wage, unpaid, old, half, old%income, half%income, half%cash",
          *(mid(rows, f) for f in (lambda r: r.w, lambda r: r.value, lambda r: r.value / r.w,
                                   lambda r: r.left, lambda r: r.old, lambda r: r.left / 2,
                                   lambda r: 100*r.old/r.income, lambda r: 50*r.left/r.income,
                                   lambda r: 50*r.left/r.cash)))
    print("  pct floor binds, old>unpaid, fallback differs, old>income, old>cash, half>income",
          pct(rows, lambda r: r.floor > _quantize(r.left * D("0.75"))),
          pct(rows, lambda r: r.old > r.left), pct(rows, lambda r: r.missing != r.old),
          pct(rows, lambda r: r.old > r.income), pct(rows, lambda r: r.old > r.cash),
          pct(rows, lambda r: r.left/2 > r.income))


async def main():
    all_rows = []
    for seed in SEEDS:
        rows = await sample(seed)
        describe(seed, rows)
        all_rows.extend(rows)
    describe("all", all_rows)
    for level in range(1, 5):
        describe(f"L{level}", [r for r in all_rows if r.level == level])
    describe("lowest 3 OVR per team", [r for r in all_rows if r.rank < 3])
    describe("highest OVR per team", [r for r in all_rows if r.rank == 14])
    print("counts: floor binding, old>unpaid, bottom three old>unpaid",
          sum(r.floor > _quantize(r.left * D(".75")) for r in all_rows),
          sum(r.old > r.left for r in all_rows), sum(r.old > r.left and r.rank < 3 for r in all_rows))
    print("median trade/profile ratio", mid(all_rows, lambda r: r.value / r.profile_value))
    for level in range(1, 5):
        sub = [r for r in all_rows if r.level == level]
        print("level", level, "1% of value / salary, 1% of value / income (%)",
              mid(sub, lambda r: r.value/100/r.w), mid(sub, lambda r: r.value/r.income))
    teams=[all_rows[i:i+15] for i in range(0, len(all_rows),15)]
    for n in (1, 3):
        print("release lowest OVR",n,"median % of income, old vs half",
              mid(teams, lambda squad: sum(r.old for r in squad[:n])*100/squad[0].income),
              mid(teams, lambda squad: sum(r.left for r in squad[:n])*50/squad[0].income))
    for scale in ("0.25", "0.5", "1", "2"):
        print("market value scaled",scale,"pct floor>unpaid",
              pct(all_rows, lambda r: _quantize(r.value * D(scale)/10) > r.left))
    for days in (1, 7, 14, 28, 56, 112):
        print("fixed remaining days", days, "pct floor>unpaid",
              pct(all_rows, lambda r: r.floor > r.w * days / 28))
    for rate in (30, 50, 75, 100):
        print("flat %", rate, "median fee", mid(all_rows, lambda r: r.left * rate / 100),
              "p95 fee/income %", float(sorted(r.left * rate / r.income for r in all_rows)[int(len(all_rows)*.95)]))
    for rate in (D("0.5"), 1, 2, 3, 5, 8, 55):
        print("signing fee %", rate, "median salary multiples", mid(all_rows, lambda r:r.value*rate/100/r.w))
    for wage in (D("100000"), D("21234.45"), D("0"), D("1000000")):
        for days in range(0, 141):
            unpaid = _quantize(wage * days / 28)
            half = _quantize(unpaid / 2)
            assert 0 <= half <= unpaid
            if days:
                previous = _quantize(_quantize(wage * (days-1) / 28)/2)
                assert previous <= half
    print("candidate bounds and monotonicity checked: 564 cases")
    history = ROOT / 'backend/reports/closed_loop_fresh_3s'
    for fname, field in [('transfer_metrics','players_released'),('team_season_metrics','wage_pressure_pct')]:
        with (history / (fname+'.csv')).open() as f:
            data = [float(r[field]) for r in csv.DictReader(f)]
        print('historical', field, len(data), sum(data), median(data), max(data))


if __name__ == "__main__":
    asyncio.run(main())
