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
 "exit":("play","m.readsContest() && m.backLineExit(i)"),
 "feet":("play","m.readsContest() && !p.keeper()"),
 "boot":("encounter","i == b.Scramble.Victim"),
 "delay":("cover_run","m.holdTwo(s, r, at)"),
 "cover":("movement","m.readsContest() && m.Tick%4 == 0"),
 "body":("movement","m.readsContest() && pass == 0"),
 "choice":("reading","stride && m.readsContest()"),
 "slide":("intervention","if slide {"),
 "race":("ball","m.contestPush(t)"),
}
edits={}
out.mkdir(exist_ok=True,parents=True)
for name,(file,term) in hooks.items():
 path=source/(file+".go")
 new=out/path.name
 code=new.read_text() if str(path) in edits else path.read_text()
 assert term in code,term
 repl='omitArm!="'+name+'" && '+term
 if name=="slide":
  repl='if slide { if omitArm=="slide"{continue};'
 code=code.replace(term,repl,1 if name=="slide" else -1)
 new.write_text(code)
 edits[str(path)]=str(new)
test=out/'types.go'
test.write_text((source/'types.go').read_text().replace('package pitch','package pitch\nimport "os"',1)+'\nvar omitArm=os.Getenv("LSL_OMIT")\n')
edits[str(source/'types.go')]=str(test)
cfg=out/"overlay.json"
cfg.write_text(json.dumps(dict(Replace=edits)))
subprocess.run(["go","test","-c","-overlay",str(cfg),"-o",str(out/'omit'),"."],cwd=source,check=True)
for name in ['control',*hooks]:
 d=out/name
 d.mkdir(exist_ok=True)
 print(name,flush=True)
 subprocess.run([str(out/'omit'),"-test.timeout=20m","-test.run","^TestCarryAudit$"],cwd=source,check=True,env=dict(os.environ, LSL_RESEARCH_DIR=str(d),LSL_REFERENCE='',LSL_NEW_SEEDS='',LSL_CONFIRM='',LSL_OMIT=name))
 if name=='control':
  assert json.loads((d/'carry.json').read_text())==json.loads((out.parent/'done'/'carry.json').read_text())[:128],"uncut arm drift"
