"""Observe actual decisions in a disposable build. Verify every match row unchanged."""
from pathlib import Path
import json
import os
import sys
import subprocess

source=Path(__file__).resolve().parents[3]/'match-engine/internal/pitch'
out=Path(sys.argv[1]).resolve()
out.mkdir(exist_ok=True,parents=True)
paths={}
def modify(file,a,b,extra=""):
    path=source/(file+".go")
    code=path.read_text()
    assert code.count(a)==1,(file,a)
    new=out/path.name
    new.write_text(code.replace(a,b)+extra)
    paths[str(path)]=str(new)

modify("reading","if c.to >= 0 && c.release > max(c.finish, c.carry) {",
"""if v.Size2() >= 144 {
		decisionProbe(m,i,c,due)
	}
	if c.to >= 0 && c.release > max(c.finish, c.carry) {""")
modify("carry_audit_test",'writeLineRows(t, d, "carry.json", rows)',
'''writeLineRows(t, d, "carry.json", rows)
		writeLineRows(t,d,"decisions.json",bins)''',r"""
var bins=map[string]int{}
var sampleLock sync.Mutex
func countProbe(key string) {
	sampleLock.Lock()
	bins[key]++
	sampleLock.Unlock()
}
func actionProbe(c choice)string{
	if c.to>=0 && c.release>max(c.finish,c.carry){return "pass"}
	if c.finish>c.carry{return "shoot"}
	return "carry"
}
func decisionProbe(m *Match,i int,c choice,due bool) {
	p:=&m.Players[i]
	from:=m.Ball.P
	ray:=m.spot(p.Side,Length,Width/2).Sub(from)
	timer:=m.chaseBall(1-p.Side,from).arrival
	plan:=m.shotPlan(p,ray.Len(),timer,false,false)
	w:=m.shootingLane(p,from,0,plan)
	// Keep current positions, instructions and condition. Compare only
	// the instantaneous ranking on this same pitch/19 state.
	clone:=*m
	clone.Version="pitch/18"
	before:=clone.weigh(i)
	if due {before.carry-=.035}
	act:=actionProbe(c)
	countProbe("comparison/"+actionProbe(before)+"/"+act)
	switch{
	case ray.Unit().Dot(p.Facing)<.65: countProbe("lane/turned/"+act)
	case w.opening<.04: countProbe("lane/closed/"+act)
	case w.opening<.3: countProbe("lane/narrow/"+act)
	default: countProbe("lane/open/"+act)
	}
	if ray.Len()>=16{countProbe("distance/far/"+act)}else{countProbe("distance/mid/"+act)}
}
""")
cfg=out/"config.json"
cfg.write_text(json.dumps(dict(Replace=paths)))
subprocess.run(["go","test","-count=1","-timeout=20m","-overlay",str(cfg),"-run","^TestCarryAudit$","."],cwd=source,check=True,env=dict(os.environ,LSL_RESEARCH_DIR=str(out),LSL_REFERENCE='',LSL_NEW_SEEDS='',LSL_CONFIRM='1'))
assert (out/'carry.json').read_bytes()==(out.parent/'done/carry.json').read_bytes()
print("Matched every carry audit row")

