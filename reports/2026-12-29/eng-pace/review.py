"""Recompute the tables from anonymous matches. With an argument,
repack a private test directory. Do not include source specifications."""
import csv
import gzip
import json
import math
from pathlib import Path
import statistics as st
import sys
from collections import defaultdict

out = Path(__file__).resolve().parent
prev = out.parent / 'eng-line'
def read(name,folder=out):
    return json.loads(gzip.decompress((folder/(name+'.json.gz')).read_bytes()))

if len(sys.argv)>1:
    root = Path(sys.argv[1])
    def pack(name,raw):
        (out/(name+'.gz')).write_bytes(gzip.compress(raw,mtime=0))
    for name,file in dict(live12='real/live12',live13='real/live13',hold='hold/pairs',
                          locked='locked/lines',work='work/work').items():
        pack(name+'.json',(root/(file+'.json')).read_bytes())
    for name in ('panel','finish','validation','width'):
        pack(name+'.jsonl',(root/'panel'/(name+'.jsonl')).read_bytes())
    iso=json.loads((root/'iso/pairs.json').read_bytes())
    main=json.loads((root/'pairs/pairs.json').read_bytes())
    assert [{k:v for k,v in r.items() if k not in ('Calls','Without')} for r in iso]==main
    for name,tick in [('join',13571),('exposed',53991)]:
        r,=[q for q in iso if q['Tick']==tick and q['Seed']==(987801 if name=='join' else 987782)]
        for folder,play in [('with',r['B']),('without',r['Without']['weak'])]:
            assert json.loads((root/folder/(name+'-result.json')).read_bytes())==play
    pack('pairs.json',(root/'iso/pairs.json').read_bytes())

def group(rows,key):
    a=defaultdict(list)
    for r in rows:
        a[r[key]].append(r)
    return a

def table(name,fields,rows):
    with (out/(name+'.csv')).open('w',newline='') as f:
        w=csv.writer(f,lineterminator='\n')
        w.writerow(fields.split())
        for r in rows:
            assert len(r)==len(fields.split())
            w.writerow([round(v,5) if isinstance(v,float) else v for v in r])

def ci(a):
    d=1.96*st.stdev(a)/math.sqrt(len(a))
    return st.mean(a),st.mean(a)-d,st.mean(a)+d

sets={'paired':read('pairs'),'hold':read('hold')}
assert len(sets['paired'])==4832 and len(sets['hold'])==4768
assert set(group(sets['paired'],'Seed')).isdisjoint(group(sets['hold'],'Seed'))
actions=('carry','read','run','third','weak')
def branch(r,v):
    return r[v] if v in ('A','B') else r['Without'][v]

def split():
    for name,obs in sets.items():
        for arm,rows in [('all',obs),*group(obs,'Group').items()]:
            for v in ('A','B',*actions) if name=='paired' else ('A','B'):
                yield name,arm,rows,v

def paired():
    for name,arm,rows,v in split():
        z=[branch(r,v) for r in rows]
        def total(k):
            return sum(r[k] for r in z)
        used=sum(r['Calls'][actions.index(v)] for r in rows) if v in actions else ''
        yield (name,arm,v,len(z),used,*(total(k) for k in keys.split()),
               total('OpenMetres')/total('OpenTime'),100*total('Kept')/total('Runs'),
               *(total(k)/len(z) for k in ('Effort','Best','First3')))
keys='Over Third Area Shot Lost Offside Passes Hurried Tight ThirdMan ThirdClean Runs Kept FarTouch FarRuns Checked Seen'
table('paired','sample arm variant n active '+keys+' openSpeed runPct fastMetres maxGain gain3',paired())

def differences():
    # Each seed includes both orientations and all associated windows.
    for name,arm,rows,v in split():
        if v=='B':
            continue
        grouped=group(rows,'Seed')
        for k in ('Third','Area','Shot','Lost','Offside','First3','Best','ThirdClean','FarTouch','FarRuns','Effort'):
            d=[st.mean(r['B'][k]-branch(r,v)[k] for r in g) for g in grouped.values()]
            yield name,arm,'B-'+v,k,len(d),*ci(d)
table('changes','sample arm difference metric seeds mean low high',differences())

def live():
    for v in ('12','13'):
        rows=read('live'+v)
        for k in [0,*range(1,129)]:
            z=[r for r in rows if k==0 or r['Game']==k]
            def total(key):
                return sum(r[key] for r in z)
            yield (v,k,len(z),*(sum(bool(r[key]) for r in z) for key in ('Third','Box','Shot','Across')),
                   *(total(key) for key in ('Passes','Pressed','Busy','Missed','Open','Seconds')),
                   total('Open')/total('Seconds') if total('Seconds') else '')
