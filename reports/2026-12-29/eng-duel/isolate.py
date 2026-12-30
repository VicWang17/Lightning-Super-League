"""Drop one decision group at a time in a Go build overlay. No production switches."""
import json
import os
from pathlib import Path
import subprocess
import sys

root = Path(__file__).resolve().parents[3] / "match-engine"
out = Path(sys.argv[1]).resolve()
groups = {
    "cover": ["cover", "play"],
    "guard": ["keeper", "movement"],
    "choice": ["reading"],
    "flanks": ["outlets", "spacing"],
    "scan": ["ball"],
}
for label, files in groups.items():
    d = out / label
    d.mkdir(parents=True, exist_ok=True)
    overlay = {}
    for name in files:
        f = root / "internal" / "pitch" / (name + ".go")
        source = f.read_text()
        if name == "ball":
            old = "m.readsDuel() && delivery"
            assert source.count(old) == 1
            source = source.replace(old, "false && delivery")
        else:
            assert "m.readsDuel()" in source
            source = source.replace("m.readsDuel()", "false")
        (d / f.name).write_text(source)
        overlay[str(f)] = str(d / f.name)
    config = d / "overlay.json"
    config.write_text(json.dumps({"Replace": overlay}))
    env = dict(os.environ, LSL_RESEARCH_DIR=str(d), LSL_REFERENCE="")
    subprocess.run(["go", "test", "-count=1", "-overlay=" + str(config),
                    "-run", "^Test(DuelReview|KeeperAudit)$", "./internal/pitch"],
                   cwd=root, check=True, env=env)
    print(label, len(json.loads((d / 'approach.json').read_text())), flush=True)

