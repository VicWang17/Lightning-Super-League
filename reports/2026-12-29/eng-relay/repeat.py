"""Replay the long carry from a shared state. Generate the pilot with an
overlay only. The speculative turn had a soft risk even on an invalid lane."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
root = Path(__file__).resolve().parents[3]/'match-engine'
pivot = root/'internal/pitch/pivot.go'
with tempfile.TemporaryDirectory() as tmp:
    folder = Path(tmp)
    code = pivot.read_text()
    start = code.index('// An option that would')
    end = code.index('pressure :=', start)
    pilot = folder/'pivot.go'
    pilot.write_text(code[:start] + """
    if m.closeBlock(p.Side,b.P,delta)>1 || q.Busy>m.Tick+int(dt*Hz) {
        gate=min(gate,0)
    }
    """ + code[end:])
    overlay = folder/'overlay.json'
    overlay.write_text(json.dumps({'Replace':{str(pivot):str(pilot)}}))
    for mode in ['pilot','replay']:
        flags = ['-overlay',str(overlay)] if mode=='pilot' else []
        subprocess.run(['go','test','-count=1','-v',*flags,'-run','^TestRelayLongest$','./internal/pitch'],
            cwd=root, check=True, env=dict(os.environ, LSL_RESEARCH_DIR=tmp, LSL_TURN=mode, LSL_REFERENCE=''))
