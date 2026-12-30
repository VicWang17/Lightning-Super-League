"""Offline scope study, reference wages and hypothetical aid only. No database."""
import random
from statistics import median
from release_balance import SEEDS, D, PlayerGenerator, NS, calculate_initial_team_overall
from app.services.player_generator import PlayerPosition

def minimum(squad):
    keeper = min((p for p in squad if p.position == PlayerPosition.GK), key=lambda p:p.wage)
    return keeper.wage + sum(sorted(p.wage for p in squad if p is not keeper)[:11])

def support(triggered, cash, receipts, mandatory, eligible, settled=0, pending=0):
    # One settlement window. Cash and outstanding items exclude pending aid.
    # Previously settled aid is in cash. pending aid is not yet reflected in cash.
    if not triggered:
        return 0
    shortfall = max(0, mandatory - cash - receipts - pending)
    return max(0, min(shortfall, eligible - settled - pending))

def check():
    # Synthetic amounts in 10k. Exclude paid bills from mandatory, keep the
    # documented eligible costs of the whole window for the reimbursement limit.
    cases = [
        ('no_trigger', (False, -10, 0, 0, 10), 0),
        ('income_covers', (True, -10, 15, 0, 10), 0),
        ('late_income', (True, -10, 5, 0, 10), 5),
        ('roster', (True, 2, 1, 7, 7), 4),
        ('premium_wages', (True, -20, 0, 0, 7), 7),
        ('pending_retry', (True, -20, 0, 0, 7, 0, 7), 0),
        ('partial_pending', (True, -5, 0, 0, 10, 0, 5), 0),
        ('partial_paid', (True, 0, 0, 0, 10, 5), 0),
        ('additional_bill', (True, -5, 0, 2, 12, 0, 5), 2),
        ('paid_retry', (True, -13, 0, 0, 7, 7), 0),
        ('already_covered', (True, 3, 0, 3, 3), 0),
    ]
    for label, args, expected in cases:
        amount = support(*args)
        assert amount == expected
        print(label, amount)

def main():
    rows = {level:[] for level in range(1,5)}
    for seed in SEEDS:
        random.seed(seed)
        gen = PlayerGenerator()
        for level, count in enumerate((32,32,64,128),1):
            for i in range(count):
                team=NS(id=f"{level}-{i}",overall_rating=calculate_initial_team_overall(level, i%8+1))
                squad=gen.generate_squad(team,size=15,league_level=level)
                assert len(squad)==15
                rows[level].append((sum(p.wage for p in squad),minimum(squad)))
    print("seeds",SEEDS)
    print("10k units. tier teams median15 median12 median12_week fixed10_excess fixed10_short fixed10_exact")
    for level, teams in rows.items():
        full, needed = zip(*teams)
        week = [w / 4 for w in needed]
        fixed = D(100000)
        print(level,len(teams),*(round(median(v)/10000,2) for v in (full,needed,week)),
              sum(w<fixed for w in week),sum(w>fixed for w in week),sum(w==fixed for w in week))
    for costs in range(16):
        for eligible in range(costs+1):
            for available in range(-8,17):
                grant = support(True, available, 0, costs, eligible)
                assert 0 <= grant <= eligible
                assert grant <= max(0, costs - available)
                for paid in range(grant+1):
                    assert support(True, available+paid, 0, costs, eligible, paid, grant-paid) == 0
    print("split posting invariants ok")
    check()

if __name__=="__main__":
    main()
