"""Separate same-player push recoveries from other loose balls, preserving the historical classification."""
from pathlib import Path
import json
import os
import subprocess
import sys

source=Path(__file__).resolve().parents[3]/'match-engine/internal/pitch'
out=Path(sys.argv[1]).resolve()
out.mkdir(exist_ok=True,parents=True)
path=source/'final_review_test.go'
code=path.read_text()
tag='if kind == "save" &&'
assert code.count(tag)==1
new=out/path.name
new.write_text(code.replace(tag,'''if kind=="loose" && e.Flight=="push" && e.Actor==e.Other { kind="selfPush" }
				'''+tag))
cfg=out/"config.json"
cfg.write_text(json.dumps(dict(Replace={str(path):str(new)})))
for label,folder in [('17','pre'),('18','final')]:
    dest=out/label
    dest.mkdir(exist_ok=True)
    subprocess.run(["go","test","-count=1","-timeout=20m","-overlay",str(cfg),"-run","^TestFinalAudit$","."],cwd=source,check=True,env=dict(os.environ,LSL_RESEARCH_DIR=str(dest),LSL_REFERENCE='pitch/'+label,LSL_CONFIRM='1'))
    rows=json.loads((dest/'zones.json').read_bytes())
    for r in rows:
        for s in r['Shots'] or []:
            if s['Kind']=='selfPush':
                s['Kind']='loose'
    assert rows==json.loads((out.parent/folder/'zones.json').read_bytes())
    print(label, "matched every shot")

