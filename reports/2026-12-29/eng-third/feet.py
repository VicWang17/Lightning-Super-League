"""Test two constraints on receiving space with the same ground-pass physics."""
import json
from pathlib import Path
import os
import subprocess
import sys

root = Path(__file__).resolve().parents[3] / 'match-engine'
source = root/'internal/pitch'
out = Path(sys.argv[1]).resolve()
out.mkdir(parents=True,exist_ok=True)
old=source/'final_attack.go'
text=old.read_text()
files={}
def save(name,body):
    target=out/name
    target.write_text(body)
    subprocess.run(['gofmt','-w',str(target)],check=True)
    files[str(source/name)]=str(target)

spacing=(source/'spacing.go').read_text()
needle='v -= m.firstContactCost(p, q, d)'
assert text.count(needle)==1
if 'clip' in sys.argv:
    text=text.replace(needle,'if m.Tick>20246 { '+needle+' }')
elif 'pass' not in sys.argv:
    text=text.replace(needle,'')
if 'run' in sys.argv:
    needle='m.triangle(side, b.Owner, m.sourceOfTouch(b.Owner), anchor, b.P, 0)'
    assert needle in spacing
    spacing=spacing.replace(needle,needle+'\nm.clearFeet(owner)')
    text+="""
// Bend the off-ball run to one shoulder as paths converge. Same speed,
// acceleration and physical contacts as before. Leave diverging runs alone.
func (m *Match) clearFeet(owner *Player){
    if owner.keeper(){return}
    const h=.45
    path:=m.nextStride(owner,h).Sub(m.Ball.P).Times(1/h)
    for k,i:=range m.Teams[owner.Side].Slots {
        if k==0 || i<0 || i==m.Ball.Owner {continue}
        q:=&m.Players[i]
        gap:=q.P.Sub(owner.P)
        if gap.Size2()>25 || q.Busy>m.Tick{continue}
        wish:=q.Target.Sub(q.P)
        v:=q.V.Add(wish.Unit().Times(min(wish.Len()/h,q.top())).Sub(q.V).Limit(q.acceleration()*h*.5))
        rel:=path.Sub(v)
        if gap.Dot(rel)<=0{continue}
        t:=min(h,gap.Dot(rel)/max(.01,rel.Size2()))
        miss:=gap.Sub(rel.Times(t))
        space:=1.3+.3*(q.Touch+owner.Touch)
        if miss.Size2()>=space*space {continue}
        normal:=Vec{-rel.Y,rel.X}.Unit()
        bend:=math.Copysign(1,normal.Dot(gap))
        if math.Abs(normal.Dot(gap))<.08 {bend=math.Copysign(1,normal.Dot(q.V))}
        offset:=normal.Times(bend*(space-miss.Len()))
        q.Target=q.P.Add(wish.Limit(max(1.2,q.top()*h))).Add(offset.Times(1.5)).Field(.4)
    }
}
"""
save('spacing.go',spacing)
save('final_attack.go',text)
patch=out/'overlay.json'
patch.write_text(json.dumps({'Replace':files}))
subprocess.run(['go','test','-overlay',str(patch),'-count=1','-timeout=20m','./internal/pitch','-run','^TestFinalMovie$' if 'clip' in sys.argv else '^TestFinalAudit$'],
    env=dict(os.environ,LSL_RESEARCH_DIR=str(out),LSL_REFERENCE='',LSL_MOVIE='16,20246,237',LSL_CONFIRM='1'),cwd=root,check=True)
