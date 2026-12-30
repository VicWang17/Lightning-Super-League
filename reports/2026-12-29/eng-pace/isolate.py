"""Remove one decision from an otherwise identical fork. The switches
and direct decision counters exist only in a Go test overlay."""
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
    for old, new in changes:
        assert text.count(old)==1, (filename,old)
        text = text.replace(old,new)
    temporary.write_text(text)
    mapping[str(original)] = str(temporary)

replace("break.go", [
    ("type Transition struct {", """var omitPace string
var calls [5]bool
type Transition struct {"""),
    ("r.Drive = clamp(value, 0, 1)", "r.Drive = clamp(value, 0, 1); calls[0]=true"),
    ("p.Decision = min(p.Decision,", "calls[1]=true; p.Decision = min(p.Decision,"),
])
replace("support_break.go", [
    ("p.RunUntil = m.Tick + 5", "p.RunUntil = m.Tick + 5; calls[2]=true"),
    ("return who, dest", "if who>=0{calls[3]=true}; return who, dest"),
    ("q.Target, q.RunUntil = goal, m.Tick+5", "q.Target, q.RunUntil = goal, m.Tick+5; calls[4]=true"),
])
replace("spacing.go", [
    (fn,'if omitPace!="'+key+'"{'+fn+'}') for fn,key in [
        ("m.driveLane(b.Owner)","carry"),("m.followRun(side)","run"),
        ("m.joinAcross(side, run, anchor, link, limit)","weak")]
])
replace("play.go",[("m.readOutlet(i)",'if omitPace!="read"{m.readOutlet(i)}')])
replace("press.go",[
    ("j, point = m.slipMarker(from, via, p.Target, eta)",'if omitPace!="third"{j, point = m.slipMarker(from, via, p.Target, eta)}'),
    ("if b.Break != nil && (c.Point.X", 'if omitPace!="third" && b.Break != nil && (c.Point.X'),
])
replace("pace_review_test.go",[
    ("type pacePair struct {", """type pacePair struct {
        Calls [5]bool
        Without map[string]pacePlay"""),
    ("f.B = playPace(t, raw, f, Version, false)", """calls=[5]bool{}
        f.B = playPace(t, raw, f, Version, false)
        f.Calls=calls
        f.Without=map[string]pacePlay{}
        for _,key:=range []string{"carry","read","run","third","weak"} {
            omitPace=key
            f.Without[key]=playPace(t,raw,f,Version,false)
        }
        omitPace="" """),
])
overlay = out/'overlay.json'
overlay.write_text(json.dumps({"Replace":mapping}))
subprocess.run(["go","test","-v","-count=1","-overlay",str(overlay),"-run","^TestPacePairs$","./internal/pitch"],
    env=dict(os.environ,LSL_CONFIRM="1",LSL_RESEARCH_DIR=str(out)),cwd=root,check=True)


# Reproduce two clips without any instrumentation. Only the call for
# the additional far-side run is omitted in the control.
target=folder/'spacing.go'
call="m.joinAcross(side, run, anchor, link, limit)"
assert target.read_text().count(call)==1
off=out/'off.go'
off.write_text(target.read_text().replace(call,""))
patch=out/'off.json'
patch.write_text(json.dumps({"Replace":{str(target):str(off)}}))
for name,extra in [('without',['-overlay',str(patch)]),('with',[])]:
    target_dir=out.parent/name
    target_dir.mkdir(exist_ok=True)
    subprocess.run(['go','test','-count=1',*extra,'-run','^TestPaceFocus$','./internal/pitch'],
        cwd=root,env=dict(os.environ,LSL_RESEARCH_DIR=str(target_dir)),check=True)
