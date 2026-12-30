"""Failing, read-only W01 checks for the 4 x 64, 28-day acceptance world."""
import argparse
import asyncio
from collections import Counter
from datetime import timedelta
import json
from pathlib import Path

from sqlalchemy import text

from app.dependencies import AsyncSessionLocal, engine
from scripts.sandbox_support import require_local, load_config


def validate_schedule(rows, standings, next_table, winners):
    """Reconcile independent fixture, engine, standings and cup records."""
    appearances, league_count, per_type, playoffs = Counter(), Counter(), Counter(), Counter()
    up, down, errors = set(), set(), []
    pairings, final_winners = Counter(), {}
    league_totals = {team: [0] * 4 for team in standings}
    goals = 0
    for f in rows:
        h, a, day, kind = f.home_team_id, f.away_team_id, f.season_day, f.fixture_type
        per_type[kind] += 1
        appearances[h, day] += 1
        appearances[a, day] += 1
        if h == a or day not in range(1, 27) or not {h, a} <= standings.keys():
            errors.append(f"Invalid participants or date {f.id}")
            continue
        if f.status != "FINISHED" or not f.engine_match_id or f.home_score is None or f.away_score is None:
            errors.append(f"Unfinished or missing engine output {f.id}")
            continue
        if (f.home_score, f.away_score) != (f.engine_home, f.engine_away):
            errors.append(f"Score mismatch {f.id}")
        goals += f.home_score + f.away_score
        if kind == "LEAGUE":
            if not (standings[h].league_id == standings[a].league_id == f.league_id):
                errors.append(f"Division mismatch {f.id}")
            for team, gf, ga in ((h, f.home_score, f.away_score), (a, f.away_score, f.home_score)):
                league_count[team] += 1
                totals = league_totals[team]
                for i, v in enumerate([3 if gf > ga else int(gf == ga), gf, ga, int(gf > ga)]):
                    totals[i] += v
            pairings[h, a] += 1
        if kind in ("PLAYOFF", "CUP_LIGHTNING_KNOCKOUT", "CUP_JENNY"):
            if f.winner_team_id not in (h, a) or (f.home_score != f.away_score and
                    (f.home_score > f.away_score) != (f.winner_team_id == h)):
                errors.append(f"Invalid knockout winner {f.id}")
            if kind == "PLAYOFF":
                playoffs[day] += 1
                if day == 25:
                    upper, lower = sorted((h, a), key=lambda t: standings[t].level)
                    if standings[lower].level != standings[upper].level + 1:
                        errors.append(f"Non-adjacent playoff {f.id}")
                    if f.winner_team_id == lower:
                        up.add(lower)
                        down.add(upper)
            elif f.cup_stage == "FINAL":
                if f.cup_competition_id in final_winners:
                    errors.append(f"Duplicated cup final {f.id}")
                final_winners[f.cup_competition_id] = f.winner_team_id
    expected = dict(LEAGUE=1792, CUP_LIGHTNING_GROUP=48, CUP_LIGHTNING_KNOCKOUT=15, CUP_JENNY=220, PLAYOFF=28)
    if dict(per_type) != expected or playoffs != {23: 12, 25: 16}:
        errors.append("Wrong number or placement of fixtures")
    if len(standings) != 256 or set(standings) != set(next_table):
        errors.append("Missing or duplicate clubs")
    if len(winners) != 5 or final_winners != winners or not all(winners.values()):
        errors.append("Cup winners disagree with finals")
    if max(appearances.values(), default=0) > 1:
        errors.append("More than one fixture per club per day")
    if len(pairings) != 1792 or any(n != 1 or pairings[b, a] != 1 for (a, b), n in pairings.items()):
        errors.append("League pairings are not double round-robin")
    for team, r in standings.items():
        if (r.played != 14 or league_count[team] != 14 or
                [r.points, r.goals_for, r.goals_against, r.won] != league_totals[team]):
            errors.append(f"Standing differs from results {team}")
        if r.position <= r.promotion_spots and r.level > 1:
            up.add(team)
        if r.position > 8 - r.relegation_spots and r.level < 4:
            down.add(team)
        to = next_table.get(team)
        if (to is None or r.system_id != to.system_id or
                to.level != r.level + (team in down) - (team in up) or
                (r.level == to.level and r.league_id != to.league_id)):
            errors.append(f"Wrong promotion or relegation {team}")
    if len(up) != len(down) or up.intersection(down):
        errors.append("Unbalanced movements")
    for table in (standings, next_table):
        groups = Counter(r.league_id for r in table.values())
        ranks = {(r.league_id, r.position) for r in table.values() if 1 <= r.position <= 8}
        if len(groups) != 32 or set(groups.values()) != {8} or len(ranks) != 256:
            errors.append("Incorrect division sizes or positions")
    return dict(games=len(rows), goals=goals, types=dict(per_type), playoffs=dict(playoffs),
                clubs=len(standings), matches_per_day_max=max(appearances.values(), default=0),
                league_matches=dict(Counter(league_count.values())), promoted=len(up), relegated=len(down),
                cup_winners=len(final_winners), errors=errors)


