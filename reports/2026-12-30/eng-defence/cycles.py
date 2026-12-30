"""Annotate four-pass sequences in a disposable copy of the same observer."""
import json, os, subprocess, sys
from pathlib import Path

source = Path(__file__).resolve().parents[3]/'match-engine/internal/pitch'
root = Path(sys.argv[1]).resolve()
file = source/'final_review_test.go'
code = file.read_text()
def insert(marker, suffix):
    global code
    assert code.count(marker)==1
    code = code.replace(marker,marker+'\n'+suffix)
insert('type exchange struct {','GK bool')
insert('chain.Tick = m.Tick','chain.GK = m.Players[e.Actor].keeper() || m.Players[e.Other].keeper()')
for version in (18,19):
    out=root/('cycles'+str(version))
    out.mkdir(exist_ok=True, parents=True)
    probe=out/file.name
    probe.write_text(code)
    cfg=out/'overlay.json'
    cfg.write_text(json.dumps(dict(Replace={str(file):str(probe)})))
    subprocess.run(['go','test','-count=1','-timeout=20m','-overlay',str(cfg),'-run','^TestFinalAudit$','.'],
        cwd=source,check=True,env=dict(os.environ,LSL_REFERENCE='pitch/'+str(version),LSL_CONFIRM='1',LSL_RESEARCH_DIR=str(out)))
    rows=json.loads((out/'zones.json').read_bytes())
    clean=[]
    for r in rows:
        for pair in r['Pairs'] or []:
            clean.append(dict(game=r['Game'],repeat=r['Repeat'],**pair))
            del pair['GK']
    reference=root/('pre' if version==18 else 'done')/'zones.json'
    assert rows==json.loads(reference.read_bytes())
    (out/'cycles.json').write_text(json.dumps(clean,ensure_ascii=False))
    print('Matched all zone checks',version,len(rows),len(clean))
