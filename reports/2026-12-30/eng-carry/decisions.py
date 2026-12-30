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
modify("play","if j, d := m.openTackle(i); j >= 0 && m.challenge(j, i, d) {",
"""j, d := m.openTackle(i)
		screenProbe(m,i,j)
		if j >= 0 && m.challenge(j, i, d) {""")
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
	// the instantaneous ranking on this same pitch/18 state.
	clone:=*m
	clone.Version="pitch/17"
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
func screenProbe(m *Match,i,j int) {
	if m.Tick%3!=0 {
		if j>=0 {countProbe("additional/between")}
		return
	}
	p:=&m.Players[i]
	at:=m.Ball.P
	k,d:=m.nearest(1-p.Side,at,-1,true)
	k,d=m.freeFoot(i,k,d)
	if k<0 || d>=m.challengeReach(k,at) || m.Players[k].Busy>m.Tick || m.jockey(k,i,d){
		if j>=0 {countProbe("additional/other")}
		return
	}
	if j>=0 {countProbe("legacy/available");return}
	to:=m.Players[k].P.Sub(at)
	body:=p.P.Sub(at)
	u:=body.Dot(to)/max(.01,to.Size2())
	if u>0 && u<1 && body.Sub(to.Times(u)).Size2()<.19*.19 {countProbe("legacy/torso")}else{countProbe("legacy/extension")}
}
""")
cfg=out/"config.json"
cfg.write_text(json.dumps(dict(Replace=paths)))
subprocess.run(["go","test","-count=1","-timeout=20m","-overlay",str(cfg),"-run","^TestCarryAudit$","."],cwd=source,check=True,env=dict(os.environ,LSL_RESEARCH_DIR=str(out),LSL_REFERENCE='',LSL_NEW_SEEDS='',LSL_CONFIRM='1'))
assert (out/'carry.json').read_bytes()==(out.parent/'final/carry.json').read_bytes()
print("Matched every carry audit row")

