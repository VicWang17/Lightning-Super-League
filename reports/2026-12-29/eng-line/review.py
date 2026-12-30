"""Rebuild the review from anonymous files. Pass a private research directory
only when deliberately replacing them with a new run."""
import csv
import gzip
import json
import math
from pathlib import Path
import statistics as st
import sys
from collections import defaultdict

here = Path(__file__).resolve().parent
old = here.parent / 'eng-press'
if len(sys.argv) > 1:
    run = Path(sys.argv[1])
    paths = dict(forks='forks/forks.json', chase='chase3/chase.json', follow='follow/work.json',
                 work11='work11/work.json', work12='l12/work.json', fresh='fresh/work.json')
    for v in (10, 11, 12):
        paths[f'lines{v}'] = f'l{v}/lines.json'
    for v, arms in [(11, 'draw hold offer exit relay shirt'), (12, 'pressRun throw strain handover inside flight wave carry shift shiftAttack shiftDefend shiftRestart carryRun')]:
        for a in arms.split():
            paths[f'without{v}-{a}'] = f'minus{v}/{a}/lines.json'
    for name, p in paths.items():
        raw = (run/p).read_bytes()
        json.loads(raw)
        (here/(name+'.json.gz')).write_bytes(gzip.compress(raw, mtime=0))
    for name in ('width','finish','panel','validation'):
        raw = (run/'panel12'/(name+'.jsonl')).read_bytes()
        (here/(name+'.jsonl.gz')).write_bytes(gzip.compress(raw, mtime=0))

def data(name):
    return json.loads(gzip.decompress((here/(name+'.json.gz')).read_bytes()))

def group(rows, key):
    d = defaultdict(list)
    for row in rows:
        d[row[key]].append(row)
    return d

def write(name, cols, rows):
    with (here/(name+'.csv')).open('w', newline='') as file:
        w=csv.writer(file, lineterminator='\n')
        w.writerow(cols.split())
        for r in rows:
            w.writerow([round(x,5) if isinstance(x,float) else x for x in r])

def interval(xs):
    d=1.96*st.stdev(xs)/math.sqrt(len(xs))
    return st.mean(xs)-d, st.mean(xs)+d

def avg(rows,k):
    return st.mean(r[k] for r in rows)

def total(rows,k):
    return sum(r[k] for r in rows)

def array(rows,k):
    return list(map(sum,zip(*(r[k] for r in rows))))

