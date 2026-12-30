"""Remove a single decision using Go overlays. No switches in match code."""
import json
import os
from pathlib import Path
import subprocess
import sys

root = Path(__file__).resolve().parents[3] / 'match-engine'
source = root/'internal/pitch'
out = Path(sys.argv[1]).resolve()
edits = {
 'sweep': [('movement','m.defendSpace(p)')],
 'cover': [('spacing','m.trackDelivery(side)')],
 'turn': [('play','m.shapePass('),('reading','m.shapePass(')],
 'face': [('press','m.finalStance(i)')],
 'stride': [('reading','m.readsFinal() && b.Owner == i')],
 'support': [('spacing','m.triangle(')],
 'line': [('delivery','value += m.nextLane(')],
}

for name in sys.argv[2:] or edits:
    folder=out/name
    folder.mkdir(parents=True,exist_ok=True)
    files={}
    for key in name.split('+'):
        for filename,call in edits[key]:
            f=source/(filename+'.go')
            text=files.get(f,f.read_text())
            assert text.count(call)==(2 if key=='support' else 1),call
            if key=='face':
                text=text.replace(call,'m.Ball.Plan!=nil && m.Ball.Plan.Turning')
            elif key in ['turn','stride']:
                text=text.replace(call,'false && '+call)
            else:
                text=''.join(line if call not in line else line.replace(call,'if false { '+call).rstrip()+' }\n' for line in text.splitlines(keepends=True))
            files[f]=text
    test='FinalAudit'
    if os.environ.get('LSL_WIDE')=='1':
        test='PressValidation'
        f=source/'press_review_test.go'
        selector='"even", "high", "tight", "direct", "wide", "vision", "touch"'
        assert f.read_text().count(selector)==1
        files[f]=f.read_text().replace(selector,'"wide"')
    patch=folder/'overlay.json'
    patch.write_text(json.dumps({'Replace':{str(k):str(folder/k.name) for k in files}}))
    for k,v in files.items():
        (folder/k.name).write_text(v)
    print(name,flush=True)
    subprocess.run(['go','test','-overlay',str(patch),'-count=1','-timeout=20m','./internal/pitch','-run','^Test'+test+'$'],
        env=dict(os.environ,LSL_RESEARCH_DIR=str(folder),LSL_REFERENCE=''),cwd=root,check=True)