async def world_violations(db, latest, first):
    checks = {
        "queue": """SELECT COUNT(*) FROM event_queues WHERE status IN ('failed','processing')
               OR (status='pending' AND scheduled_at <= (SELECT virtual_anchor FROM game_clock_states LIMIT 1))""",
        "wrong_season": "SELECT COUNT(*) FROM teams WHERE NOT (current_season_id <=> :sid)",
        "ledger": """SELECT COUNT(*) FROM (SELECT t.id FROM teams t
            JOIN team_finances b ON b.team_id=t.id
            JOIN team_season_finances s ON s.team_id=t.id AND s.season_id=:first
            LEFT JOIN finance_transactions f ON f.team_id=t.id
            GROUP BY t.id,b.balance,s.opening_balance
            HAVING b.balance != s.opening_balance+SUM(IF(f.direction='INCOME',f.amount,-f.amount))) discrepancies""",
        "season_ledger": """SELECT COUNT(*) FROM team_season_finances sf
             LEFT JOIN (SELECT team_id,season_id,SUM(IF(direction='INCOME',amount,-amount)) net
                  FROM finance_transactions WHERE deleted_at IS NULL GROUP BY team_id,season_id
             ) f ON sf.team_id=f.team_id AND sf.season_id=f.season_id
             WHERE sf.current_balance != sf.opening_balance+COALESCE(f.net,0)""",
        "duplicate_charges": """SELECT COUNT(*) FROM (SELECT team_id,season_id,source_type,
            JSON_UNQUOTE(JSON_EXTRACT(extra_data,'$.idempotency_key')) k
            FROM finance_transactions GROUP BY team_id,season_id,source_type,k
            HAVING k IS NOT NULL AND COUNT(*)>1) d""",
        "contracts": """SELECT COUNT(*) FROM (SELECT p.id FROM players p
            LEFT JOIN player_contracts c ON p.id=c.player_id AND c.status='ACTIVE'
            GROUP BY p.id,p.team_id,p.wage,p.contract_end_season
            HAVING COUNT(c.id) != (p.team_id IS NOT NULL) OR (COUNT(c.id)>0 AND (
               NOT(MIN(c.team_id)<=>p.team_id) OR NOT(MIN(c.wage)<=>p.wage)
               OR NOT(MIN(c.end_season_number)<=>p.contract_end_season)))) d""",
        "roster": """SELECT COUNT(*) FROM (SELECT t.id FROM teams t LEFT JOIN players p ON t.id=p.team_id
            GROUP BY t.id HAVING COUNT(p.id) NOT BETWEEN 12 AND 18 OR SUM(p.position='GK') < 1) d""",
    }
    return {name: (await db.execute(text(sql), dict(sid=latest, first=first))).scalar_one()
            for name, sql in checks.items()}


async def check_balance_rollover(db, previous, following, clubs):
    """Per-club reconciliation, even if two opening errors cancel in aggregate."""
    rows = (await db.execute(text("""SELECT season_id, team_id, opening_balance, current_balance
        FROM team_season_finances WHERE season_id IN (:a, :b) AND deleted_at IS NULL"""),
        {"a": previous, "b": following})).all()
    expected = {(sid, club) for sid in (previous, following) for club in clubs}
    keys = Counter((r.season_id, r.team_id) for r in rows)
    opening = {r.team_id: r.opening_balance for r in rows if r.season_id == following}
    closing = {r.team_id: r.current_balance for r in rows if r.season_id == previous}
    return {
        "clubs": len(clubs),
        "missing": len(expected - keys.keys()),
        "unexpected": len(keys.keys() - expected),
        "duplicates": sum(n - 1 for n in keys.values()),
        "mismatches": sum(opening[k] != closing[k] for k in opening.keys() & closing.keys()),
    }


