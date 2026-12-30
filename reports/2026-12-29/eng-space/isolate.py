"""Replay the locked round with one change removed per Go overlay.
Usage: python3 isolate.py ABS_OUTPUT_PATH [name ...]  with LSL_ROUND set.
No switch or mutable copy is added to the match server.
"""
from pathlib import Path
import os
import sys
import subprocess
import json
root=Path(__file__).resolve().parents[3]/'match-engine'
path=root/'internal/pitch'
out=Path(sys.argv[1]).resolve()
cuts={
    'none':[('types','return m.Version == Version }','return false }'),
            ('types','return m.readsSpace() ||','return m.Version==Version ||')],
    'room':[('movement','m.giveRoom(side, limit)',''),
            ('delivery','m.readsSpace() && !forced','false && !forced')],
    'show':[('spacing','m.showAfterPress(','// m.showAfterPress('),
            ('play','m.releaseAfterPress(i) || ','')],
    'trail':[('spacing','m.trailingRun(','// m.trailingRun(')],
    'window':[('reading','m.closingWindow(p, next, horizon, &c, plan)','')],
    'weight':[('support_space','if m.Restart != nil || q.keeper()','if true || q.keeper()')],
    'pursuit':[('spacing','if b.Flight == "push" {','if false {')],
    'push':[('play',' || m.tryPush(i)','')],
    'bend':[('ball','spin = m.passSpin(p, route.point.Sub(b.P), eta, vz, wide)','')],
    'feet':[('ball','if b.Owner == i && b.Z <= Radius+.036','if false')],
    'finish':[('strike','m.readsSpace() && !penalty','false && !penalty'),
              ('reading','m.readsSpace() && b.Owner == i','false && b.Owner == i')],
}
for name in sys.argv[2:] or cuts:
    folder=out/name
    folder.mkdir(exist_ok=True,parents=True)
    patch={}
    for f,old,new in cuts[name]:
        source=path/(f+'.go')
        dest=folder/source.name
        text=(dest if str(source) in patch else source).read_text()
        assert text.count(old)==(2 if old in ['m.showAfterPress(', 'm.readsSpace() && !penalty'] else 1),(name,old,text.count(old))
        dest.write_text(text.replace(old,new))
        patch[str(source)]=str(dest)
    cfg=folder/'overlay.json'
    cfg.write_text(json.dumps({'Replace':patch}))
    print(name,flush=True)
    subprocess.run(['go','test','-count=1','-timeout=20m','-overlay',str(cfg),'-run','^TestSpaceActions$','./internal/pitch'],
        cwd=root,check=True,env=dict(os.environ,LSL_LOCKED_ONLY='1',LSL_RESEARCH_DIR=str(folder),LSL_REFERENCE=''))
