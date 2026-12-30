"""Rebuild from local compressed observations or refresh from an isolation run."""
from pathlib import Path
from collections import Counter, defaultdict
import csv
import gzip
import json
import math
import statistics as st
import sys

out = Path(__file__).resolve().parent
prev = out.parent / "eng-defence"
panels = ["panel","validation","width","finish"]
parts = "control ref leg boot loose shape second".split()
details = "roll support sprint onset neutral".split()
if len(sys.argv)>1:
    work=Path(sys.argv[1])
    def pack(name,source):
        raw=source.read_bytes()
        (out/(name+".gz")).write_bytes(gzip.compress(raw,compresslevel=6,mtime=0))
    for key in ['carry','defence','rebuild','zones','traces']:
        pack(key+'.json',work/'next'/(key+'.json'))
    for arm in details:
        pack(arm+'forks.json',work/'detail'/arm/'forks.json')
    for key in panels:
        if (work/'panel'/(key+'.jsonl')).exists():
            pack(key+'.jsonl',work/'panel'/(key+'.jsonl'))
    pack('before.json',work/'before/rebuild.json')
    pack('pairs.json',work/'deeper/forks.json')
    for name,folder in [('fresh19','prior'),('fresh20','holdout')]:
        for key in ['defence','carry','rebuild']:
            pack(name+key+'.json',work/folder/(key+'.json'))
    for part in parts:
        if part!='control':
            pack(part+'forks.json',work/'omit'/part/'forks.json')
        for k in ('carry','rebuild'):
            pack(part+k+'.json',work/'omit'/part/(k+'.json'))
def get(name,folder=out):
    raw=gzip.decompress((folder/(name+'.json.gz')).read_bytes())
    return json.loads(raw)

def table(filename,header,rows):
    with (out/(filename+'.csv')).open('w',newline='') as f:
        writer=csv.writer(f,lineterminator='\n')
        writer.writerow(header.split())
        for row in rows:
            assert len(row)==len(header.split()),row
            writer.writerow([round(x,6) if isinstance(x,float) else x for x in row])

def ci(obs):
    obs=list(obs)
    mean=st.mean(obs)
    spread=1.96*st.stdev(obs)/math.sqrt(len(obs))
    return mean,mean-spread,mean+spread

def total(rows,keys):
    return [sum(r[k] for r in rows) for k in keys]

def tactics():
    for test in panels:
        def load(folder):
            d=defaultdict(dict)
            for line in gzip.decompress((folder/(test+'.jsonl.gz')).read_bytes()).splitlines():
                r=json.loads(line)
                d[r['Arm']][r['Pair'],r['Side']]=r
            return d
        old,new=load(prev),load(out)
        assert old.keys()==new.keys()
        def net(r):return r['Goals']-r['Against']
        for arm,x in old.items():
            y=new[arm]
            assert x.keys()==y.keys() and len(y)==128
            yield test,arm,len(y),st.mean(map(net,x.values())),st.mean(map(net,y.values())),*ci(st.mean(net(y[p,i])-net(x[p,i]) for i in (0,1)) for p in sorted({p for p,i in x})),*(st.mean(r[k] for r in y.values()) for k in ('Shots','Conceded','HighRegain','RivalRegainShots','Fitness'))
if (out/'validation.jsonl.gz').exists(): table('panel','suite arm n net19 net20 change low high shots against regain rivalRegainShots fitness',tactics())


sample=[('locked19',get('carry',prev),get('defence',prev)),('locked20',get('carry'),get('defence'))]
for name in ['fresh19','fresh20']:
    sample.append((name,get(name+'carry'),get(name+'defence')))
