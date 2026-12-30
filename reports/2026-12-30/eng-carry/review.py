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
prev = out.parent / "eng-stride"
parts = "range sample contain shield pace push turn touch".split()
panels = ["panel","validation","width","finish"]

if len(sys.argv)>1:
    scratch = Path(sys.argv[1])
    def pack(name, path):
        data=(scratch/path).read_bytes()
        (out/(name+".gz")).write_bytes(gzip.compress(data, compresslevel=6, mtime=0))
    for name,d in [('old','pre'),('new','final'),('extra17','fresh17'),('extra18','fresh18')]:
        pack(name+".json",d+"/carry.json")
    for name in parts:
        pack(name+".json","parts/"+name+"/carry.json")
    for name in ['pairs','lines','zones','actions','contests']:
        pack(name+".json","final/"+name+".json")
    pack('main18.json','final/census3.json')
    pack('fresh18.json','fresh18/census1.json')
    pack('traces.json','fix/traces.json')
    pack('decisions.json','probe/decisions.json')
    for version in (17,18):
        pack('split'+str(version)+'.json',f'split/{version}/zones.json')
    for name in panels:
        pack(name+".jsonl","matrix5/"+name+".jsonl")
    # Experimental builds predate this version. Never regenerate these
    # by substituting a new engine or include them in confirmation tests.
    for name in ('pilot1','full','plant','leg','both'):
        if (scratch/name/'carry.json').exists():
            pack(name+".json",name+"/carry.json")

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
table('panel','suite arm n net17 net18 change low high shots against regain rivalRegainShots fitness',tactics())

counts='Shots Goals Challenges Fouls Tackles PivotAttempts PivotInjuries PivotRed Injuries Yellow Red'.split()
allgames=get('contests')
assert get('contests',prev)[384:]==allgames[:384]
def overview():
    for version,folder in [(17,prev),(18,out)]:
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

def sources():
    for v,folder in [(17,prev),(18,out)]:
        rows=get('zones',folder)
        check=get('main'+str(v),folder)
        for a,b in zip(rows,check):
            assert (a["Game"],a["Repeat"])==(b["Game"],b["Repeat"])
            assert len(a["Shots"] or [])==b["Shots"] and a["TotalGoals"]==b["Goals"]
        shots=[k for row in rows for k in row["Shots"] or []]
        for tag in ['all']+sorted({s['Kind'] for s in shots}):
            data=[s for s in shots if tag=='all' or s['Kind']==tag]
            close=[s for s in data if s['Distance']<8]
            yield v,tag,len(data),len(close),sum(s['Start']<8 for s in close),sum(s['Distance']>=12 for s in data),sum(s["Age"]<=20 for s in close)
table('origins','version kind shots near startedNear far quickNear',sources())

def pressure():
    for v,data in [(17,get('actions',prev)),(18,get('actions'))]:
        for s in range(3):
            group=[r for r in data if r['Group']==s]
            yield v,s,len(group),*total(group,counts2)
counts2="Pressure Two Three Escape Turnover Passes Completed Through Chip Cross Push Recover Beat Interrupted LongPush Short SameStep Shots Near Goals".split()
table("exits","version group n "+" ".join(counts2),pressure())

def change(a,b,key,fresh=False):
    assert len(a)==len(b)
    diff=[y[key]-x[key] for x,y in zip(a,b)]
    if fresh:
        # Same 32 seeds in two scenarios and both directions.
        return ci(st.mean([*diff[i:i+2], *diff[i+64:i+66]]) for i in range(0,64,2))
    return ci(st.mean(diff[i::128]) for i in range(128))

