"""Run counterfactuals in temporary Go compiler overlays, never editing live source."""
from pathlib import Path
import subprocess,sys,os,json
root=Path(sys.argv[1]).resolve()
out=Path(sys.argv[2]).resolve()
changes={
    "no_edge":[("reading.go","if m.attacksBox() {\n\t\t// One exposed","if false {\n\t\t// One exposed")],
    "no_early":[("reading.go","close := m.attacksBox() &&","close := false &&")],
    "random_side":[("ball.go","side = m.aimSide(p, b.P, side)","// leave the side up to the default draw")],
    "no_first":[("first_touch.go","&& m.firstShot(","&& false && m.firstShot(")],
}
if len(sys.argv)>3 and sys.argv[3]=="new":
    changes={
        "old_kick":[("ball.go","if m.liveShots() {","if false {"),("second_ball.go","if m.liveShots() {","if false {")],
        "old_decision":[
            ("reading.go","if !m.liveShots() {","if true {"),
            ("reading.go","if m.liveShots() {\n\t\tplan :=","if false {\n\t\tplan :="),
            ("reading.go","if m.liveShots() {\n\t\tmaxRange","if false {\n\t\tmaxRange"),
            ("play.go","if !m.liveShots() && !p.keeper()","if !p.keeper()"),
            ("finishing.go","if m.liveShots() {","if false {")],
        "old_guard":[("movement.go","if b.Owner >= 0 || b.Flight == \"pass\" || b.Flight == \"cross\" || b.Flight == \"chip\" || b.Gather != nil {","if false {")],

    }
for key,replacements in changes.items():
    d=out/key
    d.mkdir(parents=True,exist_ok=True)
    overlay={}
    for file,old,new in replacements:
        p=root/"internal/pitch"/file
        source=(d/file).read_text() if str(p) in overlay else p.read_text()
        assert source.count(old)==1,(key,file,old)
        (d/file).write_text(source.replace(old,new))
        overlay[str(p)]=str(d/file)
    (d/"overlay.json").write_text(json.dumps({"Replace":overlay}))
    env=dict(os.environ,LSL_RESEARCH_DIR=str(d),LSL_REFERENCE="pitch/9" if len(sys.argv)>3 else "pitch/8")
    subprocess.run(["go","test","-count=1","-overlay="+str(d/"overlay.json"),"-run","^Test(BoxAudit|KeeperAudit)$","./internal/pitch"],cwd=root,check=True,env=env)
    games=json.loads((d/"box.json").read_text())
    print(key,{k:sum(row[k] for row in games) for k in ("Shots","Goals","OnTarget","FirstTime")},flush=True)
