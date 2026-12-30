"""Offline design benchmark, 15 players/team, no writes, no season simulation."""
from release_balance import ECON, SEEDS, D, PlayerGenerator, NS, calculate_initial_team_overall
from app.services.finance_service import SEASON_BUDGET_CASH_RESERVE_ACCESS_RATE as access
from app.services.finance_service import (
    PERFORMANCE_SPONSOR_BASE_RATE as base, PERFORMANCE_SPONSOR_WIN_RATE as win,
    PERFORMANCE_SPONSOR_DRAW_RATE as draw, PERFORMANCE_SPONSOR_MAX_BONUS_RATE as limit)
from statistics import median
import random

def main():
    wages={i:[] for i in range(1,5)}
    for seed in SEEDS:
        random.seed(seed)
        gen=PlayerGenerator()
        for level, clubs in enumerate((32,32,64,128),1):
            for i in range(clubs):
                team=NS(id=f"{level}-{i}",overall_rating=calculate_initial_team_overall(level, i%8+1))
                players=gen.generate_squad(team,size=15,league_level=level)
                assert len(players)==15
                wages[level].append(sum(p.wage for p in players))
    print("seeds",SEEDS)
    print("cash figures in 10k. tier teams opening base_income youth_10% median_wages median_left_10% median_left_25% base_cap over_cap deficit_10% deficit_25%")
    for level,bills in wages.items():
        cash=D(10000000+(4-level)*5000000)
        income=sum(item.base_by_level[level] for item in (ECON.broadcast,ECON.sponsor,ECON.season_ticket))
        budget=income+access*cash
        youth=budget*D('0.10')
        cap=ECON.wage_cap.base_by_level[level]
        values=(cash,income,youth,median(bills),income-youth-median(bills),income-budget/4-median(bills),cap)
        print(level,len(bills),*(round(x/10000,2) for x in values),
              sum(w>cap for w in bills),sum(w>income-youth for w in bills),sum(w>income-budget/4 for w in bills))
    for wins,draws in [(4,1),(4,2),(7,5),(10,4),(14,0)]:
        print("performance vs stable",wins,draws,base+min(limit,wins*win+draws*draw))
    print("max",base+limit)
if __name__=="__main__":
    main()
