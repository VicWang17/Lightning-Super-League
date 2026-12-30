"""Rebuild tables from anonymised game-level data. With one argument,
also repack a private output directory from the opted-in Go tests."""
from collections import defaultdict
from pathlib import Path
import csv
import gzip
import json
import math
import statistics as st
import sys

out=Path(__file__).resolve().parent
previous=out.parent/'eng-third'
names=['guard','recover','relay','switch','diagonal','risk','plant','hip']
full='plant+hip+risk+relay+diagonal+switch+guard+recover'

def read(folder,name):
    raw=gzip.decompress((folder/(name+'.gz')).read_bytes())
    return [json.loads(x) for x in raw.splitlines()] if name.endswith('.jsonl') else json.loads(raw)
def get(name):return read(out,name+'.json')
def table(name,keys,rows):
    with (out/(name+'.csv')).open('w',newline='') as f:
        w=csv.writer(f,lineterminator='\n')
        w.writerow(keys.split())
        for r in rows:
            assert len(r)==len(keys.split()),r
            w.writerow([round(x,6) if isinstance(x,float) else x for x in r])
def interval(rows):
    z=list(rows)
    mu=st.mean(z)
    delta=1.96*st.stdev(z)/math.sqrt(len(z))
    return mu,mu-delta,mu+delta

if len(sys.argv)>1:
    src=Path(sys.argv[1])
    def pack(tag,file):
        (out/(tag+'.gz')).write_bytes(gzip.compress((src/file).read_bytes(),compresslevel=6,mtime=0))
    for key,folder in [('main14','main14'),('main15','relay15'),('extra14','fresh14'),('extra15','hold15')]:
        pack(key+'.json',folder+'/live.json')
    for key,folder in [('locked','relay15'),('hold','hold15')]:
        pack(key+'.json',folder+'/pairs.json')
    for key in names+[full]:
        pack(('none' if key==full else key)+'.json','finalparts/'+key+'/live.json')
    for key in ['panel','validation','finish','width']:
        pack(key+'.jsonl','balance15/'+key+'.jsonl')
    pack('zones.json','qa15/zones.json')
    pack('lines.json','qa15/lines.json')
    pack('contests.json','duels/contests.json')
    clips={f.name.split('-')[0]:json.loads(f.read_bytes()) for f in (src/'relay15').glob('*-sample.json')}
    (out/'samples.json').write_text(json.dumps(clips,indent=2)+'\n')
    assert (src/'main14/replay.txt').read_bytes()==(previous/'replay.txt').read_bytes()
    assert (src/'qa15/replay.txt').read_bytes()==(src/'re15/replay.txt').read_bytes()

groups={}
for name in ['main14','main15','extra14','extra15']:
    data=get(name)
    assert len(data)==(512 if name.startswith('main') else 256)
    for width in [2,4]:
        for compact in [0,2]:
            z=[r for r in data if r['Width']==width and r['Compact']==compact]
            assert len(z)==len(data)//4
            groups[name,width,compact]=z
assert groups['main14',4,2]==get('none')
for name in names:groups['without-'+name,4,2]=get(name)
live='Shots Against HighLoss FastAgainst HighShot BadCover CoveredShot Checks Replaced Handed Forward Switched Inside Advanced Alone'.split()
turn='Starts Repeat Cancel Shot Quick Snap Sideways Won Forced'.split()
states='N Received Pressed Through Progress'.split()
def total(q,keys):
    return [sum(r[k] for r in q) for k in keys]
table('matches','sample width compact n '+' '.join(live),
    ((*g,len(z),*total(z,live)) for g,z in groups.items()))
table('turns','sample width compact team n '+' '.join(turn)+' mostInOneCarry',
    ((*g,s,len(z),*total([r['Turns'][s] for r in z],turn),max(r['Turns'][s]['Longest'] for r in z)) for g,z in groups.items() for s in [0,1]))
def switches():
    for key,z in groups.items():
        assert all(sum(x['Received'] for x in r['Options'])==r['Switched'] for r in z)
        assert all(sum(x['Progress'] for x in r['Options'])==r['Advanced'] for r in z)
        for kind in range(4):
            v=total([r['Options'][kind] for r in z],states)
            yield *key,kind%2,kind//2,*v,v[1]/v[0],v[-1]/v[0],v[-1]/v[1]
table('switches','sample width compact time help '+' '.join(states)+' completion progressPerKick progressPerCompletion',switches())

def game_delta():
    def compare(tag,old,new):
        for key in live:
            assert [(r['Seed'],r['Side']) for r in old]==[(r['Seed'],r['Side']) for r in new]
            cluster=defaultdict(list)
            for a,b in zip(old,new):
                cluster[a['Seed']].append(b[key]-a[key])
            yield tag,key,len(cluster),*interval(map(st.mean,cluster.values()))
    for sample in ['main','extra']:
        for c in (0,2):
            for w in (2,4):
                yield from compare(f'{sample}-w{w}-c{c}',groups[sample+'14',w,c],groups[sample+'15',w,c])
            yield from compare(f'{sample}-width4minus2-c{c}',groups[sample+'15',2,c],groups[sample+'15',4,c])
    for tag in names:
        yield from compare('15-minus-without-'+tag,groups['without-'+tag,4,2],groups['main15',4,2])
table('delta','sample metric clusters mean low high',game_delta())