table('live','v fixture windows third box shot switch passes pressured marked heavy openDistance openTime pace',live())

def panel():
    for name in ('panel','finish','width','validation'):
        def load(folder):
            raw=gzip.decompress((folder/(name+'.jsonl.gz')).read_bytes())
            return group(list(map(json.loads,raw.splitlines())),'Arm')
        a,b=load(prev),load(out)
        assert a.keys()==b.keys()
        for arm in a:
            def scores(z):
                return {(r['Pair'],r['Side']):r['Goals']-r['Against'] for r in z}
            x,y=scores(a[arm]),scores(b[arm])
            assert len(x)==len(y)==128 and x.keys()==y.keys()
            delta=[st.mean(y[k,s]-x[k,s] for s in (0,1)) for k in sorted(set(k for k,s in x))]
            yield (name,arm,len(x),st.mean(x.values()),st.mean(y.values()),*ci(delta),
                   *(st.mean(r[k] for r in b[arm]) for k in 'Goals Against Shots Conceded HighRegain Fitness'.split()))
table('panel','suite arm n net12 net13 delta low high goals against shots conceded highRegains fitness',panel())

def full():
    for v,rows in ((12,read('lines12',prev)),(13,read('locked'))):
        assert len(rows)==384
        for n in (128,384):
            z=rows[:n]
            def tot(k):
                return sum(r[k] for r in z)
            shots=list(map(sum,zip(*(r['Shots'] for r in z))))
            near=sum(sum(r['Inside']) for r in z)
            yield v,n,tot('Actual'),sum(shots),near,*shots,tot('Pairs'),tot('Flat')
table('full','v n goals shots near deep mid high throw restart other pairs flat',full())

def loads():
    for v,z in ((12,read('work12',prev)),(13,read('work'))):
        assert len(z)==576
        for arm,rows in group(z,'Arm').items():
            for q in (-1,0,1,2,3):
                parts=[phase for row in rows for j,phase in enumerate(row['Phases']) if q<0 or q==j]
                def total(k):
                    return sum(r[k] for r in parts)
                yield (v,arm,q+1,len(rows),*(total(k)/len(rows) for k in 'Metres HardMetres High Exposed Through Third CounterShots CounterGoals Goals Conceded'.split()),
                       total('Load')/total('Samples'),total('Fitness')/total('Samples'))
table('work','v arm quarter n metres hard regains exposed through third counters goalsFromCounters goals conceded load fitness',loads())

def timing():
    for name,obs in sets.items():
        for arm,rows in [('all',obs),*group(obs,'Group').items()]:
            for key in ('Gained','Entered'):
                for seconds in (3,6,9,12,15):
                    p,q=[],[]
                    for r in rows:
                        def reached(v):
                            t=r[v][key]
                            return t if 0<t<=seconds*20 else 0
                        p.append(reached('A'))
                        q.append(reached('B'))
                    d=[(b-a)/20 for a,b in zip(p,q) if a and b]
                    a,b=sum(map(bool,p)),sum(map(bool,q))
                    yield name,arm,key,seconds,len(rows),a,b,a-len(d),b-len(d),len(d),st.median(d),st.mean(d)
table('timing','sample arm metric seconds n A B onlyA onlyB both medianDelta meanDelta',timing())

def marks():
    for name,obs in sets.items():
        if len(sys.argv)>1:
            pack(name+'-marks.json',(root/'marks'/name/'pairs.json').read_bytes())
        def key(r):
            return r['Group'],r['Seed'],r['Side'],r['Tick']
        source={key(r):r for r in obs}
        z=read(name+'-marks')
        assert len(set(key(r) for r in z))==len(z)
        assert all(r['B']==source[key(r)]['B'] and r['A']==source[key(r)]['A'] for r in z)
        if name=='paired':
            assert {key(r) for r in z}=={key(r) for r in obs if r['Calls'][3]}
        for arm,rows in [('all',z),('close',[r for r in z if r['On']['Initial']<=3])]:
            live=[r for r in rows if r['On']['Live'] and r['Off']['Live']]
            for v in ('Off','On'):
                yield name,arm,v,len(rows),len(live),*(st.mean(r[v][k] for r in live) for k in ('Initial','Gap','Nearest','Lead')),*(sum(r[v][k] for r in rows) for k in ('Received','Passed','Linked')),*(sum(r['B' if v=='On' else 'Control'][k] for r in rows) for k in ('Third','Lost'))
table('markers','sample arm slip n live initial gap nearest depth received passed linked third lost',marks())
