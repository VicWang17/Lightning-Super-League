"""Rebuild the tables. Supply a private test output directory only to repack."""
import csv
from collections import defaultdict
import gzip
import json
import math
from pathlib import Path
import statistics as st
import sys

out = Path(__file__).resolve().parent
previous = out.parent/'eng-pace'
names = ['turn','face','stride','line','support','sweep','cover']

def load(name):
    return json.loads(gzip.decompress((out/(name+'.json.gz')).read_bytes()))

def table(name,cols,rows):
    with (out/(name+'.csv')).open('w',newline='') as f:
        w=csv.writer(f,lineterminator='\n')
        w.writerow(cols.split())
        for r in rows:
            assert len(r)==len(cols.split()),r
            w.writerow([round(x,5) if isinstance(x,float) else x for x in r])

def ci(values):
    d=1.96*st.stdev(values)/math.sqrt(len(values))
    a=st.mean(values)
    return a,a-d,a+d

if len(sys.argv)>1:
    src=Path(sys.argv[1])
    def pack(name,data):
        (out/(name+'.gz')).write_bytes(gzip.compress(data,compresslevel=5,mtime=0))
    for name,path in [('zones13','old14/zones'),('zones14','qa14/zones'),('same','same/forks'),('lines','qa14/lines')]:
        pack(name+'.json',(src/(path+'.json')).read_bytes())
    for tag in ('feetBase','feetRun','feetBoth'):
        pack(tag+'.json',(src/tag/'zones.json').read_bytes())
    for key in names+['+'.join(names)]:
        pack(('none' if '+' in key else key)+'.json',(src/'ablation'/key/'zones.json').read_bytes())
    for suite in ('panel','validation','finish','width'):
        pack(suite+'.jsonl',(src/'balance14'/(suite+'.jsonl')).read_bytes())
    pack('rotation.jsonl',(src/'rotation14/validation.jsonl').read_bytes())
    for variant in names:
        pack('wide-'+variant+'.jsonl',(src/'wide14'/variant/'validation.jsonl').read_bytes())
    raw=(src/'components/forks.json').read_bytes()
    actual=json.loads(raw)
    assert [{k:v for k,v in r.items() if k!='Without'} for r in actual]==json.loads((src/'unseen/forks.json').read_bytes())
    pack('unseen.json',raw)
    for tag in ('archive13','a14'):
        source=src/('qa14' if tag=='a14' else 'archive13')/'replay.txt'
        expected=previous/'replay.txt' if tag=='archive13' else src/'a14/replay.txt'
        assert source.read_bytes()==expected.read_bytes()

old,new=load('zones13'),load('zones14')
assert len(old)==len(new)==384
assert load('none')==old[:128]
for z,lines in [(old,json.loads(gzip.decompress((previous/'locked.json.gz').read_bytes()))),(new,load('lines'))]:
    for game,line in zip(z,lines,strict=True):
        shots,pairs=game['Shots'] or [],game['Pairs'] or []
        assert game['Game']==line['Game'] and game['Repeat']==line['Repeat']
        assert len(shots)==sum(line['Shots']) and sum(r['Distance']<8 for r in shots)==sum(line['Inside'])
        assert len(pairs)==line['Pairs'] and sum(r['Gain']<3 for r in pairs)==line['Flat']
        assert game['TotalGoals']==line['Actual']

def zone():
    for tag,z in [('13',old),('14',new)]+[(n,load(n)) for n in names]:
        for n in sorted({128,len(z)}):
            group=z[:n]
            shots=[r for g in group for r in g['Shots'] or []]
            pairs=[r for g in group for r in g['Pairs'] or []]
            flat=[r for r in pairs if r['Gain']<3]
            close=[r for r in shots if r['Distance']<8]
            yield (tag,n,*(sum(g[k] for g in group) for k in 'Receipts Closed Snaps BlindPass BackShots KeeperWins Long Attempts Forward TotalGoals'.split()),
                len(shots),len(close),sum(r['Start']<8 for r in close),sum(r['Cover']<.2 for r in close),
                sum(0<r['Previous']<=40 for r in close),len(pairs),len(flat),sum(r['Gain']<-3 for r in flat),
                sum(abs(r['Gain'])<3 and abs(r['Shift'])<3 for r in pairs),
                sum(r['X']>=128/3 for r in flat),sum(r['X']>=128/3 and abs(r['Gain'])<3 and abs(r['Shift'])<3 for r in pairs),
                *(sum(r[key] for r in flat) for key in ('Pressure','Free','Exit')))
