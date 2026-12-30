"""Ablate one tactical read without putting test toggles in a match."""
from pathlib import Path
import os
import sys
import subprocess
import json
root=Path(__file__).resolve().parents[3]/'match-engine'
path=root/'internal/pitch'
out=Path(sys.argv[1]).resolve()
keys={'plant':['m.replant(p)'],'hip':['m.freeFoot(i, j, d)','m.pressHip(s, first, pressure)'],
      'risk':['m.pivotRisk(p, q, route, w)'],'relay':['m.relayChange(c, p.Target, eta)'],
      'diagonal':['m.insideAngle(side,'],'switch':['m.switchValue(p, q, route, w, lob)'],
      'guard':['m.guardBuildUp(side)'],'recover':['m.recoverCentre(s, first, screen, depth)']}
for name in sys.argv[2:] or keys:
    folder=out/name
    folder.mkdir(exist_ok=True,parents=True)
    patch={}
    calls=sum((keys[k] for k in name.split('+')),[])
    count={k:0 for k in calls}
    for f in path.glob('*.go'):
        if f.name.endswith('_test.go'):continue
        text=f.read_text()
        before=text
        for k in calls:
            if k not in text:continue
            count[k]+=text.count(k)
            text=''.join(line if k not in line else 'if false { '+line.strip()+' }\n' for line in text.splitlines(keepends=True))
        if 'plant' in name and f.name=='press.go':
            text=text.replace(' && (!m.readsRelay() || m.Ball.Plan == nil)','')
        if text!=before:
            dest=folder/f.name
            dest.write_text(text)
            patch[str(f)]=str(dest)
    assert all(v==(2 if k in keys['risk']+keys['diagonal'] else 1) for k,v in count.items()),count
    cfg=folder/'overlay.json'
    cfg.write_text(json.dumps({'Replace':patch}))
    print(name,flush=True)
    subprocess.run(['go','test','-count=1','-timeout=20m','-overlay',str(cfg),'-run','^TestRelayReview$','./internal/pitch'],
        cwd=root,check=True,env=dict(os.environ,LSL_PILOT='1',LSL_RESEARCH_DIR=str(folder),LSL_EXTRA='0',LSL_REFERENCE=''))
