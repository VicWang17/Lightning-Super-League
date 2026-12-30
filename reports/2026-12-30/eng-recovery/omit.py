"""Build isolated counterfactuals, never switch an active game."""
from pathlib import Path
import json
import os
import sys
import subprocess
source=Path(__file__).resolve().parents[3]/'match-engine/internal/pitch'
out=Path(sys.argv[1]).resolve()
# A single test binary prevents the compiler generating different
# floating point instructions for each treatment. Check the uncut arm.
hooks={
 "ref":[("movement","m.regroups() && m.Restart == nil","ON && m.regroups() && m.Restart == nil"),
        ("intervention","m.regroups() && p.active()","ON && m.regroups() && p.active()"),
        ("intervention","!m.regroups() && m.challengeFoul","(!ON || !m.regroups()) && m.challengeFoul")],
 "leg":[("regroup","p.Load +=", "if !ON {return};p.Load +=")],
 "boot":[("encounter","busy && m.regroups()","ON && busy && m.regroups()")],
 "loose":[("regroup","if b.secondBall() {","if b.secondBall() { if !ON {return};"),
          ("movement","m.regroups() && b.secondBall()","ON && m.regroups() && b.secondBall()"),
          ("movement","!m.regroups() || !b.secondBall()","!ON || !m.regroups() || !b.secondBall()")],
 "shape":[("regroup","m.repairBlock()", "if ON { m.repairBlock() }")],
 "second":[(file,"m.regroups()","(ON && m.regroups())") for file in ("out_ball","press","play","delivery")],
}
if '--race' in sys.argv:
 hooks={
  'roll':[('regroup','b.Gather == nil && meet.Sub','ON && b.Gather == nil && meet.Sub')],
  'support':[('regroup','m.balanceAround(s, runner, meet, true)','if ON { m.balanceAround(s, runner, meet, true) }')],
  'sprint':[('regroup','first.RunUntil = m.Tick + 4','if ON { first.RunUntil = m.Tick + 4 }')],
  'onset':[('effort','if m.Tick%4 != 0 && m.Ball.Launched == m.Tick-1','if ON && m.Tick%4 != 0 && m.Ball.Launched == m.Tick-1')],
  'neutral':[('movement','m.regroups() && b.secondBall()','ON && m.regroups() && b.secondBall()')],
 }
edits={}
out.mkdir(exist_ok=True,parents=True)
for name,group in hooks.items():
 for file,term,patch in group:
  path=source/(file+".go")
  new=out/path.name
  code=new.read_text() if str(path) in edits else path.read_text()
  assert code.count(term)==1,term
  new.write_text(code.replace(term,patch.replace("ON",f'(omitArm!="{name}")')))
  edits[str(path)]=str(new)
test=out/'types.go'
test.write_text((source/'types.go').read_text().replace('package pitch','package pitch\nimport "os"',1)+'\nvar omitArm=os.Getenv("LSL_OMIT")\n')
edits[str(source/'types.go')]=str(test)
cfg=out/"overlay.json"
cfg.write_text(json.dumps(dict(Replace=edits)))
subprocess.run(["go","test","-c","-overlay",str(cfg),"-o",str(out/'omit'),"."],cwd=source,check=True)
for name in (['control',*hooks] if '--forks' not in sys.argv and '--race' not in sys.argv else []):
 d=out/name
 d.mkdir(exist_ok=True)
 print(name,flush=True)
 subprocess.run([str(out/'omit'),"-test.timeout=20m","-test.run","^Test(CarryAudit|RebuildAudit)$"],cwd=source,check=True,env=dict(os.environ, LSL_RESEARCH_DIR=str(d),LSL_REFERENCE='',LSL_NEW_SEEDS='',LSL_CONFIRM='',LSL_OMIT=name))
 if name=='control':
  for metric in ('carry.json','rebuild.json'):
   assert json.loads((d/metric).read_text())==json.loads((out.parent/'next'/metric).read_text())[:128],"uncut arm drift"

# Recreate the same live starts in the old version, with a single
# mechanism disabled only when the new branch takes over.
for name in ['control',*hooks]:
 d=out/name
 d.mkdir(exist_ok=True)
 print('pairs',name,flush=True)
 subprocess.run([str(out/'omit'),"-test.timeout=20m","-test.run","^TestRebuildForks$"],cwd=source,check=True,env=dict(os.environ,LSL_RESEARCH_DIR=str(d),LSL_REFERENCE='',LSL_NEW_SEEDS='',LSL_PILOT='',LSL_OMIT=name))
 if name=='control':
  assert (d/'forks.json').read_bytes()==(out.parent/'deeper/forks.json').read_bytes(),"paired control drift"
