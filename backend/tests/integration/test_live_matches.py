"""Match boundaries with real MySQL and the standalone Go trial service."""
import asyncio
from datetime import datetime, timedelta
from pathlib import Path
import shutil
import subprocess
import tempfile
from types import SimpleNamespace

from fastapi import FastAPI
import httpx
import pytest
import pytest_asyncio
from sqlalchemy import func, select

from app.dependencies import get_current_user, get_db, optional_manager
from app.models import Fixture, FixtureType, FixtureStatus, PlayerPosition, TeamTactics
from app.models.match_result import MatchResult
from app.models.user import User
from app.routers import matches, pitch
from app.services.game_clock_state import GameClockStateService
from app.services.match_engine_client import MatchEngineClient
from scripts.pitch_trial import spec
from test_transfer_market import transfer_setup  # noqa: F401


pytestmark = pytest.mark.asyncio


@pytest_asyncio.fixture
async def game(db, transfer_setup):
    for side in ("a", "b"):
        players = transfer_setup["players_" + side]
        players[-1].position = PlayerPosition.GK
        for i, p in enumerate(players):
            p.squad_number = i+1
    home, away = transfer_setup["team_a"], transfer_setup["team_b"]
    db.add(TeamTactics(team_id=home.id, set_piece_takers={}))
    fixture = Fixture(season_id=transfer_setup["season"].id, home_team_id=home.id, away_team_id=away.id,
                      scheduled_at=datetime(2026, 12, 28, 20), season_day=1, round_number=1,
                      fixture_type=FixtureType.LEAGUE, league_id=home.current_league_id)
    db.add(fixture)
    await db.flush()
    return fixture


async def test_clock_disclosure_and_archive(db, game, transfer_setup, monkeypatch):
    present = game.scheduled_at-timedelta(minutes=15, seconds=1)

    async def now(_):
        return present

    monkeypatch.setattr(GameClockStateService, "now", now)
    assert (await matches.get_match_live(game.id, db)).data["current_minute"] == 0
    hidden = (await matches.get_match_lineups(game.id, db)).data
    assert not hidden["published"] and "home_lineup" not in hidden
    present += timedelta(seconds=1)
    shown = (await matches.get_match_lineups(game.id, db)).data
    assert shown["published"] and len(shown["away_lineup"]) == 8
    assert all(set(p) == {"name", "number", "player_id", "position"} for p in shown["home_lineup"])
    assert all(p["number"] for p in shown["home_lineup"])
    client = MatchEngineClient(read_only=True)
    payload = await client._build_request(db, game)
    assert await db.scalar(select(TeamTactics.set_piece_takers).where(TeamTactics.team_id == game.home_team_id)) == {}
    assert not db.dirty
    game.status = FixtureStatus.FINISHED
    game.home_score, game.away_score = 2, 1
    saved = client._match_setup_summary(payload)
    db.add(MatchResult(fixture_id=game.id, engine_match_id=game.id, home_score=2, away_score=1,
                       raw_result={"match_setup": saved, "home_team": "TeamA", "away_team": "TeamB"},
                       player_stats=[{"name": "A", "goals": 2, "match_wear": {"leg": 0.9}}]))
    await db.flush()
    transfer_setup["team_a"].name = "New club name"
    for p in transfer_setup["players_a"]:
        p.team_id = None
        p.name = "New player name"
        p.squad_number = None
    await db.flush()
    old = (await matches.get_match_lineups(game.id, db)).data
    assert old["source"] == "archive" and old["home_lineup"] == shown["home_lineup"]
    assert old["home_bench"] == shown["home_bench"]
    assert old["home_team_name"] == "TeamA"
    assert (await matches.get_match(game.id, db)).data["home_team_name"] == "TeamA"
    assert (await matches.get_match_live(game.id, db)).data["current_minute"] == 50
    assert (await matches.get_match_stats(game.id, db)).data["player_stats"] == [{"name":"A","goals":2}]


