"""Leave one decision out in a test build only. No runtime gameplay switches."""
import json
import os
from pathlib import Path
import subprocess
import sys

engine = Path(__file__).resolve().parents[3] / "match-engine"
out = Path(sys.argv[1]).resolve()
version = sys.argv[2]
groups = {
    "throw": ("movement", "m.defendThrow()", ""),
    "pressRun": ("cover", "m.pressRun(s, first, second, look, depth, &weight)", ""),
    "handover": ("cover", "m.handover(s, man, mark, look, weight, used, up)", "-1"),
    "inside": ("cover", "m.recoverInside(s, i, look, depth)", ""),
    "flight": ("spacing", "m.recoverFlight(side, i)", ""),
    "carry": ("transition", "return -clamp(space/.62, 0, 1)", "return 0*clamp(space/.62, 0, 1)"),
    "wave": ("spacing", "m.secondWave(side, run, anchor, limit)", ""),
    "strain": ("effort", "m.Players[i].exert(before[i])", "_ = before[i]"),
    "carryRun": ("effort", "if i == b.Intended",
                 "if b.Last>=0 && b.Intended>=0 && b.Owner<0 && m.Players[b.Last].Side==p.Side && p.RunUntil>b.Launched && m.Tick-b.Launched<=Hz && p.V.X*m.SideSign(p.Side)>1 { return speed }; if i == b.Intended"),
    "shiftAttack": ("effort", "if i == b.Intended", "if b.Last>=0 && m.Players[b.Last].Side==p.Side { return speed }; if i == b.Intended"),
    "shiftDefend": ("effort", "if i == b.Intended", "if b.Last>=0 && m.Players[b.Last].Side!=p.Side { return speed }; if i == b.Intended"),
    "shiftRestart": ("effort", "if r.Taker == i", "if r!=nil {return speed}; if r.Taker == i"),
    "shift": ("movement", "speed = m.shiftSpeed(p, i, d, speed)", ""),
    "draw": ("intent", "m.drawPress(i, at, pressure)", ""),
    "hold": ("spacing", "m.invitePress(b.Owner)", ""),
    "offer": ("spacing", "!m.checkShoulder(side, b.Last, b.Intended)", "true"),
    "relay": ("play", "m.quickRelay(i)", "false"),
    "exit": ("delivery", "m.beyondPress(p, q, from, route, w)", "0"),
    "shirt": ("press", "m.sameShirt(p, q, from, d)", "0."),
}
for name in sys.argv[3:]:
    file, old, new = groups[name]
    d = out / name
    d.mkdir(parents=True, exist_ok=True)
    src = engine / "internal/pitch" / (file + ".go")
    code = src.read_text()
    assert code.count(old) == 1, name
    shadow = d / src.name
    shadow.write_text(code.replace(old, new))
    overlay = d / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(src): str(shadow)}}))
    env = dict(os.environ, LSL_RESEARCH_DIR=str(d), LSL_CONFIRM="1", LSL_REFERENCE=version)
    subprocess.run(["go","test","-count=1","-overlay",str(overlay),"-run","^TestLineAudit$","./internal/pitch"],
                   env=env, cwd=engine, check=True)
    print(name, flush=True)
