"""Run one omission per independent test binary. No switches in the server."""
import json
import os
from pathlib import Path
import subprocess
import sys

root = Path(__file__).resolve().parents[3] / "match-engine"
source = root / "internal/pitch"
out = Path(sys.argv[1]).resolve()
cuts = {
    "none": [("types", "return m.Version == Version }", "return false }")],
    "bob16": [("ball", "if b.Owner == i && b.Z <= Radius+.036", "if false")],
    "push16": [("play", " || m.tryPush(i)", "")],
    "recover": [("recover_loss", "guardLoss() {", "guardLoss() { if m.readsStride() { return }")],
    "noChaser": [("recover_loss","if b.Owner >= 0 || stolen", "if false")],
    "noHelper": [("recover_loss","// Once the pass","if m.readsStride() {return}\n // Once the pass")],
    "pending": [("recover_loss", "if !stolen && !m.justLost(s)", "if stolen || !m.justLost(s)")],
    "prepare": [("stride", "approachPass() {", "approachPass() { if m.readsStride() { return }")],
    "step": [("stride", "return 1 - extent*", "return 1 - 0*extent*"),
             ("play", "foot = p.P.Add(p.carryFoot(focus)).Field(.03)", "")],
    "pace": [("support_space", "if m.readsStride() {", "if false {")],
    "loft": [("pace", "if m.Restart != nil || q.keeper()", "if true || m.Restart != nil || q.keeper()")],
    "stroke": [("first_touch", "if m.readsStride() {", "if false {")],
    "reach": [("encounter", "if m.readsStride() && b.delivery()", "if false && b.delivery()")],
    "gather": [("encounter", "if m.readsStride() {", "if false {")],
}
for name in sys.argv[2:] or cuts:
    folder = out/name
    folder.mkdir(exist_ok=True, parents=True)
    patch = {}
    for part, before, after in cuts[name]:
        original = source/(part+".go")
        edited = folder/original.name
        code = original.read_text()
        assert code.count(before) == (3 if name == "reach" else 1), (name, part, before)
        edited.write_text(code.replace(before, after))
        patch[str(original)] = str(edited)
    cfg = folder/"overlay.json"
    cfg.write_text(json.dumps({"Replace": patch}))
    print(name, flush=True)
    tests = "StrideCensus"
    if name in ("recover", "noChaser", "noHelper"):
        tests += "|StrideCounters"
    if name == "recover":
        tests += "|StrideForks|FinalAudit|SpaceActions"
    subprocess.run(["go", "test", "-count=1", "-timeout=20m", "-overlay", str(cfg),
                    "-run", "^Test("+tests+")$", "./internal/pitch"], cwd=root, check=True,
                   env=dict(os.environ, LSL_CONFIRM="1", LSL_NEW_SEEDS="", LSL_RESEARCH_DIR=str(folder),
                            LSL_REFERENCE="pitch/16" if name.endswith("16") else ""))

