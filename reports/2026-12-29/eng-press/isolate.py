"""One missing read per build. Never add switches to a running game."""
from pathlib import Path
import json, os, subprocess, sys

engine = Path(__file__).resolve().parents[3] / "match-engine"
out = Path(sys.argv[1]).resolve()
groups = {
 "draw": ("intent", "m.drawPress(i, at, pressure)", ""),
 "invite": ("spacing", "m.invitePress(b.Owner)", ""),
 "turn": ("press", "m.readTurn(c.Via)", "false"),
 "third": ("spacing", "!m.checkShoulder(side, b.Last, b.Intended)", "true"),
 "relay": ("play", "m.quickRelay(i)", "false"),
 "slide": ("press", "cover.arrival - take - turn - run - adjust", "flatArrival(m, s, exit, cover) - take - turn - run - adjust"),
}
for name, (file, old, new) in groups.items():
    d = out / name
    d.mkdir(parents=True, exist_ok=True)
    source = engine / "internal/pitch" / (file + ".go")
    shadow = d / source.name
    code = source.read_text()
    assert code.count(old) == 1, name
    code = code.replace(old,new)
    if name == "slide":
        code += """
// Same defensive position and readiness. Ignore only side-to-side
// momentum for the selected cover player in this estimate.
func flatArrival(m *Match,s int, at Vec, c chase) float64 {
    if c.first<0{return c.arrival}
    r:=m.Players[c.first]
    r.V.Y=0
    return r.arrivalAt(at,.89,m.Tick)
}
"""
    shadow.write_text(code)
    overlay = d / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(source): str(shadow)}}))
    env = dict(os.environ, LSL_RESEARCH_DIR=str(d))
    subprocess.run(["go", "test", "-count=1", "-overlay", str(overlay),
                    "-run", "^TestPressForks$", "./internal/pitch"],
                   env=env, cwd=engine, check=True)
    print(name, flush=True)
