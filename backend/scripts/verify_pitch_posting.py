"""Independently reconcile a pitch/2, pitch/3, pitch/4, pitch/5, pitch/6, pitch/7, pitch/8, pitch/9, pitch/10, pitch/11, pitch/12, pitch/13, pitch/14, pitch/15, pitch/16, pitch/17, pitch/18, pitch/19, pitch/20, or pitch/21 opening round, including manager saves.

This is a read-only check on a copy. It cannot certify a multi-season run.
"""
import argparse
import asyncio
from collections import Counter
import hashlib
import json
from pathlib import Path

from sqlalchemy import select, text

from app.dependencies import AsyncSessionLocal, engine
from app.models.events import EventQueue
from app.models.league import LeagueStanding
from app.models.match_result import MatchResult
from app.models.player_award import PlayerAward, AwardType
from app.models.player_season_stats import PlayerSeasonStats
from app.models.season import Fixture, FixtureStatus
from scripts.sandbox_support import require_local
from scripts.verify_world import world_violations

FIELDS = """minutes_played goals assists yellow_cards red_cards shots shots_on_target
dribbles dribbles_succ headers headers_succ passes passes_succ key_passes crosses
crosses_succ tackles tackles_succ interceptions clearances blocks saves fouls
fouls_drawn offsides turnovers touches free_kicks free_kick_goals penalties penalty_goals""".split()


def check(ok, label):
    if not ok:
        raise ValueError(label)


async def audit(db):
    await db.execute(text("SET TRANSACTION READ ONLY"))
    fixtures = (await db.scalars(select(Fixture).filter_by(status=FixtureStatus.FINISHED)
                                 .order_by(Fixture.id))).all()
    check(len(fixtures) == 128 and {f.season_day for f in fixtures} == {1}
          and len({f.season_id for f in fixtures}) == 1, "需要第 1 天完整的 128 场联赛")
    sid = fixtures[0].season_id
    check(await db.scalar(text("SELECT COUNT(*) FROM match_results")) == 128, "赛果数量异常")
    issues = await world_violations(db, sid, sid)
    check(not any(issues.values()), str(issues))
    totals = Counter()
    digest = hashlib.sha256()

    def record(item):
        digest.update(json.dumps(item, sort_keys=True, ensure_ascii=False, default=str).encode()+b"\n")

    async def index(query, key, expected=None):
        items = (await db.scalars(query)).all()
        result = {key(r): r for r in items}
        check(len(items) == len(result) and (expected is None or expected == len(result)),
              f"{query.column_descriptions[0]['name']} 数量或唯一性异常")
        return result

    table = await index(select(LeagueStanding), lambda r: r.team_id, 256)
    people = await index(select(PlayerSeasonStats).where(PlayerSeasonStats.matches_played > 0),
                         lambda r: r.player_id)
    prizes = await index(select(PlayerAward).filter_by(award_type=AwardType.MATCH_MVP),
                         lambda r: r.fixture_id, 128)
    messages = await index(select(EventQueue).filter_by(event_type="match_result_notification"),
                           lambda r: r.payload["fixture_id"], 128)

    for f in fixtures:
        row = (await db.scalars(select(MatchResult).filter_by(fixture_id=f.id))).one()
        check(row.raw_result.get("simulation") in ("pitch/2", "pitch/3", "pitch/4", "pitch/5", "pitch/6", "pitch/7", "pitch/8", "pitch/9", "pitch/10", "pitch/11", "pitch/12", "pitch/13", "pitch/14", "pitch/15", "pitch/16", "pitch/17", "pitch/18", "pitch/19", "pitch/20", "pitch/21") and row.raw_result.get("hz") == 20, f.id)
        note = messages.pop(f.id)
        msg = note.payload
        home, away = f.home_score, f.away_score
        totals["goals"] += home+away
        totals["events"] += len(row.events)
        totals["fixtures"] += 1
        check(home == row.home_score == msg["home_score"] and away == row.away_score == msg["away_score"]
              and msg["home_team_id"] == f.home_team_id and msg["away_team_id"] == f.away_team_id
              and note.status in {"pending", "completed"}, f.id+" 比分或通知错误")
        types = Counter(e["type"] for e in row.events)
        check(types["GOAL"] == len(msg["goals"]) == home+away and types["YELLOW_CARD"] == msg["yellow_cards"]
              and types["RED_CARD"] == msg["red_cards"] and types["INJURY"] == len(msg["injuries"]),
              f.id+" 事件汇总不一致")
        totals["injuries"] += types["INJURY"]
        totals["reds"] += types["RED_CARD"]
        totals["reports"] += 1
        for team, gf, ga in [(f.home_team_id,home,away),(f.away_team_id,away,home)]:
            s = table.pop(team)
            check((s.played, s.won, s.points, s.goals_for, s.goals_against, s.league_id) ==
                  (1, int(gf>ga), 3 if gf>ga else int(gf==ga), gf, ga, f.league_id), team+" 积分错误")
            totals["standings"] += 1
        prize = prizes.pop(f.id)
        best = next(p for p in row.player_stats if p["player_id"] == prize.player_id)
        check(best["name"] == msg["mvp_name"], f.id+" 最佳球员错误")
        totals["awards"] += 1
        record([f.id, row.raw_result["input_digest"], row.match_stats, row.events, row.player_stats,
                prize.player_id, msg])
        for p in row.player_stats:
            s = people.pop(p["player_id"])
            check(s.matches_played == 1 and s.team_id == getattr(f, p["team"]+"_team_id")
                  and s.league_id == f.league_id and float(s.average_rating) == p["rating"]
                  and s.clean_sheets == int(p["position"] == "GK" and p["conceded_on_pitch"] == 0),
                  s.player_id+" 出场、评分或零封错误")
            for key in FIELDS:
                check(getattr(s,key) == p[key], f"{s.player_id} {key}: {getattr(s,key)} != {p[key]}")
            totals["appearances"] += 1
        db.expunge(row)
    check(not any((people, prizes, messages, table)), "有未关联的球员、奖项、消息或积分")
    rows = await db.execute(text("""SELECT team_id, source_type, direction, amount, balance_after
         FROM finance_transactions WHERE deleted_at IS NULL
         ORDER BY team_id, source_type, direction, amount, balance_after"""))
    for line in rows:
        totals["ledger_entries"] += 1
        record(list(line))
    return {"opening_round": dict(totals), "violations": issues, "digest": digest.hexdigest()}


async def main():
    require_local()
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    try:
        async with AsyncSessionLocal() as db:
            result = await audit(db)
            payload = json.dumps(result, indent=2, ensure_ascii=False)
            if args.out:
                args.out.write_text(payload+"\n")
            print(payload)
    finally:
        await engine.dispose()


if __name__ == "__main__":
    asyncio.run(main())
