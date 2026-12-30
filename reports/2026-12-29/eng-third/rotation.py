"""Track attempted turns in the wide and neutral sides of the press panel.
The first release, challenge or shot ends the uninterrupted carry."""
import json
import os
from pathlib import Path
import subprocess
import sys

root=Path(__file__).resolve().parents[3]/'match-engine'
src=root/'internal/pitch'
out=Path(sys.argv[1]).resolve()
out.mkdir(parents=True,exist_ok=True)
files={}
def overlay(name,changes):
    f=src/name
    text=f.read_text()
    for a,b in changes:
        assert text.count(a)==1,a
        text=text.replace(a,b)
    target=out/name
    target.write_text(text)
    subprocess.run(['gofmt','-w',str(target)],check=True)
    files[str(f)]=str(target)

overlay('press_review_test.go',[
    ('"even", "high", "tight", "direct", "wide", "vision", "touch"','"high", "wide"')])
overlay('study_test.go',[
    ('type observation struct {','''type rotationStats struct {
        Turns,Abort,Planted,Steps,AbortedShot,QuickShot,Close,Repeat,Kept,Retreat,GainHalf,GainOne int
        Net,Travel float64
    }
    type observation struct {
        Rotation [2]rotationStats'''),
    ('var lanes [2]flankTrace','''var lanes [2]flankTrace
    start,aborted,tries:=0,0,0
    var spot Vec'''),
    ('n := len(m.Events)\n\t\tm.TickOnce()', '''n := len(m.Events)
        owner,plan:=m.Ball.Owner,m.Ball.Plan
        m.TickOnce()
        if a:=m.Ball.Plan; a!=nil && a.Turning && plan==nil {
            start,spot=m.Tick,m.Ball.P
            tries++
            key:=0
            if m.Players[owner].Side!=s {key=1}
            o.Rotation[key].Turns++
            if tries>1{o.Rotation[key].Repeat++}
        }
        if owner>=0 {
            key:=0
            side:=m.Players[owner].Side
            if side!=s {key=1}
            r:=&o.Rotation[key]
            if plan!=nil && plan.Turning && m.Ball.Plan==nil && m.Tick==plan.StrikeAt {
                r.Planted++
                if m.Ball.Owner==owner {
                    r.Abort++
                    aborted=m.Tick
                    dx:=(m.Ball.P.X-spot.X)*m.SideSign(side)
                    r.Steps+=m.Tick-start
                    r.Net+=dx
                    r.Travel+=m.Ball.P.Sub(spot).Len()
                    if dx < 0 {r.Retreat++}
                    if dx >= .5 {r.GainHalf++}
                    if dx >= 1 {r.GainOne++}
                }
            }
            if aborted>0 {
                for _,e:=range m.Events[n:] {
                    if e.Kind=="shot" && e.Actor==owner {
                        r.AbortedShot++
                        if m.Tick-aborted<=15 {r.QuickShot++}
                        if math.Hypot(m.ownEnd(1-e.Side)-e.Spot[0], e.Spot[1]-Width/2)<8 {r.Close++}
                    }
                }
                if m.Tick-aborted==20 && m.Ball.Owner==owner {r.Kept++}
            }
        }
        if m.Ball.Owner!=owner {aborted,tries=0,0}''')])
patch=out/'overlay.json'
patch.write_text(json.dumps({'Replace':files}))
subprocess.run(['go','test','-count=1','-overlay',str(patch),'-timeout=20m','-run','^TestPressValidation$','./internal/pitch'],
    env=dict(os.environ,LSL_RESEARCH_DIR=str(out),LSL_REFERENCE=''),cwd=root,check=True)
