"""Design study only. Synthetic data in SQLite memory, no application DB."""
from itertools import combinations
from random import Random
import sqlite3
from training_scope import F, mid

def pair(a,b):
    return (a,b) if a<b else (b,a)

def history():
    rng=Random(1222)
    squads=[[f"{i*15+j:036d}" for j in range(15)] for i in range(256)]
    db=sqlite3.connect(":memory:")
    db.execute("""CREATE TABLE pair_score(world INTEGER, a TEXT, b TEXT, score REAL, updated INTEGER,
        PRIMARY KEY(world,a,b)) WITHOUT ROWID""")
    for season in range(10):
        if season:
            # Each club replaces three different players via three circular exchanges.
            for squad in squads:
                rng.shuffle(squad)
            for i in range(3):
                incoming=[squad[i] for squad in squads]
                shift=rng.randrange(1,256)
                for j,squad in enumerate(squads):
                    squad[i]=incoming[(j+shift)%256]
        db.executemany("INSERT OR REPLACE INTO pair_score VALUES(1,?,?,0.75,?)",
            ((*pair(a,b),28*(season+1)) for squad in squads for a,b in combinations(squad,2)))
        if season in (0,4,9):
            print("season",season+1,"rows",db.execute("SELECT count(*) FROM pair_score").fetchone()[0])
    ids=squads[0]
    marks=','.join('?' for _ in ids)
    query=f"SELECT a,b FROM pair_score WHERE world=? AND a IN ({marks}) AND b IN ({marks})"
    actual=set(db.execute(query,[1]+ids+ids))
    expected={pair(a,b) for a,b in combinations(ids,2)}
    assert actual==expected
    print("one roster, one query",len(actual),db.execute("EXPLAIN QUERY PLAN "+query,[1]+ids+ids).fetchone()[-1])
    print("SQLite allocated MiB",round(db.execute("PRAGMA page_count").fetchone()[0]*db.execute("PRAGMA page_size").fetchone()[0]/2**20,2))
    db.close()

if __name__=="__main__":
    p=mid(80)
    p.fatigue=20
    for sta in (5,10,15,20):
        p.sta=sta
        print("STA",sta,"kickoff",F.calculate_initial_stamina(p))
    history()
    for gap in (0,7,28,56,84):
        print("idle days",gap,"decayed",round(0.75*0.975**gap,4))
    for i in (1,2,3,5):
        print("starter game",i,"target",100-5*(i-1))