table('audit','version fixtures receipts backToGoal snaps blindPass backShots caught long returns otherForward goals shots near startNear lowCover previous2 pairs flat back3 local flatThird localThird pressure free forward',zone())

def foot_space():
    for label,records in [('13',old),('base',load('feetBase')),('run',load('feetRun')),('pass',new),('both',load('feetBoth'))]:
        assert len(records)==384
        pairs=[p for r in records for p in r['Pairs'] or []]
        shots=[s for r in records for s in r['Shots'] or []]
        yield label,*(sum(r[k] for r in records) for k in ('Ground','Adjacent','Instant','AtFeet','TightPairs','TightFlat')),len(pairs),sum(p['Gain']<3 for p in pairs),sum(p['Gain']<3 and p['X']>=128/3 for p in pairs),len(shots),sum(s['Distance']<8 for s in shots),sum(r['TotalGoals'] for r in records)
table('feet','arm ground adjacent instant atFeet tightPairs tightFlat pairs flat flatThird shots near goals',foot_space())

def change():
    for key in ['near','initial','further','shots','goals','flat','third','small','instant']:
        def count(g):
            near=[s for s in g['Shots'] or [] if s['Distance']<8]
            flat=[p for p in g['Pairs'] or [] if p['Gain']<3]
            third=[p for p in flat if p['X']>=128/3]
            return dict(near=len(near),initial=sum(s['Start']<8 for s in near),further=sum(s['Start']>=8 for s in near),
                shots=len(g['Shots'] or []),goals=g['TotalGoals'],flat=len(flat),third=len(third),small=sum(abs(p['Gain'])<3 and abs(p['Shift'])<3 for p in third),instant=g['Instant'])[key]
        series=[[count(g) for g in z] for z in (old,new)]
        delta=[b-a for a,b in zip(*series)]
        yield key,*map(sum,series),*ci([st.mean(delta[g::128]) for g in range(128)])
table('matches','metric before after perGame low high',change())

def origin():
    for v,z in [(13,old),(14,new)]:
        shots=[r for g in z for r in g['Shots'] or []]
        for k in sorted(set(r['Kind'] for r in shots)):
            q=[r for r in shots if r['Kind']==k]
            near=[r for r in q if r['Distance']<8]
            yield v,k,len(q),len(near),sum(r['Start']<8 for r in near),sum(r['Age']<15 for r in near),sum(r['Cover']<.2 for r in near)
table('origin','v kind all near startNear quick lowCover',origin())

sets={'locked':load('same'),'unseen':load('unseen')}
def arm(r,key):
    return r[key] if key in ('A','B') else r['Without'][key]
def split():
    for name,z in sets.items():
        variants=['A','B']
        if name=='unseen':
            variants+=list(z[0]['Without'])
        for group in (['all','even','press'] if name=='unseen' else ['all']):
            rows=[r for r in z if group=='all' or r['Arm']==group]
            for v in variants:
                yield name,group,v,rows
metrics='Same Received Choices Exit ToThird Wall ForwardWall Stuck FaceJumps Turns Aborted Entry Keeper Shot Close Goal'.split()
def branch():
    for name,g,v,z in split():
        q=[arm(r,v) for r in z]
        yield (name,g,v,len(z),*(sum(r[k] for r in q) for k in metrics),sum(r['LostAt']>0 for r in q),st.mean(r['Best'] for r in q))
table('windows','set attack variant n '+' '.join(metrics)+' lost gain',branch())
# Compare outcomes of identical starting states. Post-decision splits
# describe paths, not treatment effects conditional on taking a shot.
def outcomes():
    for name,group,v,z in split():
        if v=='B' or group!='all':
            continue
        rows=[(arm(r,v),r['B']) for r in z]
        for left,right in [(False,True),(True,False),(True,True),(False,False)]:
            pair=[(a,b) for a,b in rows if (a['Shot'],b['Shot'])==(left,right)]
            for label,i in ((v,0),('B',1)):
                q=[r[i] for r in pair]
                yield name,v,int(left),int(right),label,len(q),*(sum(r[k] for r in q) for k in ['Goal','Close','Turns','Aborted','Keeper','ToThird','ForwardWall']),sum(r['Range'] for r in q)/max(1,len(q))
