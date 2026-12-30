"""Trace the negative example with the production movement and kick logic."""
from pathlib import Path
import json, os, sys, subprocess
out = Path(sys.argv[1]).resolve()
source = Path(__file__).resolve().parents[3]/'match-engine/internal/pitch'
out.mkdir(exist_ok=True,parents=True)
cfg = out/'config.json'
paths = {}
for name,key,extra in [
    ('ball.go','func (m *Match) pass(i, j int, loft, wide bool) {','\n\ttraceRelease(m,i,j)'),
    ('out_ball.go','if who >= 0 {','\n\turgentTick = m.Tick')]:
    code=(source/name).read_text()
    assert code.count(key)==1
    (out/name).write_text(code.replace(key,key+extra))
    paths[str(source/name)]=str(out/name)
name='route_probe.go'
(out/name).write_text(r'''package pitch
import ("math"; "fmt")
var urgentTick int
func traceRelease(m *Match,i,j int) {
    if m.Tick<37610 || m.Tick>37845{return}
    p,b:=&m.Players[i], &m.Ball
    t:=m.chaseBall(1-p.Side,b.P.Add(p.V.Times(.24)))
    for slot,k:=range m.Teams[p.Side].Slots {
        if k<0||k==i{continue}
        q:=&m.Players[k]
        r:=m.lead(p,q,b.P)
        d:=r.point.Sub(b.P)
        w:=m.passingWindow(p,q,b.P,r)
        lane,room:=releaseMargins(p,q,d,w)
        a:=math.Acos(clamp(d.Unit().Dot(p.Facing),-1,1))*180/math.Pi
        fmt.Printf("ROUTE %d,%d,%t,%.3f,%d,%t,%.3f,%.3f,%.1f,%.3f,%.3f,%t\n",m.Tick,i,urgentTick==m.Tick,t.arrival,slot,k==j,d.Len(),d.X*m.SideSign(p.Side),a,lane,room,q.Busy>m.Tick)
    }
}
''')
paths[str(source/name)]=str(out/name)
cfg.write_text(json.dumps(dict(Replace=paths)))
def run(path,flags):
    path.mkdir(exist_ok=True)
    return subprocess.check_output(['go','test','-v','-count=1',*flags,'-run','^TestDefenceMovie$','.'],cwd=source,text=True,
        env=dict(os.environ,LSL_MOVIE='7,37610,235',LSL_FULL='1',LSL_RESEARCH_DIR=str(path)))
run(out/'plain',[])
log=run(out,['-overlay',str(cfg)])
assert (out/'19.json').read_bytes()==(out/'plain/19.json').read_bytes()
# The test plays both versions in chronological order.
rows=[line[6:] for line in log.splitlines() if line.startswith('ROUTE ')]
start=max(i for i,x in enumerate(rows) if x.startswith('37628,3,'))
while start and rows[start-1].startswith('37628,3,'):
    start-=1
rows=rows[start:]
assert len(rows)==42
(out/'route.csv').write_text('tick,carrier,emergency,arrival,slot,selected,distance,progress,angle,lane,room,busy\n'+'\n'.join(rows)+'\n')
print('Matched all frames of the back-pass sequence')
