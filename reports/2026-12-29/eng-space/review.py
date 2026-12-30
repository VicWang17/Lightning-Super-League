"""Rebuild tables from compressed per-game observations.
With the private absolute directory as argument, refresh the data too.
"""
from pathlib import Path
from collections import defaultdict, Counter
import gzip
import sys
import csv
import json
import math
import statistics as st

out = Path(__file__).resolve().parent
prev = out.parent/'eng-relay'
parts = 'none room show trail window weight push pursuit bend feet finish'.split()
surface = 'feet weight push finish bend show trail room'.split()
panels = ['panel','validation','width','finish']
if len(sys.argv)>1:
    scratch=Path(sys.argv[1])
    def pack(name,origin):
        (out/(name+'.gz')).write_bytes(gzip.compress((scratch/origin).read_bytes(),compresslevel=6,mtime=0))
    for version,source in [(15,'control'),(16,'stride')]:
        pack('actions%d.json'%version,source+'/actions.json')
    pack('forks.json','stride/forks.json')
    pack('kicks.json','flight/kicks.json')
    pack('straight.json','bendtest/kicks.json')
    for key in surface:pack('zone-'+key+'.json','parts/'+key+'/zones.json')
    for name in ['contests','zones','lines']:
        pack(name+'.json','audit/'+name+'.json')
    for key in parts:
        pack(key+'.json','parts/'+key+'/actions.json')
    for key in panels:
        pack(key+'.jsonl','matrix/'+key+'.jsonl')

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

a,b=get("actions15"),get("actions16")
assert len(a)==len(b)==256
assert get('none')==a[:128]
assert [(r['Game'],r['Seed'],r['Side']) for r in a]==[(r['Game'],r['Seed'],r['Side']) for r in b]
keys=[k for k in b[0] if k not in ('Game','Seed','Group','Side','Examples')]
def stats():
    for version,data in [(15,a),(16,b)]:
        for group in range(3):
            rows=[r for r in data if r['Group']==group]
            yield version,group,len(rows),*(sum(r[k] for r in rows) if k!='PushElapsed' else max(r[k] for r in rows) for k in keys)
    for key in parts:
        rows=get(key)
        assert len(rows)==128
        yield 'without_'+key,0,len(rows),*(sum(r[k] for r in rows) if k!='PushElapsed' else max(r[k] for r in rows) for k in keys)
table('actions','version group games '+' '.join(keys),stats())

def pairs():
    for group in range(3):
        def series(data,key):
            d=defaultdict(list)
            for r in data:
                if r['Group']!=group:continue
                d[r['Seed']].append(r[key])
            return {k:st.mean(v) for k,v in d.items()}
        for k in keys:
            x,y=series(a,k),series(b,k)
            yield group,k,len(x),st.mean(x.values()),st.mean(y.values()),*ci(y[f]-v for f,v in x.items())
table('change','group measure pairs mean15 mean16 diff low high',pairs())

def forks():
    d=defaultdict(list)
    for r in get('forks'):
        d[r['Group'],r['Arm']].append(r)
    for (g,arm),rows in sorted(d.items()):
        for key in 'Samples Close Short Attempts Won Chain Third Forward Lost Shot Wide Range Push Beat'.split():
            delta=defaultdict(list)
            for r in rows:
                pair=a[r['Game']-1]['Seed']
                delta[pair].append(r['New'][key]-r['Old'][key])
            yield g,arm,key,len(rows),sum(r['Old'][key] for r in rows),sum(r['New'][key] for r in rows),len(delta),*ci(st.mean(q) for q in delta.values())
table('forks','group arm measure n sum15 sum16 clusters diffPerStart low high',forks())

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
table('panel','suite arm n net15 net16 change low high shots against regain rivalRegainShots fitness',tactics())

counts='Shots Goals Challenges Fouls Tackles PivotAttempts PivotInjuries PivotRed Injuries Yellow Red'.split()
allgames=get('contests')
assert get('contests',prev)[384:]==allgames[:384]
def overview():
    for version,folder in [(15,prev),(16,out)]:
        combat=[r for r in allgames if r['Version']==version]
        lines,zones=get('lines',folder),get('zones',folder)
        assert len(combat)==len(lines)==len(zones)==384
        for c,l,z in zip(combat,lines,zones):
            assert (c['Game'],c['Seed'])==(l['Game'],l['Repeat'])==(z['Game'],z['Repeat'])
            assert c['Shots']==sum(l['Shots'])==len(z['Shots'] or [])
            assert c['Goals']==l['Actual']==z['TotalGoals']
            assert sum(l['Inside'])==sum(s['Distance']<8 for s in z['Shots'] or [])
        for n in (128,384):
            data=zones[:n]
            near=[s for r in data for s in r['Shots'] or [] if s['Distance']<8]
            contacts=[v for c in combat[:n] for v in c['Contacts'] or []]
            yield version,n,*total(combat[:n],counts),len(near),sum(s['Start']<8 for s in near),sum(p['Gain']<3 for r in data for p in r['Pairs'] or []),len(contacts),sum(q['Received'] for q in contacts),*total(data,['Snaps','BlindPass','Instant'])
