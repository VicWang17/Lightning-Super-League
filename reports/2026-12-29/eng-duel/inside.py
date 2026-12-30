"""Test one change in a transient Go overlay. No shipping flag or save change."""
import json
import os
from pathlib import Path
import subprocess
import sys

root = Path(__file__).resolve().parents[3] / "match-engine"
out = Path(sys.argv[1]).resolve()
out.mkdir(parents=True, exist_ok=True)
file = root / "internal/pitch/spacing.go"
old = file.read_text()
anchor = "m.offerThird(side, b.Last, b.Intended)"
assert old.count(anchor) == 1
new = old.replace(anchor, "if !m.insideOnSwitch(side,b.Last,b.Intended) {" + anchor + "}")
# Experiment only. Identify a possible switch from the observed passer and
# the receiver's interception point. Exclude the deep screen and centre backs.
new += """
func (m *Match) insideOnSwitch(s, passer, via int) bool {
    if passer < 0 {return false}
    a,p:=&m.Players[passer],&m.Players[via]
    at:=p.Target
    y:=at.Y-Width/2
    if p.keeper() || math.Abs(y)<4 || (a.P.Y-Width/2)*y>=0 || math.Abs(at.Y-a.P.Y)<13 {
        return false
    }
    x:=m.attacking(s,at.X)
    if x<Length/2 || x>Length-7 {return false}
    left:=m.Ball.P.Sub(at).Len()/max(1,m.Ball.V.Len())
    limit:=m.lineAt(s)
    best,who:=0.,-1
    var selected Vec
    for k,j:=range m.Teams[s].Slots {
        if k==0 || j<0 || j==via || j==passer {continue}
        q:=&m.Players[j]
        unit,_,_:=role(m.Teams[s].Shape,k)
        if unit<2 || q.Busy>m.Tick || q.RunUntil>m.Tick || m.attacking(s,q.P.X)<x-2 {continue}
        for _,forward:=range []float64{4,7} {
            for _,inside:=range []float64{4,7} {
                point:=m.spot(s,min(limit-.85,x+forward),at.Y-math.Copysign(inside,y)).Field(1)
                if m.attacking(s,point.X)<x+3 {continue}
                eta:=q.arrivalAt(point,.8,m.Tick)
                if eta>left+.8 {continue}
                if _,d:=m.nearest(s,point,j,false);d<2.8 {continue}
                pace:=15.1+5.7*p.Pass
                flight:=delivery{point,pace,min(pace,6+.79*point.Sub(at).Len())}
                path:=m.passingWindow(p,q,at,flight)
                margin:=min(path.lane,path.receive)
                if margin<=0 {continue}
                _,gap:=m.nearest(1-s,point,-1,false)
                value:=min(1,margin)+.17*min(6,gap)-.32*eta
                if value>best {best,who,selected=value,j,point}
            }
        }
    }
    if who<0{return false}
    m.Players[who].Target=selected
    return true
}
"""
(out / file.name).write_text(new)
cfg = out / "overlay.json"
cfg.write_text(json.dumps({"Replace": {str(file): str(out / file.name)}}))
env = dict(os.environ, LSL_RESEARCH_DIR=str(out), LSL_REFERENCE="")
subprocess.run(["go", "test", "-count=1", "-overlay=" + str(cfg), "-v",
                "-run", "^TestDuel(Width|Switches)$", "./internal/pitch"],
               cwd=root, check=True, env=env)