def checks(rows):
    assert len(rows)==384
    assert [(r['Repeat'],r['Game']) for r in rows]==[(i//128,i%128+1) for i in range(384)]

def chance():
    for v in (10,11,12):
        rows=data('lines'+str(v))
        checks(rows)
        for n in (128,384):
            z=rows[:n]
            for j,key in enumerate(('deep','mid','high','throw','otherRestart','other')):
                a,b,c,d=(array(z,k)[j] for k in ('Chances','Shots','Inside','Goals'))
                yield v,n,key,a,b,c,d,100*b/a
write('origin','v games source spells shots inside8 attributedGoals shotsPer100Spells',chance())

def diff(rows,ref,k):
    a,b=group(rows,'Game'),group(ref,'Game')
    def metric(r):
        return sum(r[k]) if isinstance(r[k],list) else r[k]
    return interval([st.mean(map(metric,a[i]))-st.mean(map(metric,b[i])) for i in sorted(a)])

metrics='Attempts Broken MarkedBreak OpenBreak Stopped BreakShots FreeThrow MarkedThrow FirstThrow Pairs Flat PairShots FlatShots'
def audit():
    for v in (10,11,12):
        for p in [here/f'lines{v}.json.gz',*sorted(here.glob(f'without{v}-*.json.gz'))]:
            rows=json.loads(gzip.decompress(p.read_bytes()))
            checks(rows)
            base=v if p.name.startswith('without') else max(10,v-1)
            ref=data('lines'+str(base))
            label=p.name.split('.')[0].replace("without12-carryRun","experiment12-carryRun")
            yield (label,base,total(rows,'Actual'),*diff(rows,ref,'Actual'),
                   sum(array(rows,'Shots')),*diff(rows,ref,'Shots'),sum(array(rows,'Inside')),
                   *array(rows,'Shots')[:4],array(rows,'Chances')[3],*(total(rows,k) for k in metrics.split()))
write('audit','arm reference goals dGoalsLo dGoalsHi shots dShotsLo dShotsHi inside8 deep mid high throw throws '+metrics,audit())

def work():
    for version in ('work11','fresh','work12','follow'):
        allrows=data(version)
        assert len(allrows)==576
        for arm,rows in group(allrows,'Arm').items():
            for j in (-1,0,1,2,3):
                windows=[p for r in rows for i,p in enumerate(r['Phases']) if j<0 or j==i]
                def t(k):
                    return total(windows,k)
                yield (version,arm,j+1,len(rows),*(t(k)/len(rows) for k in keys.split()),
                       t('Fitness')/t('Samples'),t('Load')/t('Samples'),t('PressLoad')/t('ClosingSamples'),
                       t('StrandedLoad')/t('Stranded'),t('Delay')/t('Stranded'))
keys='Metres HardMetres Impulse Closing Bursts Repeat High Regains Exposed Through Third Lost CounterShots CounterGoals Shots Goals Conceded'
write('work','version arm quarter games '+keys+' fitness load pressing stranded extraSeconds',work())

def counters():
    for arm,rows in group(data('chase'),'Arm').items():
        for version in ('Live','Rested','Early'):
            z=[r[version] for r in rows]
            stopped=[r for r in z if r['End']=='intercept']
            yield (arm,version,len(rows),*(total(z,k) for k in 'Halfway Third Shot Calls Passes Hurried Screened'.split()),
                   len(stopped),sum(r['Pressure']<=.5 for r in stopped),sum(r['Cover']<.6 for r in stopped),
                   sum(r['Gap']>=3 for r in stopped),avg(z,'Seconds'),avg(z,'Best'),total(z,'FreeRun')/total(z,'Open'))
write('counter','arm branch windows halfway third shot scans passes hurried screened interceptions hurriedLoss screenedLoss farLoss seconds best openPace',counters())

def forks():
    for kind,rows in sorted(group(data('forks'),'Kind').items()):
        for v in ('Old','New'):
            z=[r[v] for r in rows]
            yield kind,v,len(rows),*(total(z,k) for k in 'Lost Touch Pair Advance Third Shot'.split()),avg(z,'Metres')
write('forks','origin version n lost received return advance8 third shot best',forks())

def panel():
    for name in ('panel','finish','width','validation'):
        f=name+'.jsonl.gz'
        ref=old/('validation11.jsonl.gz' if name=='validation' else f)
        def load(file):
            return group(list(map(json.loads,gzip.decompress(file.read_bytes()).splitlines())),'Arm')
        a,b=load(ref),load(here/f)
        assert a.keys()==b.keys()
        for arm in a:
            def scores(z):
                return {(r['Pair'],r['Side']):r['Goals']-r['Against'] for r in z}
            x,y=scores(a[arm]),scores(b[arm])
            assert len(x)==len(y)==128 and x.keys()==y.keys()
            changes=[st.mean(y[k,s]-x[k,s] for s in (0,1)) for k in sorted(set(k for k,s in x))]
            yield (name,arm,len(x),st.mean(x.values()),st.mean(y.values()),*interval(changes),
                   *(avg(b[arm],k) for k in 'Goals Against Shots Conceded HighRegain Fitness'.split()))
write('panel','suite arm games net11 net12 dLo dHi goals against shots conceded highRegain fitness',panel())


def effects():
    # Cluster by seed, keeping both orientations and every turnover together.
    for arm, rows in group(data('chase'),'Arm').items():
        for control in ('Rested','Early'):
            for metric in ('Halfway','Third','Shot','Best'):
                def delta(rows):
                    return st.mean(r['Live'][metric]-r[control][metric] for r in rows)
                changes=[delta(v) for v in group(rows,'Seed').values()]
                yield 'Live-'+control,arm,metric,len(changes),st.mean(changes),*interval(changes)
    ref=group(data('fresh'),'Arm')
    for arm,rows in group(data('work12'),'Arm').items():
        for metric in ('High','Exposed','Through','Third','Goals','Conceded'):
            def paired(values):
                return {k:st.mean(total(r['Phases'],metric) for r in v)
                        for k,v in group(values,'Seed').items()}
            x,y=paired(rows),paired(ref[arm])
            changes=[x[k]-y[k] for k in x]
            yield 'work12-fresh',arm,metric,len(changes),st.mean(changes),*interval(changes)
write('effects','difference arm measure seeds estimate lo hi',effects())
