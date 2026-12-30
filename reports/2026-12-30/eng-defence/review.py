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
prev = out.parent / "eng-carry"
panels = ["panel","validation","width","finish"]
parts = "control exit feet boot delay cover body choice slide race".split()

if len(sys.argv)>1:
    work=Path(sys.argv[1])
    def pack(name,source):
        raw=source.read_bytes()
        (out/(name+".gz")).write_bytes(gzip.compress(raw,compresslevel=6,mtime=0))
    for key in ['carry','defence','pairs','zones','traces']:
        pack(key+'.json',work/'done'/(key+'.json'))
    for key in panels:
        if (work/'panelFinal'/(key+'.jsonl')).exists():
            pack(key+'.jsonl',work/'panelFinal'/(key+'.jsonl'))
    for v in ('18','19'):
        pack('cycles'+v+'.json',work/('cycles'+v)/'cycles.json')
    pack('before.json',work/'pre/defence.json')
    pack('decisions.json',work/'choiceFinal/decisions.json')
    for name,folder in [('fresh18','fresh18'),('fresh19','extraFinal')]:
        for key in ['defence','carry']:
            pack(name+key+'.json',work/folder/(key+'.json'))
    for part in parts:
        pack(part+'.json',work/'cuts19'/part/'carry.json')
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
if (out/'validation.jsonl.gz').exists(): table('panel','suite arm n net18 net19 change low high shots against regain rivalRegainShots fitness',tactics())


sample=[('locked18',get('new',prev),get('before')),('locked19',get('carry'),get('defence'))]
for name in ['fresh18','fresh19']:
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
    for arm in ['push','duel','two','exit','look']:
        data=[r for r in rows if r['Arm']==arm]
        for k in ('Contact','Inside','Slide','Poke','Regain','Lost','Foul','Beat','Out','Clear','Pass','Back','Short','Forward','Shot','Near','Controlled'):
            diffs=defaultdict(list)
            for r in data:
                diffs[r["Game"]].append(r['New'][k]-r['Old'][k])
            yield arm,k,len(data),*(sum(r[key][k] for r in data) for key in ['Old','New']),*ci(st.mean(v) for v in diffs.values())
table('forks','arm metric n pitch18 pitch19 fixtureDelta low high',forks())

def omitted():
    assert get('control')==get('carry')[:128]
    for part in ['old']+parts:
        rows=get('new',prev)[:128] if part=='old' else get(part)
        yield part,len(rows),*total(rows,metrics+['Turnovers'])
table('ablation','omitted n '+' '.join(metrics)+' Turnovers',omitted())

def origin():
    for v,folder in [(18,prev),(19,out)]:
        z=get('zones',folder)
        shots=[s for r in z for s in r['Shots'] or []]
        assert len(shots)==sum(y['Shots'] for y in sample[v-18][1])
        for k in ['all']+sorted({s['Kind'] for s in shots}):
            a=[s for s in shots if k=='all' or s['Kind']==k]
            yield v,k,len(a),sum(s['Distance']<8 for s in a),sum(s['Distance']>=12 for s in a),sum(s['Distance']<8 and s['Age']<=20 for s in a)
table('origin','version origin shots near distance quickNear',origin())
def cycles():
    for version in ('18','19'):
        rows=get('cycles'+version)
        for kind in ('all','keeper','outfield'):
            # X is in the attacking frame of the passer.
            group=[r for r in rows if kind=='all' or r['GK']==(kind=='keeper')]
            flat=[r for r in group if r['Gain']<3]
            yield version,kind,len(group),len(flat),sum(r['X']<64/3 for r in flat),sum(r['Pressure']>0 for r in flat),sum(r['Exit']>0 for r in flat),sum(r['Pressure']==0 and r['Exit']>0 for r in flat),sum(r['Gain']<0 for r in flat)
table('cycles','version group four flat startOwnThird pressed forward unpressedForward backwards',cycles())
def post():
    for v,folder in [(18,prev),(19,out)]:
        z=get('zones',folder)
        t=get('traces',folder)
        # Save marks a physical intervention, Credited marks the ledger.
        assert all(s['Path']!='unknown' and s['Credited']==(s['Goal'] or s['Save'] and s['Path']=='in') for s in t)
        assert sum(s['Credited'] for s in t)==sum(y['On'] for y in sample[v-18][1][:128])
        assert len(t)==sum(y['Shots'] for y in sample[v-18][1][:128])
        yield v,len(t),sum(s['Goal'] for s in t),sum(s['Save'] and s['Credited'] for s in t),sum(s['Save'] and not s['Credited'] for s in t),sum(s['Credited'] for s in t),sum(p['Gain']<3 for r in z for p in r['Pairs'] or []),*total(z,['BlindPass','Instant','Snaps'])
table('keeper','version traced goal save uncredited on flatFour blind instant snaps',post())

print('Rebuilt tables for',len(get('pairs')),'paired states.')