table('outcomes','set contrast oldShot newShot arm n goals near turns aborts keeper third wall range',outcomes())

def effects():
    for name,g,v,z in split():
        if v=='B':continue
        by=defaultdict(list)
        for r in z:by[r['Game']].append(r)
        for k in 'Same Exit ToThird Wall ForwardWall Stuck Entry Keeper Shot Close Goal'.split():
            yield name,g,'B-'+v,k,len(by),*ci([st.mean(r['B'][k]-arm(r,v)[k] for r in a) for a in by.values()])
table('differences','set attack contrast metric clusters mean low high',effects())

def panel():
    for suite in ['panel','validation','finish','width']:
        def unpack(folder):
            data=gzip.decompress((folder/(suite+'.jsonl.gz')).read_bytes())
            groups=defaultdict(dict)
            for r in map(json.loads,data.splitlines()):
                groups[r['Arm']][r['Pair'],r['Side']]=r
            return groups
        u,v=unpack(previous),unpack(out)
        assert u.keys()==v.keys()
        for arm,a in u.items():
            b=v[arm]
            assert len(a)==len(b)==128 and a.keys()==b.keys()
            def score(r):return r['Goals']-r['Against']
            d=[st.mean(score(b[k,s])-score(a[k,s]) for s in (0,1)) for k in sorted(set(k for k,s in a))]
            yield (suite,arm,len(a),st.mean(map(score,a.values())),st.mean(map(score,b.values())),*ci(d),*(st.mean(r[k] for r in b.values())for k in ['Shots','Conceded','HighRegain','Fitness']))
table('panel','suite arm fixtures net13 net14 change low high shots against regains fitness',panel())

def wide():
    def rows(path):
        return {(r['Pair'],r['Side']):r for r in map(json.loads,gzip.decompress(path.read_bytes()).splitlines()) if r['Arm']=='wide'}
    after=rows(out/'validation.jsonl.gz')
    def net(r):
        return r['Goals']-r['Against']
    for variant in ['13','14']+names:
        path = ((previous if variant=='13' else out)/'validation.jsonl.gz' if variant in ('13','14')
                else out/('wide-'+variant+'.jsonl.gz'))
        games=rows(path)
        assert len(games)==128 and games.keys()==after.keys()
        change=[st.mean(net(after[i,s])-net(games[i,s]) for s in (0,1)) for i in sorted({k for k,s in games})]
        yield variant,st.mean(map(net,games.values())),*ci(change),*(st.mean(r[k] for r in games.values()) for k in columns)
columns='Shots Conceded CloseShots CloseAgainst Entries HighRegain FromRegain RivalRegainShots RivalImmediateShots Passes Complete'.split()
table('wide','variant net finalMinusVariant low high '+' '.join(columns),wide())


def rotations():
    def read(file):
        return {(r['Arm'],r['Pair'],r['Side']):r for r in map(json.loads,gzip.decompress((out/(file+'.jsonl.gz')).read_bytes()).splitlines()) if r['Arm'] in ('wide','high')}
    raw,trace=read('validation'),read('rotation')
    assert len(raw)==256 and raw.keys()==trace.keys()
    for k,g in trace.items():
        assert {i:v for i,v in g.items() if i!='Rotation'}==raw[k]
    for arm in ['high','wide']:
        for idx,col in enumerate(['Shots','Conceded']):
            z=[r for r in trace.values() if r['Arm']==arm]
            events=[r['Rotation'][idx] for r in z]
            def total(k):return sum(r[k] for r in events)
            yield arm,('attack','press')[idx],sum(r[col] for r in z),*(total(k) for k in fields),total('Steps')*.05/total('Abort'),total('Net')/total('Abort'),total('Travel')/total('Abort')
fields='Turns Repeat Planted Abort AbortedShot QuickShot Close GainHalf GainOne Retreat'.split()
table('rotation','arm team shots '+' '.join(fields)+' seconds net travel',rotations())

