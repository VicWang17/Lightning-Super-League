"""Observe the first new third-man choice in a break. Freeze identities,
then rerun without the choice, keeping the old third-man and sprint code."""
from pathlib import Path
import os
import sys
import subprocess
import json

root = Path(__file__).resolve().parents[3]/'match-engine'
folder = root/'internal/pitch'
out = Path(sys.argv[1]).resolve()
out.mkdir(parents=True, exist_ok=True)
mapping = {}

def replace(filename, changes):
    original = folder/filename
    temporary = out/filename
    text = original.read_text()
    for old,new in changes:
        assert text.count(old)==1,(filename,old)
        text = text.replace(old,new)
    temporary.write_text(text)
    mapping[str(original)] = str(temporary)

replace("press.go",[
    ('type ShoulderCheck struct {', '''type sampleRun struct {
        Tick, From, B, C, Opp int
        Initial, Gap, Nearest, Lead float64
        Live, Received, Passed, Linked bool
    }
    var skipSlip bool
    var runSample sampleRun
    type ShoulderCheck struct {'''),
    ('j, point = m.slipMarker(from, via, p.Target, eta)', '''if !skipSlip {
        j, point = m.slipMarker(from, via, p.Target, eta)
        if j>=0 && runSample.Tick==0 {
            mark,dist:=m.nearest(1-s,m.Players[j].P,-1,false)
            runSample=sampleRun{Tick:m.Tick,From:from,B:via,C:j,Opp:mark,Initial:dist}
        }
    }''')
])
replace('pace_review_test.go',[
    ('type pacePair struct {', '''type pacePair struct {
        On,Off sampleRun
        Control pacePlay'''),
    ('r.Ended = n + 1','''r.Ended = n + 1
        a:=&runSample
        if a.Tick>0 && m.Tick-a.Tick<=3*Hz {
            for _,e:=range m.Events[seq:] {
                if e.Side!=s {continue}
                if e.Kind=="receive" && e.Actor==a.B && e.Other==a.From {a.Received=true}
                if a.Received && (e.Kind=="pass"||e.Kind=="chip"||e.Kind=="cross") && e.Actor==a.B && e.Other==a.C {a.Passed=true}
                if a.Passed && e.Kind=="receive" && e.Actor==a.C && e.Other==a.B {a.Linked=true}
            }
        }'''),
    ('b := &m.Ball','''if a.Tick>0 && m.Tick-a.Tick==12 {
            q:=m.Players[a.C]
            a.Live=true
            a.Gap=q.P.Sub(m.Players[a.Opp].P).Len()
            _,a.Nearest=m.nearest(1-s,q.P,-1,false)
            a.Lead=m.attacking(s,q.P.X)
        }
        b := &m.Ball'''),
    ('f.B = playPace(t, raw, f, Version, false)','''runSample=sampleRun{}
        f.B = playPace(t, raw, f, Version, false)
        f.On=runSample
        if f.On.Tick!=0 {
            runSample=sampleRun{Tick:f.On.Tick,From:f.On.From,B:f.On.B,C:f.On.C,Opp:f.On.Opp,Initial:f.On.Initial}
            skipSlip=true
            f.Control=playPace(t,raw,f,Version,false)
            skipSlip=false
            f.Off=runSample
        }
        runSample=sampleRun{}'''),
    ('rows = append(rows, f)','if f.On.Tick!=0 {rows = append(rows, f)}')
])
overlay=out/'markers.json'
overlay.write_text(json.dumps({"Replace":mapping}))
for n in ('paired','hold'):
    (out/n).mkdir(exist_ok=True)
    subprocess.run(['go','test','-count=1','-overlay',str(overlay),'-run','^TestPacePairs$','./internal/pitch'],
        cwd=root,env=dict(os.environ,LSL_CONFIRM='1',LSL_PACE_HOLDOUT='1' if n=='hold' else '0',LSL_RESEARCH_DIR=str(out/n)),check=True)
