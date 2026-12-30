"""Capture pre-compensation direction in an isolated research build.
All unmodified branches must reproduce the original kick traces."""
from pathlib import Path
import os,sys,subprocess,json
root=Path(__file__).resolve().parents[3]/'match-engine'
pitch=root/'internal/pitch'
output=Path(sys.argv[1]).resolve()
output.mkdir(exist_ok=True,parents=True)
overlay={}
def replace(file,old,new):
    src=pitch/file
    dst=output/file
    text=(dst if str(src) in overlay else src).read_text()
    assert text.count(old)==1
    dst.write_text(text.replace(old,new))
    overlay[str(src)]=str(dst)
replace('types.go','type Match struct {','type Match struct {\n probeStraight Vec')
replace('ball.go','dir = bendAim(dir, speed, b.Z, vz, spin, eta)','m.probeStraight=dir.Times(speed)\n dir = bendAim(dir, speed, b.Z, vz, spin, eta)')
file='space_flight_test.go'
replace(file,'import (','import (\n "encoding/json"')
replace(file,'type flightSample struct {','type flightSample struct {\n Flat string')
replace(file,'func observeKicks', '''
func straightTrial(m *Match) string {
    z:=*m
    z.Events=m.Events[max(0,len(m.Events)-32):]
    // Same sampled miss, launch speed and vertical component. Keep
    // every teammate's prior run and the same stream of random numbers.
    z.Ball.V,z.Ball.Spin=m.probeStraight,0
    z.Players[z.Ball.Last].Facing=z.Ball.V.Unit()
    raw,err:=z.Save()
    if err!=nil {panic(err)}
    var fork Match
    if err=json.Unmarshal(raw,&fork);err!=nil {panic(err)}
    for step:=0;step<8*Hz&&fork.Stage!=Finished;step++{
        n:=len(fork.Events)
        fork.TickOnce()
        for _,e:=range fork.Events[n:] {
            switch e.Kind {
            case "goal","post","block","deflection","intercept","receive","header","offside","miscontrol","goal_kick","corner","throw","half","end","tackle":
                return e.Kind
            case "save": return "claim"
            case "shot","chip","pass","cross":return "next"
            }
        }
        if fork.Restart!=nil {return "dead"}
    }
    return "unresolved"
}
func observeKicks''')
replace(file,'Distance: origin.Sub(m.spot(e.Side, Length, Width/2)).Len()}', '''Distance: origin.Sub(m.spot(e.Side, Length, Width/2)).Len()}
        if e.Technique=="bend" {
            if b.Flight!=e.Kind || b.Last!=e.Actor || b.P.Sub(origin).Len()>1e-6 || b.Spin==0 {
                panic("must fork before movement")
            }
            pending.Flat=straightTrial(m)
        }''')
cfg=output/'overlay.json'
cfg.write_text(json.dumps({'Replace':overlay}))
subprocess.run(['go','test','-count=1','-timeout=15m','-overlay',str(cfg),'-run','^TestSpaceFlightLedger$','./internal/pitch'],cwd=root,check=True,env=dict(os.environ,LSL_RESEARCH_DIR=str(output)))