keys='Push Self Mate Other Unresolved Past Still Accelerated Reversed Velocity Travel Duration GetSpeed NextSpeed Short Long Early OwnMiss FoeMiss MateMiss Lost Shots Near Mid Far On Goals MidGoals FarGoals Blocked Pass Won Turnovers Fouls Injuries Red Run Spins Against NearFoot NearPress FootSteps'.split()
a,b,c,d=map(get,('old','new','extra17','extra18'))
assert len(a)==len(b)==384 and len(c)==len(d)==128
def summary():
    for name,rows in [('17',a),('18',b),('fresh17',c),('fresh18',d)]+[(k,get(k)) for k in parts]:
        for i,r in enumerate(rows):
            assert (r['Game'],r['Seed'])==(1+i%128,i//128)
            assert r['Push']==sum(r[k] for k in ('Self','Mate','Other','Unresolved'))
            assert r['PushMiss']==r['OwnMiss']+r['MateMiss']+r['FoeMiss']
            assert r['Still']<=r['Self'] and r['Accelerated']<=r['Still']
        for n in sorted({128,len(rows)}):
            x=rows[:n]
            t=dict(zip(keys,total(x,keys)))
            yield name,n,*t.values(),t['Self']/t['Push'],t['Travel']/t['Push'],t['GetSpeed']/t['Still'],t['NextSpeed']/t['Still'],t['Near']/t['Shots']
table('carry','sample n '+' '.join(keys)+' selfShare travelM atRecovery afterHalfSec nearShare',summary())
table('exploratory','sample n '+' '.join(keys),((k,len(x),*total(x,keys)) for k in ('pilot1','full','plant','leg','both') for x in [get(k)]))
def effects():
    for name,x,y in [('17to18',a,b),('fresh',c,d)]+[(k,get(k),b) for k in parts]:
        for key in keys:
            yield name,key,len(y),sum(r[key] for r in x),sum(r[key] for r in y),*change(x,y,key,name=='fresh')
table('paired','comparison measure n before after diff low high',effects())

def forks():
    data=get('pairs')
    for arm in sorted({r['Arm'] for r in data}):
        rows=[r for r in data if r['Arm']==arm]
        for key in rows[0]['Old']:
            bymatch=defaultdict(list)
            for r in rows:
                bymatch[r['Game']].append(r['New'][key]-r['Old'][key])
            yield arm,key,len(rows),*(sum(r[k][key] for r in rows) for k in ('Old','New')),*ci(map(st.mean,bymatch.values()))
table('forks','arm measure cases before after matchDiff low high',forks())
def continuous():
    data=get('pairs')
    for arm in ['return','shield','approach','look']:
        rows=[r for r in data if r['Arm']==arm and r['Old']['Still'] and r['New']['Still']]
        yield arm,len(rows),st.mean(r['Speed'] for r in rows),*(st.mean(r[k]['Speed'] for r in rows) for k in ('Old','New')),*(sum(r[k]['Burst'] for r in rows) for k in ('Old','New'))
table('continuous','arm n before speed17 speed18 burst17 burst18',continuous())
def census():
    for v,folder,rows in [(17,prev,a),(18,out,b)]:
        for prefix in ['main','fresh']:
            data=get(prefix+str(v),folder)
            if prefix=='main':
                assert len(data)==len(rows)
                for e,r in zip(data,rows):
                    assert all(e[k]==r[k] for k in ('Game','Pass','Won','Lost','Shots','Near','Goals'))
            yield v,prefix,len(data),*total(data,fields)
fields="Pass Won Lost OneTouch Shots Near Goals High HighOpen HighAfterSpill HighShots HighNear HighCovered QuickNear HighGoals SpillShot SpillNear Press Third Exit".split()
table('transition','version sample n '+' '.join(fields),census())


def split():
    for v,folder in ((17,prev),(18,out)):
        rows=get('split'+str(v))
        for kind in ('loose','selfPush'):
            shots=[s for r in rows for s in r['Shots'] or [] if s['Kind']==kind]
            yield v,kind,len(shots),sum(s['Distance']<8 for s in shots),sum(s['Distance']>=12 for s in shots)
        for row in rows:
            for s in row['Shots'] or []:
                if s['Kind']=='selfPush':
                    s['Kind']='loose'
        assert rows==get('zones',folder)
table('regain','version kind shots near distance',split())
bins=get('decisions')
assert sum(v for k,v in bins.items() if k.startswith('lane/') and k.endswith('/shoot'))==sum(r['Mid']+r['Far'] for r in b)
table('options','group condition value n',((k.split('/')[0],k.split('/')[1],k.split('/')[2] if len(k.split('/'))>2 else 'total',v) for k,v in sorted(bins.items())))
traces=get('traces')
assert sum(t['Credited'] for t in traces)==sum(r['On'] for r in b[:128])
assert len(traces)==sum(r['Shots'] for r in b[:128])
assert all(t['Path']!='unknown' and t['Credited']==(t['Goal'] or t['Save'] and t['Path']=='in') for t in traces)
table('keeper','path result credited n',((*k,v) for k,v in sorted(Counter((r['Path'],r['Result'],r['Credited']) for r in traces).items())))
table('repeat','version repeat '+' '.join(keys),((v,s,*total(x[128*s:128*s+128],keys)) for v,x in [(17,a),(18,b)] for s in range(3)))

