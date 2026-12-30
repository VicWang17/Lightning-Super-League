"""Build isolated counterfactuals, never switch an active game."""
from pathlib import Path
import json
import os
import sys
import subprocess
source=Path(__file__).resolve().parents[3]/'match-engine/internal/pitch'
out=Path(sys.argv[1]).resolve()
cuts={
 "pace":[("close_control","if dir.Size2() < .1 {\n\t\treturn base","if true {\n\t\treturn base")],
 "shield":[("close_control","p, b := &m.Players[i], &m.Ball\n\twho,", "p, b := &m.Players[i], &m.Ball\n\tif true { j,d:=m.nearest(1-p.Side,b.P,-1,true); j,d=m.freeFoot(i,j,d); if j>=0 && d<m.challengeReach(j,b.P) && m.Players[j].Busy<=m.Tick && !m.jockey(j,i,d){ return j,d };return -1,0 }\n\twho,")],
 "sample":[("play","m.readsCarry() && !p.keeper() && m.Tick-b.Launched >= 5","m.readsCarry() && m.Tick%3==0 && !p.keeper() && m.Tick-b.Launched >= 5")],
 "touch":[("play","if m.readsCarry() && !p.keeper() {", "if false && !p.keeper() {"),("play","if !m.readsCarry() || p.keeper()", "if true || p.keeper()")],
 "contain":[("movement","m.containCarrier(p)", "")],
 "turn":[("movement","inDuel := m.duelStep", "inDuel := false && m.duelStep")],
 "push":[("push","m.readsCarry()","false"),("encounter","m.readsCarry()", "false")],
 "range":[("reading","if m.readsCarry()","if false"),("strike","if m.readsCarry()", "if false")],
}
for name in sys.argv[2:] or cuts:
 d=out/name
 d.mkdir(parents=True,exist_ok=True)
 edits={}
 for file,a,b in cuts[name]:
  path=source/(file+".go")
  code=path.read_text()
  assert a in code,(file,a)
  new=d/path.name
  new.write_text(code.replace(a,b))
  edits[str(path)]=str(new)
 cfg=d/"overlay.json"
 cfg.write_text(json.dumps(dict(Replace=edits)))
 print(name,flush=True)
 subprocess.run(["go","test","-count=1","-timeout=20m","-overlay",str(cfg),"-run","^TestCarryAudit$","."],cwd=source,check=True,env=dict(os.environ, LSL_RESEARCH_DIR=str(d),LSL_REFERENCE='',LSL_NEW_SEEDS=''))
