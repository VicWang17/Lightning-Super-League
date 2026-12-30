"""Summarize final trial files. Export no names or player IDs."""
from collections import Counter
import json
from pathlib import Path
import sys

root, prefix, version = Path(sys.argv[1]), sys.argv[2], sys.argv[3]
origins, launches, active, chains = Counter(), Counter(), Counter(), Counter()
examples = []
matches = set()
for game in range(1, 129):
    data = json.loads((root / f"{prefix}-{game:03}.json").read_text())["Record"]["Match"]
    assert data["Version"] == version
    matches.add(data["ID"])
    recent = []
    for ev in data["Events"]:
        kind = ev["kind"]
        if kind in ("chip", "cross", "pass", "shot"):
            launches[kind] += 1
        if kind == "header":
            origins[ev["flight"]] += 1
            active[game] += 1
            tick = ev["tick"]
            recent = [v for v in recent if tick - v[0] <= 20]
            recent.append((tick, ev["actor"], [round(c, 3) for c in ev["spot"]]))
            chains[len(recent)] += 1
            if len(recent) >= 5:
                examples.append(dict(fixture=game, contacts=recent.copy()))
assert len(matches) == 128
print(json.dumps(dict(version=version, games=len(matches), launches=launches, origins=origins,
                      headers=sum(origins.values()), min=min(active.values(), default=0) if len(active)==128 else 0,
                      max=max(active.values(), default=0), in_20_steps=chains, clusters=examples), indent=2))

