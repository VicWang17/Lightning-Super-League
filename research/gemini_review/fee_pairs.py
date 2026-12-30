"""Isolate fees from market frequency without altering the game's parameters.

Run with the same cached FIN-11 seeds as economy_stress_audit.py. Baselines
must replicate the independent audit's original snapshots at all checkpoints.
"""
from concurrent.futures import ProcessPoolExecutor
import csv
import json
from pathlib import Path
from statistics import mean

import economy_stress_audit as audit

HERE = Path(__file__).resolve().parent
COHORTS = {1: (2,), 9: (2, 5, 8, 11, 14, 17, 20, 23, 26)}
KEYS = ["total_cash_wan", "net_inject_wan", "can_buy_core_pct", "aid_pct", "paid_deals", "wealth_gini"]


def trial(options):
    windows, buyer, seller, seed = options
    label = ("A1_82_cautious_1w_256m" if windows == 1 else "A3a_82_cautious_9w_256m")
    v = audit.Variant("paired", reserve="adaptive", wage_pct=82, bids=55, intake=True, protect=True,
                      cautious=True, windows=COHORTS[windows], buyer_pct=buyer, seller_pct=seller)
    audit.CHECKPOINTS = range(1, 101)
    rows, *_ = audit.run_long_horizon(label, seed, 256, v)
    verified = 0
    if (buyer, seller) == (2, 5):
        with (HERE/"out/long_horizon_100s.csv").open() as file:
            for row in csv.DictReader(file):
                if row["scenario"] != label or int(row["seed"]) != seed:
                    continue
                for key, value in rows[int(row["season"])].items():
                    if str(value) != row[key]:
                        raise ValueError((seed, label, row["season"], key, value, row[key]))
                verified += 1
        if verified != 8:
            raise ValueError("missing checkpoints")
    return dict(windows=windows, buyer=buyer, seller=seller, seed=seed, verified=verified,
                last20={key: round(mean(rows[s][key] for s in range(81,101)), 4) for key in KEYS},
                season100={key: rows[100][key] for key in KEYS})


if __name__ == "__main__":
    experiments = [(n,b,s,i) for n in COHORTS for b,s in [(2,5),(0,0),(2,0),(0,5)] for i in audit.SEEDS]
    with ProcessPoolExecutor(max_workers=2) as pool:
        results = list(pool.map(trial, experiments))
    print(json.dumps(results, indent=2))