table('overview','version n '+' '.join(counts)+' near startNear flat reach received snaps blind instant',overview())
def repeat():
    for key in ['Shots','Goals','Challenges','Injuries','Fouls']:
        diffs=defaultdict(list)
        for x,y in zip(allgames[:384],allgames[384:]):
            assert x['Game']==y['Game']
            diffs[x['Game']].append(y[key]-x[key])
        yield key,len(diffs),*ci(st.mean(g) for g in diffs.values())
table('repeat','measure fixtures diff low high',repeat())

def kicks():
    samples=get("kicks")
    groups=defaultdict(list)
    for r in samples:groups[r['Type']].append(r)
    for name,data in sorted(groups.items()):
        field='Bend' if name.startswith('bend') else name.title()
        if field!='Bend':assert len(data)==sum(r[field] for r in b[:128])
        outcomes=Counter(r['Outcome'] for r in data)
        yield name,len(data),*(st.median(abs(q[k]) for q in data) for k in ('Distance','Height','Pace','Spin','Lateral','Age')),*(outcomes[k] for k in ('goal','save','claim','block','post','receive','miscontrol','intercept','header')),max(q['Lateral'] for q in data)
    assert sum(len(d) for k,d in groups.items() if k.startswith('bend'))==sum(r['Bend'] for r in b[:128])
table('technique','type n goalDistance height pace spin lateral ticks goal save claim block post receive miscontrol intercept header maxLateral',kicks())
def bend():
    base=get('kicks')
    fork=get('straight')
    assert len(base)==len(fork)
    for x,y in zip(base,fork):
        assert all(x[key]==y[key] for key in x if key!='Lateral')
        # Compiling an additional branch can fuse a multiply-add in
        # the diagnostic perpendicular distance (never used by gameplay).
        assert abs(x['Lateral']-y['Lateral'])<1e-12
    for label in ['bend_pass','bend_chip','bend_cross']:
        z=[r for r in fork if r['Type']==label]
        assert all(r['Flat'] and r['Flat']!='unresolved' for r in z)
        for metric in ['receive','header','intercept','miscontrol','throw']:
            c=defaultdict(list)
            for r in z:
                c[r['Game']].append(int(r['Outcome']==metric)-int(r['Flat']==metric))
            yield label,metric,len(z),sum(r['Flat']==metric for r in z),sum(r['Outcome']==metric for r in z),*ci(st.mean(v) for v in c.values())
table('bend','flight firstResult n flat bend gameMeanDiff low high',bend())

def ablate():
    base=get('zones')
    for key in ['version15',*surface]:
        ref=get('zones',prev) if key=='version15' else get('zone-'+key)
        if key!='version15':
            s=get(key)
            assert all((r['Game'],len(r['Shots'] or []),r['TotalGoals'])==(x['Game'],x['Shots'],x['Goals']) for r,x in zip(ref[:128],s))
        assert len(ref)==len(base)==384
        measures={'goals':lambda r:r['TotalGoals'],'shots':lambda r:len(r['Shots'] or []),'near':lambda r:sum(s['Distance']<8 for s in r['Shots'] or []),'startNear':lambda r:sum(s['Start']<8 and s['Distance']<8 for s in r['Shots'] or [])}
        for metric,fn in measures.items():
            diff=defaultdict(list)
            for x,y in zip(ref,base):
                assert (x['Game'],x['Repeat'])==(y['Game'],y['Repeat'])
                diff[x['Game']].append(fn(y)-fn(x))
            yield key,metric,sum(map(fn,ref)),sum(map(fn,base)),*ci(st.mean(v) for v in diff.values())
table('surface','reference measure referenceSum fullSum diff low high',ablate())
def source():
    for ver,folder in [(15,prev),(16,out)]:
        d=defaultdict(list)
        for row in get('zones',folder):
            for shot in row['Shots'] or []:d[shot['Kind']].append(shot)
        for name,rows in sorted(d.items()):
            yield ver,name,len(rows),sum(s['Distance']<8 for s in rows),sum(s['Start']<8 and s['Distance']<8 for s in rows),sum(s['Distance']>=12 for s in rows),st.median(r['Age'] for r in rows)
table('origin','version lastTouch shots near startNear far medianTicks',source())

