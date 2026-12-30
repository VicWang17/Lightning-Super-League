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
 "closing":[("layers","if m.Ball.Z <= .47 && chase.Size2()", "if ON && m.Ball.Z <= .47 && chase.Size2()")],
 "stride":[("layers","turnOut(i int, base float64) float64 {","turnOut(i int, base float64) float64 { if !ON { return base };")],
 "release":[("layers","breakFirstLine(i int) bool {","breakFirstLine(i int) bool { if !ON {return false};")],
 "depth":[("layers","behindPress() {","behindPress() { if !ON {return};")],
 "race":[("layers","boxRace(s int) {","boxRace(s int) { if !ON {m.raceForLoose(s);return};")],
 "step":[("layers","stepAcross() {","stepAcross() { if !ON {return};")],
 "screen":[("layers","shieldLanes(s, first int, at Vec) {","shieldLanes(s, first int, at Vec) { if !ON {return};")],
 "leg":[("encounter","if !p.keeper() {\n\t\t\treturn m.legBlock","if ON && !p.keeper() {\n\t\t\treturn m.legBlock"),("encounter","if m.resetting(p)","if p.keeper() && m.resetting(p)"),("ball",'m.layers() && t.kind == "stretch"','ON && m.layers() && t.kind == "stretch"')],
 "keeper":[("second_save","return g.Busy >","return ON && g.Busy >")],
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
# Recreate the same live starts in the old version, with a single
# mechanism disabled only when the new branch takes over.
for name in (['control','closing'] if '--closing' in sys.argv else ['control',*hooks]):
 d=out/name
 d.mkdir(exist_ok=True)
 print('pairs',name,flush=True)
 subprocess.run([str(out/'omit'),"-test.timeout=20m","-test.run","^TestLayerForks$"],cwd=source,check=True,env=dict(os.environ,LSL_RESEARCH_DIR=str(d),LSL_REFERENCE='',LSL_NEW_SEEDS='',LSL_PILOT='',LSL_OMIT=name))
 if name=='control':
  assert (d/'duels.json').read_bytes()==(out.parent/'next/duels.json').read_bytes(),"paired control drift"