@pytest.fixture(scope="module")
def trial_engine():
    if not shutil.which("go"):
        pytest.skip("Go toolchain required for live trials")
    with tempfile.TemporaryDirectory(dir="/tmp") as directory:
        path = Path(directory)
        binary = path / "engine"
        subprocess.run(["go", "build", "-o", binary, "./cmd/pitch"], check=True,
                       cwd=Path(__file__).resolve().parents[3] / "match-engine")
        process = subprocess.Popen([binary, "--dir", directory])
        try:
            yield path / "engine.sock"
        finally:
            process.terminate()
            process.wait(timeout=10)


async def test_manager_and_spectator_gateway(db, game, transfer_setup, trial_engine, monkeypatch):
    monkeypatch.setenv("ENV", "dev")
    monkeypatch.setenv("LSL_PITCH_SOCKET", str(trial_engine))
    for _ in range(120):
        if trial_engine.is_socket():
            break
        await asyncio.sleep(.025)
    assert trial_engine.is_socket()
    setup = await MatchEngineClient(read_only=True)._build_request(db, game)
    assert spec({**setup, "seed": 2**64-1})["seed"] == -1
    transport = httpx.AsyncHTTPTransport(uds=str(trial_engine))
    async with httpx.AsyncClient(base_url="http://pitch", transport=transport) as root:
        result = await root.post("/games/qa", json={"speed": 1, "spec": spec(setup)})
        assert result.status_code == 201, result.text

    app = FastAPI()
    app.include_router(matches.router)
    app.include_router(pitch.router)
    app.dependency_overrides[get_db] = lambda: db
    path = f"/matches/{game.id}/trial/qa"
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://local") as web:
        assert (await web.post(f"/matches/{game.id}/simulate")).status_code == 403
        assert (await web.get("/matches/other/trial/qa")).status_code == 404
        assert (await web.get(path + "/feed?after=999999")).status_code == 409
        public = (await web.get(path)).json()["data"]
        assert public["mine"] is None and public["info"]["match_id"] == game.id
        assert not any(k in str(public) for k in ("stamina","fitness","tactics","pending","seed"))
        order = {"key":"manager-2", "revision":0, "tactics":{"attack_width":1}}
        private = path + "/control"
        assert (await web.get(private)).status_code == 401
        assert (await web.post(private,json=order)).status_code == 401
        person = SimpleNamespace(id="stranger")
        app.dependency_overrides[get_current_user] = lambda: person
        app.dependency_overrides[optional_manager] = lambda: person
        assert (await web.get(private)).status_code == 403
        assert (await web.post(private,json=order)).status_code == 403
        home, away = transfer_setup["team_a"], transfer_setup["team_b"]
        person.id = home.user_id
        assert (await web.get(path)).json()["data"]["mine"] == 0
        state = (await web.get(private)).json()["data"]
        assert state["side"] == 0
        assert set(state["fitness"]).isdisjoint(p.id for p in transfer_setup["players_b"])
        assert (await web.post(private,json={**order,"team_id":away.id})).status_code == 422
        order["tactics"]["attack_width"] = abs(state["tactics"]["attack_width"]-1)
        first = await web.post(private,json=order)
        assert first.status_code == 200, first.text
        retry = (await web.post(private,json=order)).json()["data"]
        assert first.json()["data"]["revision"] == retry["revision"]
        assert (await web.post(private,json={**order,"key":"another"})).status_code == 409
        person.id = away.user_id
        other = (await web.get(private)).json()["data"]
        assert other["side"] == 1 and not other["receipts"]
        # A manager who has lost the club cannot keep issuing orders.
        replacement = User(username="replacement", email="other@qa.local", hashed_password="unused")
        db.add(replacement)
        await db.flush()
        away.user_id = replacement.id
        await db.flush()
        assert (await web.get(private)).status_code == 403
        assert (await web.post(private,json=order)).status_code == 403
    assert game.status == FixtureStatus.SCHEDULED
    assert not await db.scalar(select(func.count()).select_from(MatchResult).where(MatchResult.fixture_id==game.id))