metrics='Push Self Other Unresolved Past Pass Won Shots Near Mid Far MidGoals FarGoals On Goals Fouls Red Injuries'.split()
keys='attempts won stand slide clean standPoke slidePoke slideFoul poke regain survived teamWins deadPoke pushPoke pushWon rebound runnerControl mateControl pushLost pushDead finalPass instant clear'.split()
def summary():
    for tag,c,d in sample:
        assert len(c)==len(d)
        for x,y in zip(c,d):
            assert (x['Game'],x['Seed'])==(y['Game'],y['Seed'])
            q=Counter(y['Count'])
            assert q['won']==x['Turnovers']
            assert q['regain']==q['wonPoke'] and q['poke']==q['regain']+q['survived']+q['deadPoke']
            assert q['push']==x['Push']==q['runnerControl']+q['mateControl']+q['pushLost']+q['pushDead']
        counts=sum((Counter(y['Count']) for y in d), Counter())
        yield tag,len(c),*total(c,metrics),*(counts[k] for k in keys)
table('overall','sample n '+' '.join(metrics+keys),summary())

def changes():
    for pos in [0,2]:
        a,b=sample[pos][1],sample[pos+1][1]
        for key in ('Shots','Near','Goals','Push','Fouls','Turnovers'):
            # Cluster by the original fixture (three seeds) or by
            # the mirrored pair and setup (held-out observations).
            delta=defaultdict(list)
            for i,(x,y) in enumerate(zip(a,b)):
                delta[i//2 if pos else x['Game']].append(y[key]-x[key])
            yield sample[pos][0][:-2],key,len(delta),*ci(st.mean(v) for v in delta.values())
table('changes','sample metric clusters change low high',changes())

def exits():
    for tag,_,d in sample:
        counts=sum((Counter(y['Count']) for y in d), Counter())
        for k in ['wide','keeper','back','short','forward']:
            yield tag,k,*(counts[k+suffix] for suffix in ['','Complete','Keep','Lose','Danger','Out','Concede'])
table('exits','sample route kicks completed firstOwn firstRival firstRivalInThird deadFirst opponentShots4s',exits())

def forks():
    rows=get('pairs')
    for arm in ['prebuild','build','loose','foot','collected','crowded']:
        data=[r for r in rows if r['Phase']==arm]
        assert all(x['Old'].keys()==x['New'].keys() for x in data)
        for k in data[0]['Old']:
            diffs=defaultdict(list)
            for r in data:
                diffs[r["Game"]].append(r['New'][k]-r['Old'][k])
            yield arm,k,len(data),*(sum(r[key][k] for r in data) for key in ['Old','New']),*ci(st.mean(v) for v in diffs.values())
table('forks','arm metric n pitch19 pitch20 fixtureDelta low high',forks())

counters="attempt repeat1 repeat2 poke controlled dead victim long ticks lost1 repoke at1 double1 open1 scrambleShot recv fromGK keeperThird third thirdForward return1 ricochet foul foul_charge foul_trip foul_second penalty".split()
def observations(rows,c):
    for x,y in zip(rows,c,strict=True):
        assert x['Game']==y['Game'] and x['Seed']==y['Seed']
        t=Counter(x['Totals'])
        assert t['poke']==t['controlled']+t['dead']
        assert t['foul']==y['Fouls']
    t=sum((Counter(x['Totals']) for x in rows),Counter())
    return [t[k] for k in counters]+[t['ticks']/20/t['controlled'],t['open1']/t['at1'],t['lost1']/t['controlled'],t['repeat1']/t['attempt'],t['third']/t['recv']]
names=' '.join(counters)+' seconds openFraction lostFraction repeatFraction thirdFraction'
cohorts=[get(x) for x in ('before','rebuild','fresh19rebuild','fresh20rebuild')]
table('recovery','sample n '+names,((tag,len(c),*observations(a,c)) for (tag,c,_),a in zip(sample,cohorts)))
def omitted():
    assert get('controlcarry')==get('carry')[:128]
    assert get('controlrebuild')==get('rebuild')[:128]
    for part in ['old']+parts:
        rows=get('carry',prev)[:128] if part=='old' else get(part+'carry')
        audit=get('before')[:128] if part=='old' else get(part+'rebuild')
        yield part,len(rows),*total(rows,metrics+['Turnovers']),*observations(audit,rows)
table('ablation','omitted n '+' '.join(metrics)+' Turnovers '+names,omitted())

def rates():
    # Cluster-robust linearized SE on differences of pooled ratios.
    for j in (0,2):
        for field,base,scale in [('ticks','controlled',.05),('repeat1','attempt',1),('repoke','controlled',1),('lost1','controlled',1),('open1','at1',1),('third','recv',1),('return1','recv',1),('scrambleShot','controlled',1),('victim','controlled',1)]:
            ratios=[]
            residuals=[]
            for cohort in cohorts[j:j+2]:
                by=defaultdict(Counter)
                for i,r in enumerate(cohort):
                    by[i//2 if j else r['Game']].update(r['Totals'])
                n=sum(x[base] for x in by.values())
                ratio=sum(x[field] for x in by.values())/n
                ratios.append(ratio*scale)
                residuals.append({k:(x[field]-ratio*x[base])*scale*len(by)/n for k,x in by.items()})
            a,b=residuals
            assert a.keys()==b.keys()
            diff=ratios[1]-ratios[0]
            _,lo,hi=ci(b[k]-a[k] for k in a)
            yield sample[j][0][:-2],field,base,len(a),*ratios,diff,diff+lo,diff+hi
table("rates","sample outcome denominator clusters pitch19 pitch20 delta low high",rates())
def effects():
    control=get('pairs')
    metrics={'prebuild':'FirstHeld LinkHeld LinkGain BackHeld Stable Lost',
             'build':'Stable ThirdKept Return Progress Lost',
             'loose':'Control Victim Mate PokeSide Shot Near VictimShot PokeShot MateShot RegainDanger DangerShot Lost',
             'crowded':'Observed Open Double Stable Lost Shot Near',
             'foot':'Poke Foul Lost Shot'}
    for arm in parts[1:]+details:
        altered=get(arm+'forks')
        data=defaultdict(list)
        for x,y in zip(control,altered,strict=True):
            assert all(x[k]==y[k] for k in ('Game','Tick','Phase','Old'))
            data[x['Phase']].append((x,y))
        for phase,keys in metrics.items():
            for k in keys.split():
                dl=defaultdict(list)
                a=b=0
                for x,y in data[phase]:
                    i,j=x['New'][k],y['New'][k]
                    dl[x['Game']].append(i-j)
                    a+=i
                    b+=j
                yield arm,phase,k,len(data[phase]),a,b,*ci(st.mean(v) for v in dl.values())
table('effects','omitted phase metric n full omittedResult fixtureDelta low high',effects())

def origin():
    for v,folder in [(19,prev),(20,out)]:
        z=get('zones',folder)
        shots=[s for r in z for s in r['Shots'] or []]
        assert len(shots)==sum(y['Shots'] for y in sample[v-19][1])
        for k in ['all']+sorted({s['Kind'] for s in shots}):
            a=[s for s in shots if k=='all' or s['Kind']==k]
            yield v,k,len(a),sum(s['Distance']<8 for s in a),sum(s['Distance']>=12 for s in a),sum(s['Distance']<8 and s['Age']<=20 for s in a)
table('origin','version origin shots near distance quickNear',origin())
def post():
    for v,folder in [(19,prev),(20,out)]:
        z=get('zones',folder)
        t=get('traces',folder)
        # Save marks a physical intervention, Credited marks the ledger.
        assert all(s['Path']!='unknown' and s['Credited']==(s['Goal'] or s['Save'] and s['Path']=='in') for s in t)
        assert sum(s['Credited'] for s in t)==sum(y['On'] for y in sample[v-19][1][:128])
        assert len(t)==sum(y['Shots'] for y in sample[v-19][1][:128])
        yield v,len(t),sum(s['Goal'] for s in t),sum(s['Save'] and s['Credited'] for s in t),sum(s['Save'] and not s['Credited'] for s in t),sum(s['Credited'] for s in t),sum(p['Gain']<3 for r in z for p in r['Pairs'] or []),*total(z,['BlindPass','Instant','Snaps'])
table('keeper','version traced goal save uncredited on flatFour blind instant snaps',post())

print('Rebuilt tables for',len(get('pairs')),'paired states.')

