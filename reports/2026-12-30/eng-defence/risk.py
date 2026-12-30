"""Local choice experiment. Copy the real kick before simulating either option."""
import json, subprocess, os, sys, csv
from pathlib import Path
source=Path(__file__).resolve().parents[3]/'match-engine/internal/pitch'
out=Path(sys.argv[1]).resolve()
out.mkdir(exist_ok=True,parents=True)
paths={}
def edit(name,changes):
    code=(source/name).read_text()
    for key,added in changes:
        assert code.count(key)==1,key
        code=code.replace(key,key+added)
    (out/name).write_text(code)
    paths[str(source/name)]=str(out/name)
edit('out_ball.go',[
    ('best, who := -1., -1','\nforward, priority := -1, -math.MaxFloat64'),
    ('if score > best {\n\t\t\twho, best = j, score\n\t\t}', '''
        if delta.X*m.SideSign(p.Side)>2 && slot>0 && score>priority {
            forward, priority=j,score
        }'''),
    ('if who >= 0 {','\nif m.Players[who].keeper() && forward>=0 {compareReturns(m,i,who,forward,chase.arrival)}')])
edit('box_replay_test.go',[
    ('m, err := studyMatch(s)','\nif err==nil {liveGames.Store(m,k+1)}'),
    ('defer file.Close()','\ndefer saveChoices(dir)')])
name='return_probe.go'
paths[str(source/name)]=str(out/name)
(out/name).write_text(r'''package pitch
import ("fmt"; "sync"; "os"; "sort"; "strings"; "encoding/json")
var liveGames sync.Map
var recordLock sync.Mutex
var observations []string
func saveChoices(dir string) {
    sort.Strings(observations)
    data:="game,tick,arrival,action,ownFirst,rivalFirst,progress4,lost,stopped,kept4\n"+strings.Join(observations,"\n")+"\n"
    if err:=os.WriteFile(dir+"/risk.csv",[]byte(data),0600);err!=nil{panic(err)}
}
func compareReturns(m *Match,i,g,j int,arrival float64) {
    game,yes:=liveGames.Load(m)
    if !yes || m.PeriodTick>=Half-4*Hz || (m.Stage!=First && m.Stage!=Second) {return}
    fork:=*m
    fork.Events=m.Events[max(0,len(m.Events)-48):]
    raw,err:=fork.Save();if err!=nil{panic(err)}
    side:=m.Players[i].Side
    for a,dst:=range []int{g,j} {
        var z Match
        if err:=json.Unmarshal(raw,&z);err!=nil{panic(err)}
        z.pass(i,dst,false,false)
        own,rival,progress,lost,dead,kept:=0,0,0,0,0,0
        for step:=1;step<=4*Hz;step++{
            z.TickOnce()
            if z.Restart!=nil||z.Stage!=m.Stage {dead=1;break}
            owner:=z.Ball.Owner
            if owner<0{continue}
            if z.Players[owner].Side!=side {lost=1;rival=1-own;break}
            own=1
            if (z.Ball.P.X-m.Ball.P.X)*m.SideSign(side)>4 {progress=1}
            if step==4*Hz {kept=1}
        }
        row:=fmt.Sprintf("%03d,%05d,%.4f,%s,%d,%d,%d,%d,%d,%d",game.(int),m.Tick,arrival,[]string{"keeper","forward"}[a],own,rival,progress,lost,dead,kept)
        recordLock.Lock();observations=append(observations,row);recordLock.Unlock()
    }
}
''')
cfg=out/'config.json'
cfg.write_text(json.dumps(dict(Replace=paths)))
subprocess.run(['go','test','-count=1','-overlay',str(cfg),'-run','^TestBoxReplay$','.'],cwd=source,env=dict(os.environ,LSL_RESEARCH_DIR=str(out),LSL_REFERENCE=''),check=True)
assert (out/'replay.txt').read_bytes()==(out.parent/'done/replay.txt').read_bytes()
data=list(csv.DictReader((out/'risk.csv').open()))
assert data and len(data)%2==0
for a,b in zip(data[::2],data[1::2]):
    assert (a['game'],a['tick'],a['action'])==(b['game'],b['tick'],'forward') and b['action']=='keeper'
print("Matched replay. Paired exits",len(data)//2)
