"""Build a self-contained reader for numeric results. No network calls."""

import csv
import json
from pathlib import Path

from analysis import OUT


def load(name):
    with (OUT / f"{name}.csv").open() as f:
        return list(csv.DictReader(f))


def collect():
    views = {}
    for name in ("trajectories", "long"):
        for r in load(name):
            mode, n = r["method"], r["managers"]
            key = f"{mode}-{n}"
            points = views.setdefault(key, {})
            point = [
                float(r[field])
                for field in (
                    "p10",
                    "p50",
                    "p90",
                    "buy_any",
                    "aid_rate",
                    "first_top",
                    "wage",
                    "transfers",
                    "pool",
                    "first_up",
                    "stars",
                    "rating_gap",
                    "activated",
                    "top10_share",
                )
            ]
            if r["s"] in points:
                assert point == points[r["s"]], key
            points[r["s"]] = point
    core = {k: [v[str(s)] for s in range(1, len(v) + 1)] for k, v in views.items()}
    policies = [
        {
            k: r[k]
            for k in (
                "method",
                "managers",
                "first",
                "p50",
                "buy_any",
                "aid_rate",
                "transfers",
                "index",
                "net",
            )
        }
        for name in ("stress", "combined")
        for r in load(name)
    ]
    return {"scenarios": core, "stress": policies, "prices": load("opening"), "low": load("opening82")}


if __name__ == "__main__":
    source = Path(__file__).with_name("economy.html.in").read_text()
    payload = json.dumps(collect(), ensure_ascii=False, separators=(",", ":"))
    (OUT.parent / "economy.html").write_text(source.replace("/*RESULTS*/", payload))
    print("Saved", len(payload), "characters of measurements.")