metrics='Cancel Repeat Instant Changed Third Substitute Return Switch Advance Box Lost Shot Near Goal'.split()
def branches():
    for name in ('locked','hold'):
        groups=defaultdict(list)
        data=get(name)
        if name=='locked':
            for sample in json.loads((out/'samples.json').read_text()).values():assert sample in data
        for row in data:
            groups[row['Kind']].append(row)
        for kind,z in groups.items():
            for key in metrics:
                cluster=defaultdict(list)
                for row in z:
                    cluster[row['Seed']].append(int(row['New'][key])-int(row['Old'][key]))
                a,b=(sum(r[v][key] for r in z) for v in ('Old','New'))
                if a+b or key=='Instant':
                    yield name,kind,key,len(z),a,b,len(cluster),*interval(map(st.mean,cluster.values()))
table('pairs','sample kind metric n before after clusters mean low high',branches())

def panel():
    for tag in ['panel','validation','width','finish']:
        def grouped(folder):
            a=defaultdict(dict)
            for r in read(folder,tag+'.jsonl'):a[r['Arm']][r['Pair'],r['Side']]=r
            return a
        u,v=grouped(previous),grouped(out)
        assert v.keys()==u.keys()
        for arm,a in u.items():
            b=v[arm]
            assert len(b)==128 and a.keys()==b.keys()
            def net(r):return r['Goals']-r['Against']
            yield tag,arm,len(b),st.mean(map(net,a.values())),st.mean(map(net,b.values())),*interval(
                st.mean(net(b[p,i])-net(a[p,i]) for i in range(2)) for p in sorted({p for p,i in a})),*(
                    st.mean(r[k] for r in b.values()) for k in ('Shots','Conceded','HighRegain','RivalRegainShots','Fitness'))
table('panel','suite arm n net14 net15 change low high shots against regain rivalRegainShots fitness',panel())

def overview():
    records=get('contests')
    assert len(records)==768
    for v in [14,15]:
        zones=read(previous,'zones14.json') if v==14 else get('zones')
        lines=read(previous,'lines.json') if v==14 else get('lines')
        combat=[r for r in records if r['Version']==v]
        assert len(zones)==len(lines)==len(combat)==384
        for r,z,a in zip(combat,zones,lines):
            assert (r['Game'],r['Seed'])==(z['Game'],z['Repeat'])==(a['Game'],a['Repeat'])
            assert r['Shots']==len(z['Shots'] or [])==sum(a['Shots'])
            assert r['Goals']==z['TotalGoals']==a['Actual']
            assert sum(k['Distance']<8 for k in z['Shots'] or [])==sum(a['Inside'])
        for n in [128,384]:
            q=zones[:n]
            near=[s for r in q for s in r['Shots'] or [] if s['Distance']<8]
            yield v,n,*total(combat[:n],count),len(near),sum(s['Start']<8 for s in near),sum(p['Gain']<3 for r in q for p in r['Pairs'] or []),*total(q,['Snaps','BlindPass','Instant'])
count='Shots Goals Challenges Fouls Tackles PivotAttempts PivotInjuries PivotRed Injuries Yellow Red'.split()
table('overview','version n '+' '.join(count)+' near startNear flat snaps blind instant',overview())


def safety():
    records=get('contests')
    base={ (r['Game'],r['Seed']):r for r in records if r['Version']==14 }
    for k in count+['near','flat']:
        arms=[]
        for v in [14,15]:
            if k in ('near','flat'):
                zones=read(previous,'zones14.json') if v==14 else get('zones')
                arms.append({(r['Game'],r['Repeat']):sum(s['Distance']<8 for s in r['Shots'] or []) if k=='near' else sum(s['Gain']<3 for s in r['Pairs'] or []) for r in zones})
            else:
                arms.append({(r['Game'],r['Seed']):r[k] for r in records if r['Version']==v})
        a,b=arms
        assert a.keys()==b.keys()==base.keys()
        yield k,128,*interval(st.mean(b[g,i]-a[g,i] for i in range(3)) for g in range(1,129))
table('safety','metric fixtures change low high',safety())

def short_passes():
    for v in [14,15]:
        zones = read(previous,'zones14.json') if v==14 else get('zones')
        records = [r for r in get('contests') if r['Version']==v]
        at_feet = []
        for record,zone in zip(records,zones):
            contacts = record['Contacts'] or []
            fast = [c for c in contacts if c['Received']]
            assert (len(contacts),len(fast))==(zone['Adjacent'],zone['AtFeet'])
            at_feet.extend(fast)
        yield (v, *total(zones, 'Ground Adjacent Instant AtFeet TightPairs TightFlat'.split()),
               *total(at_feet, 'Return PlayedBack AfterTurn Turning UnderPressure'.split()),
               sum(c['Exits']>0 for c in at_feet))
table('short','version ground adjacent instant atFeet rapidChains lowGainRapidChains returnPass playedBack afterTurn turning pressured otherExit',short_passes())

# Within each mirror pair, compare per-kick continuation rates. No assignment
# to a passing situation is random. This measures association only.
def contexts():
    for sample in ['main15','extra15']:
        z = groups[sample,4,2]
        by_seed = defaultdict(list)
        for r in z:
            by_seed[r['Seed']].append(r['Options'])
        for high,low in [(2,0),(3,1),(1,0),(3,2),(3,0)]:
            diffs = []
            for rows in by_seed.values():
                def rate(index):
                    n = sum(r[index]['N'] for r in rows)
                    if n:
                        return sum(r[index]['Progress'] for r in rows)/n
                a,b = rate(high),rate(low)
                if a is not None and b is not None:
                    diffs.append(a-b)
            yield sample,high,low,len(diffs),*interval(diffs)
table('conditions','sample situation reference clusters change low high',contexts())
