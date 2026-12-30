"""Repeat the validation attacks with one behaviour removed per replay."""
import json
from pathlib import Path
import os
import subprocess
import sys

root=Path(__file__).resolve().parents[3]/'match-engine'
folder=root/'internal/pitch'
out=Path(sys.argv[1]).resolve()
out.mkdir(parents=True,exist_ok=True)
files={}
def edit(name, substitutions):
    file=folder/(name+'.go')
    text=file.read_text()
    for old,new in substitutions:
        assert text.count(old)==1, old
        text=text.replace(old,new)
    target=out/file.name
    target.write_text(text)
    files[str(file)]=str(target)

edit('final_fork_test',[
    ('type endPair struct {','type endPair struct {\n Without map[string]endPlay'),
    ('a, z := row.A, row.B','''row.Without=map[string]endPlay{}
        for _,key:=range []string{"cover","sweep","turn","support","face","line"} {
            omitFinal=key
            row.Without[key],_=forkEnd(raw,Version,false)
        }
        omitFinal=""
        a, z := row.A, row.B''')])
edit('final_attack',[
    ('import "math"','import "math"\nvar omitFinal string'),
    ('return m.attacking(p.Side, b.P.X) >= 2*Length/3','return omitFinal!="face" && m.attacking(p.Side, b.P.X) >= 2*Length/3'),
    ('if p.keeper() || m.attacking(p.Side, b.P.X)','if omitFinal=="turn" || p.keeper() || m.attacking(p.Side, b.P.X)'),
    ('if via < 0 || from < 0','if omitFinal=="support" || via < 0 || from < 0'),
    ('if m.attacking(s, b.P.X) < 2*Length/3 || q.keeper()', 'if omitFinal=="line" || m.attacking(s, b.P.X) < 2*Length/3 || q.keeper()')])
edit('final_cover',[
    ('if b.Owner >= 0 || b.Gather', 'if omitFinal=="sweep" || b.Owner >= 0 || b.Gather'),
    ('if b.Gather != nil || (b.Flight','if omitFinal=="cover" || b.Gather != nil || (b.Flight')])
overlay=out/'overlay.json'
overlay.write_text(json.dumps({'Replace':files}))
subprocess.run(['go','test','-count=1','-overlay',str(overlay),'-v','-timeout=20m','-run','^TestFinalForks$','./internal/pitch'],
    env=dict(os.environ,LSL_EXTRA='1',LSL_RESEARCH_DIR=str(out)),cwd=root,check=True)
