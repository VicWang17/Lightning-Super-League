"""Reprice reproducible opening squads without connecting to a database."""

import csv
import random
import sys
from pathlib import Path
from statistics import median
from types import SimpleNamespace

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "backend"))
from app.core.economy_config import EconomyConfig
from app.services.player_generator import (
    PlayerGenerator,
    calculate_initial_team_overall,
)
from app.services.transfer_service import TransferService

SEEDS = (1222, 2026, 3903678, 869, 10007, 40567)
OUT = ROOT / "reports/2026-12-23/economy"


def sample(seed):
    random.seed(seed)
    gen = PlayerGenerator()
    econ = EconomyConfig()
    clubs, players = [], []
    for i in range(256):
        tier = (1, 2, 3, 3, 4, 4, 4, 4)[i % 64 // 8]
        cash = (5 - tier) * 5_000_000 + 5_000_000
        team = SimpleNamespace(id=str(i), overall_rating=calculate_initial_team_overall(tier, i % 8 + 1))
        squad = gen.generate_squad(team, size=15, league_level=tier)
        assert len(squad) == 15
        cost = sum(p.wage for p in squad)
        stable = sum(x.base_by_level[tier] for x in (econ.broadcast, econ.sponsor, econ.season_ticket))
        youth = (stable + cash // 10) / 10
        # One keeper, seven outfield. Ordinary starter = middle of the eight.
        keeper = max((p for p in squad if p.position.value.lower() == "gk"), key=lambda p: p.ovr)
        starters = [keeper] + sorted(
            (p for p in squad if p.position != keeper.position), key=lambda p: -p.ovr
        )[:7]
        values = [TransferService.value_for(p, tier) for p in starters]
        clubs.append(
            {
                "seed": seed,
                "club": i,
                "tier": tier,
                "opening": cash,
                "stable": stable,
                "youth": youth,
                "wage": cost,
                "base_margin": stable - youth - cost,
                "cap": econ.wage_cap.base_by_level[tier],
                "xi": sum(p.ovr for p in starters) / 8,
                "starting_price": median(values),
                "cash_multiple": round(cash / median(values), 3),
                "stars": sum(p.ovr >= 90 for p in squad),
            }
        )
        for j, p in enumerate(squad):
            players.append(
                {
                    "seed": seed,
                    "club": i,
                    "id": i * 15 + j,
                    "tier": tier,
                    "position": p.position.value,
                    "age": p.age_at(1),
                    "ovr": p.ovr,
                    "potential": p.potential_max,
                    "wage": p.wage,
                    "price": TransferService.value_for(p, tier),
                    "end": p.contract_end_season,
                }
            )
    return clubs, players


def save(path, rows):
    with path.open("w", encoding="utf-8", newline="") as f:
        out = csv.DictWriter(f, fieldnames=list(rows[0]), lineterminator="\n")
        out.writeheader()
        out.writerows(rows)


if __name__ == "__main__":
    import argparse

    parser = argparse.ArgumentParser()
    parser.add_argument("--cache", type=Path, default=ROOT / ".cache/fin11")
    args = parser.parse_args()
    args.cache.mkdir(parents=True, exist_ok=True)
    OUT.mkdir(parents=True, exist_ok=True)
    clubs = []
    for seed in SEEDS:
        batch, players = sample(seed)
        clubs.extend(batch)
        save(args.cache / f"seed-{seed}.csv", players)
        print(seed, "stars", sum(t["stars"] for t in batch), flush=True)
    save(OUT / "generator.csv", clubs)
    for i in range(1, 5):
        print(
            i,
            {
                k: float(median(r[k] for r in clubs if r["tier"] == i))
                for k in clubs[0]
                if k not in ("club", "seed")
            },
        )
