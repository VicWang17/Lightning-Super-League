"""Read-only spectator stream and owner-only orders for an opt-in local trial.

No endpoint can start a game or write its score to the league. Trial IDs
are scoped to fixtures, and the gateway derives the side from the current
club owner on every request. No client-supplied team or clock is trusted.
"""
from contextlib import AsyncExitStack, asynccontextmanager
import os
from pathlib import Path
from typing import Annotated
from urllib.parse import quote

import anyio
from fastapi import APIRouter, Depends, Header, HTTPException, Query
from fastapi.responses import StreamingResponse
import httpx
from pydantic import BaseModel, ConfigDict, Field, StringConstraints
from sqlalchemy import select
from sqlalchemy.ext.asyncio import AsyncSession

from app.dependencies import get_current_user, get_db, optional_manager
from app.models.season import Fixture
from app.models.team import Team
from app.models.user import User
from app.schemas import ResponseSchema


router = APIRouter(prefix="/matches/{match_id}/trial", tags=["空间试赛"])
ID = Annotated[str, StringConstraints(pattern=r"^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$")]


class Swap(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True)
    outgoing: ID = Field(alias="out")
    incoming: ID = Field(alias="in")


class Order(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True)
    key: ID
    revision: int = Field(ge=0)
    tactics: dict[str, int] | None = Field(default=None, max_length=12)
    formation: str | None = Field(default=None, pattern=r"^F0[1-8]$")
    order: list[Annotated[str, StringConstraints(max_length=64)]] | None = Field(default=None, max_length=8)
    subs: list[Swap] | None = Field(default=None, max_length=3)


def socket_path() -> str | None:
    sock = os.environ.get("LSL_PITCH_SOCKET")
    return sock if sock and os.getenv("ENV") == "dev" and Path(sock).is_socket() else None


@asynccontextmanager
async def connect():
    sock = socket_path()
    if not sock:
        raise HTTPException(503, "试赛服务未连接")
    try:
        async with httpx.AsyncClient(transport=httpx.AsyncHTTPTransport(uds=sock),
                                     base_url="http://pitch", timeout=8, trust_env=False) as client:
            yield client
    except httpx.HTTPError as exc:
        raise HTTPException(503, "试赛连接中断，请稍后重试") from exc


def check(response: httpx.Response):
    if response.status_code != 200:
        raise HTTPException(response.status_code, response.json().get("detail", "试赛请求失败"))
    return response.json()


async def snapshot(client, match_id: str, trial: str) -> dict:
    data = check(await client.get("/games/" + trial))
    if data["info"]["match_id"] != match_id:
        raise HTTPException(404, "未找到该场试赛")
    return data


async def managed_side(db: AsyncSession, data: dict, user: User | None) -> int | None:
    if not user:
        return None
    teams = data["frame"]["clubs"]
    fixture = await db.get(Fixture, data["info"]["match_id"])
    if not fixture or [t["id"] for t in teams] != [fixture.home_team_id, fixture.away_team_id]:
        raise HTTPException(409, "试赛名单与当前赛程不符")
    team = await db.scalar(select(Team.id).where(
        Team.id.in_([fixture.home_team_id, fixture.away_team_id]), Team.user_id == user.id,
    ))
    return next((i for i, t in enumerate(teams) if t["id"] == team), None)


@router.get("")
async def active_trial(match_id: ID):
    if not socket_path():
        return ResponseSchema(data=None)
    async with connect() as client:
        return ResponseSchema(data=check(await client.get(f"/fixtures/{match_id}/active")))


@router.get("/{trial}")
async def public_match(match_id: ID, trial: ID, db: AsyncSession = Depends(get_db),
                       user: User | None = Depends(optional_manager)):
    async with connect() as client:
        data = await snapshot(client, match_id, trial)
    return ResponseSchema(data={**data, "mine": await managed_side(db, data, user)})


@router.get("/{trial}/feed")
async def stream(match_id: ID, trial: ID, after: int = Query(0, ge=0),
                 last_event_id: int | None = Header(None, ge=0)):
    # No DB session for long-lived streams. Open and check the upstream
    # status before sending a 200, even on an invalid resume cursor.
    cursor = last_event_id if last_event_id is not None else after
    stack = AsyncExitStack()
    try:
        client = await stack.enter_async_context(connect())
        await snapshot(client, match_id, trial)
        response = await stack.enter_async_context(client.stream(
            "GET", f"/games/{trial}/feed", params={"after": cursor},
        ))
        if response.status_code != 200:
            await response.aread()
            check(response)
    except BaseException:
        with anyio.CancelScope(shield=True):
            await stack.aclose()
        raise

    async def body():
        try:
            async for chunk in response.aiter_raw():
                yield chunk
        except httpx.TransportError:
            # A stream may disappear with the engine. Closing without a
            # finished frame asks EventSource to reconnect at Last-Event-ID.
            return
        finally:
            with anyio.CancelScope(shield=True):
                await stack.aclose()

    return StreamingResponse(body(), media_type="text/event-stream", headers={
        "Cache-Control": "no-store, no-transform", "X-Accel-Buffering": "no",
    })


async def control(match_id, trial, user, db, command=None):
    async with connect() as client:
        data = await snapshot(client, match_id, trial)
        side = await managed_side(db, data, user)
        if side is None:
            raise HTTPException(403, "只有执教该队的经理可以指挥本场比赛")
        team = data["frame"]["clubs"][side]["id"]
        path = f"/games/{trial}/managers/{quote(team, safe='')}"
        result = await client.get(path) if command is None else await client.post(
            path, json=command.model_dump(by_alias=True, exclude_none=True))
        return ResponseSchema(data=check(result))


@router.get("/{trial}/control")
async def get_control(match_id: ID, trial: ID, db: AsyncSession = Depends(get_db),
                      user: User = Depends(get_current_user)):
    return await control(match_id, trial, user, db)


@router.post("/{trial}/control")
async def submit(match_id: ID, trial: ID, command: Order, db: AsyncSession = Depends(get_db),
                 user: User = Depends(get_current_user)):
    return await control(match_id, trial, user, db, command)