async def verify(db, count):
    settings = await load_config(db)
    if settings.calendar != "draft28" or not settings.all_ai:
        raise ValueError("Use the isolated --all-ai --calendar draft28 world")
    async def query(sql, **params):
        return (await db.execute(text(sql), params)).all()

    async def table(sid):
        rows = await query("""SELECT s.team_id,s.league_id,s.played,s.points,s.won,s.goals_for,s.goals_against,
            s.position,l.level,l.system_id,l.promotion_spots,l.relegation_spots
            FROM league_standings s JOIN leagues l ON l.id=s.league_id WHERE s.season_id=:sid""", sid=sid)
        if len(rows) != 256:
            raise ValueError(f"Wrong table size {len(rows)} for {sid}")
        return {r.team_id: r for r in rows}

    seasons = await query("SELECT * FROM seasons ORDER BY season_number")
    if len(seasons) != count+1:
        raise ValueError(f"Expected {count} complete seasons plus one ongoing, found {len(seasons)} seasons")
    errors, reports = [], []
    for index, (current, successor) in enumerate(zip(seasons, seasons[1:]), 1):
        if (current.season_number != index or current.total_days != 28 or current.status != "FINISHED"
                or current.offseason_start != 27 or current.current_day != 28 or
                current.start_date + timedelta(days=28) != successor.start_date):
            errors.append(f"Unexpected calendar S{index}")
        sid = current.id
        fixtures = await query("""SELECT f.*,m.engine_match_id,m.home_score engine_home,m.away_score engine_away,
            m.winner_team_id FROM fixtures f LEFT JOIN match_results m ON f.id=m.fixture_id
            WHERE f.season_id=:sid ORDER BY f.season_day, f.id""", sid=sid)
        winners = dict(await query("SELECT id,winner_team_id FROM cup_competitions WHERE season_id=:sid", sid=sid))
        standings = await table(sid)
        stats = validate_schedule(fixtures, standings, await table(successor.id), winners)
        rollover = await check_balance_rollover(db, sid, successor.id, standings)
        stats["balance_rollover"] = rollover
        if any(rollover[k] for k in ("missing", "unexpected", "duplicates", "mismatches")):
            stats["errors"].append(f"Invalid balance rollover S{index} to S{index + 1}")
        stats["season"] = index
        stats["days_settled"] = (await query(
            "SELECT COUNT(*) FROM training_day_settlements WHERE season_id=:sid", sid=sid))[0][0]
        stats["wage_entries"] = (await query(
            "SELECT COUNT(*) FROM finance_transactions WHERE source_type='WAGE' AND season_id=:sid", sid=sid))[0][0]
        stats["events"] = dict(await query("""SELECT event_type,COUNT(*) FROM event_queues
            WHERE JSON_UNQUOTE(JSON_EXTRACT(payload,'$.season_id'))=:sid AND status='completed'
            GROUP BY event_type""", sid=sid))
        if stats["days_settled"] != 28 or stats["events"].get("match_result_notification") != 2103:
            stats["errors"].append("Missing day settlement or result notices")
        reports.append(stats)
    latest = seasons[-1]
    if latest.status != "ONGOING" or latest.season_number != count+1:
        errors.append("Missing successor")
    opening = (await query("""SELECT COUNT(*) FROM fixtures WHERE season_id=:sid AND season_day=1
            AND fixture_type='LEAGUE' AND status='FINISHED'""", sid=latest.id))[0][0]
    if opening != 128:
        errors.append("Successor opening day incomplete")
    totals = await world_violations(db, latest.id, seasons[0].id)
    if totals["queue"] or totals["wrong_season"]:
        errors.append("Unresolved events or stale season references")
    return dict(seed=settings.seed, calendar=settings.calendar, seasons=reports, successor_opening=opening,
                violations=totals, errors=errors)


async def main(args):
    require_local()
    try:
        async with AsyncSessionLocal() as db:
            result = await verify(db, args.seasons)
            result["schedule_pass"] = not result["errors"] and not any(row["errors"] for row in result["seasons"])
            result["w01_pass"] = (args.seasons >= 3 and result["schedule_pass"]
                                  and not any(result["violations"].values()))
            payload = json.dumps(result, ensure_ascii=False, indent=2)
            if args.out:
                args.out.write_text(payload + "\n")
            print(payload)
            if not result["schedule_pass"] or any(result["violations"].values()):
                raise SystemExit(1)
    finally:
        await engine.dispose()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--seasons", type=int, default=3)
    parser.add_argument("--out", type=Path)
    asyncio.run(main(parser.parse_args()))
