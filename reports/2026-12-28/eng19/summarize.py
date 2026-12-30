"""Aggregate paired full-game runs. Requires the project's backend environment."""
import argparse
import csv
import gzip
import json
import sys
from collections import defaultdict, Counter
from pathlib import Path
from statistics import mean, stdev

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "backend"))
from app.models.player import _OVR_WEIGHTS
from app.core.training_config import TRAINING_ITEMS

parser = argparse.ArgumentParser()
parser.add_argument("raw", type=Path)
parser.add_argument("out", type=Path)
parser.add_argument("locked", type=Path)
args = parser.parse_args()
args.out.mkdir(exist_ok=True, parents=True)


def dump(name, data):
    (args.out/name).write_text(json.dumps(data, indent=2, ensure_ascii=False)+"\n")


def rows(file):
    text=(args.raw/f"{file}.jsonl").read_bytes()
    (args.out/f"{file}.jsonl.gz").write_bytes(gzip.compress(text,mtime=0))
    return [json.loads(r) for r in text.splitlines()]


def save(file, records):
    with (args.out/file).open("w", newline="") as f:
        writer=csv.DictWriter(f, fieldnames=list(records[0]), lineterminator="\n")
        writer.writeheader()
        writer.writerows(records)


def interval(samples):
    # Unit = mean of opposite sides for each seed / fixture. Approximate,
    # descriptive only. No multiple-testing correction.
    mu=mean(samples)
    half=(2.04 if len(samples)<=32 else 2.00 if len(samples)<=64 else 1.98)*stdev(samples)/len(samples)**.5
    return tuple(round(x,3) for x in [mu,mu-half,mu+half])


def games(file):
    arms=defaultdict(dict)
    for r in rows(file):
        assert (r["Pair"],r["Side"]) not in arms[r["Arm"]]
        arms[r["Arm"]][r["Pair"],r["Side"]]=r
    out=[]
    for label,group in arms.items():
        def avg(key):
            return round(mean(g[key] for g in group.values()),3)
        def score(b,s):
            g=group[b,s]
            return g["Goals"]-g["Against"]
        blocks={b for b,s in group}
        assert len(blocks)*2==len(group)
        scores=[score(b,s) for b,s in group]
        mu,lo,hi=interval([(score(b,0)+score(b,1))/2 for b in blocks])
        record=dict(arm=label,blocks=len(blocks),games=len(group),wins=sum(g>0 for g in scores),draws=scores.count(0),gd=mu,low=lo,high=hi)
        for k in ("Goals","Against","Shots","Conceded","Direct","InBox","Passes","Complete","Crosses","Touches","Entries","Pressured","HighRegain","Behind","Offside","Fouls","Cards","Possession","Fitness","Metres"):
            record[k]=avg(k)
        record["range"]=round(avg("ShotRange")/max(.001,avg("Shots")),3)
        out.append(record)
    save(file+".csv",out)
    return arms


def compare(file,reference):
    groups=defaultdict(dict)
    for r in rows(file):
        key=r["Arm"]
        if file=="abilities":
            arm=key.rstrip("0123456789")
            groups[arm,int(key[len(arm):])][r["Pair"],r["Side"]]=r
        else:
            groups[key,0][r["Pair"],r["Side"]]=r
    result={}
    for key,level in groups:
        if level==8 or key==reference:
            continue
        a=groups[reference,0] if reference else groups[key,8]
        b=groups[key,level]
        assert a and set(a)==set(b)
        result[key]={"pairs":len(a),**{k:sum(a[j][k]!=b[j][k] for j in a) for k in ("Events","Motion")}}
    return result


def attrs():
    attr=compare("abilities",None)
    inst=compare("instructions","none")
    dump("instructions.json",inst)
    people=[p for line in args.locked.read_text().splitlines() for team in ("home_team","away_team") for p in json.loads(line)[team]["players"]]
    assert len(people)==2048
    transmitted=Counter(k for p in people for k in p["attributes"])
    def code(k):
        return {"str_":"STR","defe":"DEF"}.get(k,k.upper())
    weights={p.value:{code(k):v for k,v in w.items()} for p,w in _OVR_WEIGHTS.items()}
    training=Counter(code(k) for item in TRAINING_ITEMS.values() for k,v in item.attribute_weights.items() if v>0)
    records=[]
    for k,a in attr.items():
        records.append(dict(attribute=k,received=transmitted[k],**a,courses=training[k],**{p:w[k] for p,w in weights.items()}))
    assert len(records)==23 and len(inst)==7
    save("attributes.csv",records)
    dump("transport.json",{"transmitted":transmitted,"total_weights":{p:sum(w.values()) for p,w in weights.items()},"courses":len(TRAINING_ITEMS)})


def decision():
    r=json.loads((args.raw/"decisions.json").read_text())
    assert len(r)==128
    s=rows("shots")
    assert len(s)==256
    a={k:(max if k.startswith("Max") else sum)(v[k] for v in r) for k in r[0] if not k.startswith("Example")}
    assert a["Goals"]==sum(g["Goals"] for g in s)
    assert a["Attempts"]==sum(g["Shots"] for g in s)
    assert a["Looks"]==a["Shots"]+a["Released"]+a["Dispossessed"]
    shot={k:sum(g[k] for g in s) for k in ("Shots","Target","Saves","OnGoalSave","SavedWide","SavedFrame","Unresolved","Direct","Wood","InBox","Behind")}
    assert shot["Unresolved"]==0 and shot["Saves"]==shot["OnGoalSave"]+shot["SavedWide"]+shot["SavedFrame"]
    dump("decisions.json",{"fixtures":len(r),"episodes":a,"launch":shot})
    (args.out/"episodes.json.gz").write_bytes(gzip.compress(json.dumps(r).encode(),mtime=0))

attrs()
decision()
factor=games("factor")
holdout=games("holdout")
assert len(factor["X-base"])==128 and len(holdout)==8
assert sum(map(len, factor.values()))==9088
assert sum(map(len, holdout.values()))==2048
for i in range(4):
    samples=[]
    for seed in range(80201,80233):
        def gd(mask,side):
            v=factor[f"mix.{mask:02d}"][seed,side]
            return v["Goals"]-v["Against"]
        samples.append(mean(gd(mask|1<<i,side)-gd(mask,side) for mask in range(16) if not mask&(1<<i) for side in range(2)))
    print(["tempo","press","shooting","line"][i],*interval(samples))

if (args.raw/"pressure.jsonl").exists():
    pressure=games("pressure")
    assert len(pressure)==36 and all(len(rows)==64 for rows in pressure.values())
    for i in range(4):
        samples=[]
        for seed in range(109301,109333):
            def differential(mask, side):
                v=pressure[f"defence.{mask:02d}"][seed,side]
                return v["Goals"]-v["Against"]
            samples.append(mean(differential(mask|1<<i,side)-differential(mask,side)
                                for mask in range(16) if not mask&(1<<i) for side in range(2)))
        print(["pressure","height","marking","trap"][i],*interval(samples))

if (args.raw/"bypass.jsonl").exists():
    bypass=games("bypass")
    assert len(bypass)==18 and all(len(rows)==128 for rows in bypass.values())
    for form in ("F01","F02","F07"):
        for rival in ("base","high","low"):
            def margin(setting,seed,side):
                v=bypass[f"{form}.{setting}.{rival}"][seed,side]
                return v["Goals"]-v["Against"]
            paired=[mean(margin("direct",k,s)-margin("ordinary",k,s) for s in range(2))
                    for k in range(120301,120365)]
            print(form, rival, "direct minus ordinary", *interval(paired))
