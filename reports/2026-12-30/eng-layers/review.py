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
prev = out.parent / "eng-recovery"
panels = ["panel","validation","width","finish"]
parts='closing stride release depth race step screen leg keeper'.split()
if len(sys.argv)>1:
    work=Path(sys.argv[1])
    def pack(name,source):
        (out/(name+".gz")).write_bytes(gzip.compress(source.read_bytes(),compresslevel=6,mtime=0))
    for k,folder in [('chains','next'),('fresh21chains','fresh'),('transitions','next')]:
        pack(k+'.json',work/folder/(k.removeprefix('fresh21')+'.json'))
    for arm in parts:
        pack(arm+'.json',work/'omit'/arm/'duels.json')
    for key in panels:
        pack(key+'.jsonl',work/'panel'/(key+'.jsonl'))
    for key in ['carry','defence','rebuild','layers','zones','traces','duels']:
        pack(key+'.json',work/'next'/(key+'.json'))
    for key in ['carry','defence','rebuild','layers']:
        pack('fresh21'+key+'.json',work/'fresh'/(key+'.json'))
    for key,folder in [('locked','before'),('fresh','prior')]:
        pack(key+'20layers.json',work/folder/'layers.json')
    assert (work/'next/duels.json').read_bytes()==(work/'omit/control/duels.json').read_bytes()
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
if (out/'validation.jsonl.gz').exists(): table('panel','suite arm n net20 net21 change low high shots against regain rivalRegainShots fitness',tactics())


sample=[('locked20',get('carry',prev),get('defence',prev)),('locked21',get('carry'),get('defence'))]
for name in ['fresh20','fresh21']:
    sample.append((name,get(name+'carry',prev if name=='fresh20' else out),get(name+'defence',prev if name=='fresh20' else out)))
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

def origin():
    for v,folder in [(20,prev),(21,out)]:
        z=get('zones',folder)
        shots=[s for r in z for s in r['Shots'] or []]
        assert len(shots)==sum(y['Shots'] for y in sample[v-20][1])
        for k in ['all']+sorted({s['Kind'] for s in shots}):
            a=[s for s in shots if k=='all' or s['Kind']==k]
            yield v,k,len(a),sum(s['Distance']<8 for s in a),sum(s['Distance']>=12 for s in a),sum(s['Distance']<8 and s['Age']<=20 for s in a)
table('origin','version origin shots near distance quickNear',origin())
def post():
    for v,folder in [(20,prev),(21,out)]:
        z=get('zones',folder)
        t=get('traces',folder)
        # Save marks a physical intervention, Credited marks the ledger.
        assert all(s['Path']!='unknown' and s['Credited']==(s['Goal'] or s['Save'] and s['Path']=='in') for s in t)
        assert sum(s['Credited'] for s in t)==sum(y['On'] for y in sample[v-20][1][:128])
        assert len(t)==sum(y['Shots'] for y in sample[v-20][1][:128])
        yield v,len(t),sum(s['Goal'] for s in t),sum(s['Save'] and s['Credited'] for s in t),sum(s['Save'] and not s['Credited'] for s in t),sum(s['Credited'] for s in t),sum(p['Gain']<3 for r in z for p in r['Pairs'] or []),*total(z,['BlindPass','Instant','Snaps'])
table('keeper','version traced goal save uncredited on flatFour blind instant snaps',post())


layerKeys="shot saved screen parry follow quick recoverShot reboundGoal twice recovered direct remote".split()
def layerResults():
    for (name,carry,_),key in zip(sample,('locked20layers','layers','fresh20layers','fresh21layers')):
        data=get(key)
        assert len(carry)==len(data)
        for a,b in zip(carry,data):
            assert (a['Game'],a['Seed'],a['Shots'])==(b['Game'],b['Seed'],b['Totals']['shot'])
        t=sum((Counter(x['Totals']) for x in data),Counter())
        yield name,len(data),*(t[k] for k in layerKeys)
table('layers','sample n '+' '.join(layerKeys),layerResults())
def groups(rows,branch):
    data=defaultdict(list)
    for r in rows:
        v=r[branch].copy()
        v['AnyBlock']=int(bool(v['Block'] or v['Passive']))
        data[r['Phase']].append(((r['Game'],r['Tick']),v))
    return data
pairs=get('duels')
def compare():
    full=groups(pairs,'New')
    for arm in ['previous',*parts]:
        comp=groups(pairs,'Old') if arm=='previous' else groups(get(arm),'New')
        assert full.keys()==comp.keys()
        for ph,rows in full.items():
            rivals=comp[ph]
            assert [i for i,v in rows]==[i for i,v in rivals]
            for key in rows[0][1]:
                a=b=0
                diff=defaultdict(list)
                for ((i,_),x),(_,y) in zip(rows,rivals):
                    a+=x[key]
                    b+=y[key]
                    diff[i].append(x[key]-y[key])
                yield arm,ph,key,len(rows),a,b,len(diff),*ci(st.mean(d) for d in diff.values())
table('effects','comparedWith phase metric starts new compared games changePerGameFraction low high',compare())
print("Matched",len(pairs),"states across",len(parts),"mechanism tests")


def checks():
    keys='total swept keeper sameStep frame reviewed body leg reflex awarded taken'.split()
    for name,tag in [('chains','layers'),('fresh21chains','fresh21layers')]:
        data=get(name)
        matches=get(tag)
        assert len(data)==len(matches)
        for counts,row in zip(data,matches):
            c=Counter(counts)
            assert c['total']==row['Totals'].get('recovered',0)==c['swept']+c['keeper']+c['sameStep']+c['frame']
        sums=sum((Counter(row) for row in data),Counter())
        yield name,len(data),*(sums[k]for k in keys)
table('contact','sample n total swept keeper sameStep frame reviewed body leg reflex awarded taken',checks())

def transitions():
    detail=get('transitions')
    assert len(detail)==len(pairs)
    for r,s in zip(detail,pairs):
        assert all(r[k]==s[k] for k in ['Game','Tick','Phase'])
    for phase in ('pressed','space','loss','poke','parry'):
        sub=[(r,s) for r,s in zip(detail,pairs) if r['Phase']==phase]
        common=[s for r,s in sub if s['New']['Observed'] and s['Old']['Observed']]
        for side in ['Old','New']:
            tracks=[r[side]for r,s in sub]
            assert all(t['KeptBeat']<=t['Beat']<=t['InFront'] for t in tracks)
            yield phase,side,len(sub),*total(tracks,['InFront','Beat','KeptBeat','SentWide','Unsettled']),len(common),*total([s[side] for s in common],['Open','Layer'])
table('transitions','phase version n markerAhead passed held out stillLoose commonControl open layers',transitions())
