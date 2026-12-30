"""Read-only checks at real event boundaries. Money stays decimal throughout."""
import csv
import hashlib
import json
from decimal import Decimal
from sqlalchemy import text


def fingerprint(rows):
    return hashlib.sha256(json.dumps([list(row) for row in rows], default=str).encode()).hexdigest()


def write_rows(file, result):
    with file.open('w', newline='') as out:
        writer = csv.writer(out)
        writer.writerow(result.keys())
        writer.writerows(result)


async def audit(db, root, point):
    async def rows(sql):
        return await db.execute(text(sql))

    if point == "start" and (root / "checks.jsonl").exists():
        point = "resume_%s" % (await rows("SELECT COUNT(*) FROM event_queues WHERE status='completed'")).scalar_one()
    summary = {"point": point}
    summary['clock'] = str(await db.scalar(text('SELECT virtual_anchor FROM game_clock_states')))
    summary['queue'] = dict((await rows("SELECT status,count(*) FROM event_queues GROUP BY status")).all())
    summary['seasons'] = [list(r) for r in await rows(
        "SELECT season_number,current_day,total_days,status FROM seasons ORDER BY season_number")]
    summary['daily_recovery'] = (await rows("SELECT COUNT(*) FROM training_day_settlements")).scalar_one()
    summary['players'] = dict((await rows('SELECT status,count(*) FROM players GROUP BY status')).all())
    summary['ownership'] = (await rows("""
        SELECT COUNT(*) AS signed, COALESCE(SUM(n IS NULL),0) AS missing,
           COALESCE(SUM(n>1),0) AS duplicates, COALESCE(SUM(c.team_id<>p.team_id),0) AS wrong_team,
           COALESCE(SUM(c.wage<>p.wage OR NOT (c.ends <=> p.contract_end_season)),0) AS terms
        FROM players p LEFT JOIN (
          SELECT player_id,COUNT(*) n,MIN(team_id) team_id, MIN(wage) wage,MIN(end_season_number) ends
          FROM player_contracts WHERE status='ACTIVE' GROUP BY player_id
        ) c ON p.id=c.player_id WHERE p.team_id IS NOT NULL
    """)).mappings().one()
    summary['ownership'] = {k:int(v) for k,v in summary['ownership'].items()}
    summary['orphan_contracts'] = (await rows("""
        SELECT COUNT(*) FROM player_contracts c LEFT JOIN players p ON c.player_id=p.id
        WHERE c.status='ACTIVE' AND p.team_id IS NULL
    """)).scalar_one()
    finances = (await rows("""
        SELECT t.id,t.name,l.level,f.balance,coalesce(x.inflow,0) income,coalesce(x.outflow,0) expense,
          coalesce(x.n,0) ledger_entries, r.squad, r.keepers, r.wages
        FROM teams t JOIN team_finances f ON t.id=f.team_id JOIN leagues l ON l.id=t.current_league_id
        LEFT JOIN (SELECT team_id,COUNT(*) n,SUM(IF(direction='INCOME',amount,0)) inflow,
                   SUM(IF(direction='EXPENSE',amount,0)) outflow FROM finance_transactions GROUP BY team_id
        ) x ON x.team_id=t.id
        LEFT JOIN (SELECT team_id,COUNT(*) squad,SUM(position='GK') keepers,SUM(wage) wages
                   FROM players GROUP BY team_id) r ON r.team_id=t.id ORDER BY t.id
    """))
    keys = list(finances.keys())
    teams = finances.all()
    if len(teams) != 256:
        raise AssertionError(f"Expected 256 teams, found {len(teams)}")
    summary['teams'] = fingerprint(teams)
    summary['roster_violations'] = sum(not (12 <= (t.squad or 0) <= 18 and t.keepers) for t in teams)
    summary['money'] = {k: sum(getattr(t, k) for t in teams) for k in ('balance','income','expense','ledger_entries')}
    opening = root / "opening_cash.json"
    if not opening.exists():
        original = (await rows("""
           SELECT team_id,opening_balance FROM team_season_finances f JOIN seasons s ON s.id=f.season_id
           WHERE s.season_number=1
        """)).all()
        if original and len(original) != 256:
            raise AssertionError('Partial finance initialization')
        data = {r.team_id: str(r.opening_balance) for r in original} or {r.id:str(r.balance) for r in teams}
        opening.write_text(json.dumps(data, sort_keys=True))
    baseline = json.loads(opening.read_text())
    summary["ledger_gaps"] = {t.id: str(delta) for t in teams
                              if (delta := t.balance - Decimal(baseline[t.id]) - t.income + t.expense)}
    summary["season_ledger_gaps"] = (await rows("""
        SELECT COUNT(*) FROM team_season_finances sf
          LEFT JOIN (SELECT team_id,season_id,SUM(IF(direction='INCOME',amount,-amount)) net
                        FROM finance_transactions WHERE deleted_at IS NULL GROUP BY team_id,season_id
          ) f ON sf.team_id=f.team_id AND sf.season_id=f.season_id
        WHERE sf.current_balance != sf.opening_balance+COALESCE(f.net,0)
    """)).scalar_one()
    scores = (await rows("""
      SELECT s.season_number,f.season_day,f.fixture_type,f.id,f.home_team_id,f.away_team_id,
             f.home_score,f.away_score
        FROM fixtures f JOIN seasons s ON f.season_id=s.id WHERE f.status='FINISHED' ORDER BY f.id
    """)).all()
    summary['finished'] = len(scores)
    summary['results'] = (await rows("SELECT count(*) FROM match_results")).scalar_one()
    summary['scores'] = fingerprint(scores)
    summary['cups'] = (await rows("SELECT COUNT(*) FROM cup_competitions WHERE winner_team_id IS NOT NULL")).scalar_one()
    if point.startswith(('start', 'resume_')) or point.endswith(('season_end','training_day','season_finance_closed')) or len(scores) == 128:
        with (root / f"{point}_teams.csv").open("w", newline='') as out:
            writer = csv.writer(out)
            writer.writerow(keys)
            writer.writerows(teams)
        write_rows(root / f"{point}_players.csv", await rows("""
          SELECT id,team_id,academy_team_id,position,birth_offset,fitness,fatigue,wage,contract_end_season,
                 status,retired_at_season,potential_max FROM players ORDER BY id
        """))
        write_rows(root / f"{point}_flows.csv", await rows("""
          SELECT season_id,source_type,direction,COUNT(*) entries,SUM(amount) total
          FROM finance_transactions GROUP BY season_id,source_type,direction ORDER BY 1,2,3
        """))
    with (root / 'checks.jsonl').open('a') as log:
        log.write(json.dumps(summary, default=str, ensure_ascii=False) + '\n')
    if (summary['ledger_gaps'] or summary['season_ledger_gaps'] or summary['finished'] != summary['results'] or
            summary['orphan_contracts'] or summary['roster_violations'] or
            any(summary['ownership'][k] for k in ('missing', 'duplicates', 'wrong_team', 'terms'))):
        raise AssertionError(f"Audit failed at {point}: {summary}")
