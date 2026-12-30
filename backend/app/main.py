"""
Lightning Super League - FastAPI Application Entry Point
"""
from contextlib import asynccontextmanager

from fastapi import FastAPI
from fastapi.middleware.cors import CORSMiddleware

from app.config import get_settings
from app.dependencies import engine, redis_client
from app.core.cache import close_cache
from app.core.logging import setup_logging, get_logger
from app.core.middleware import LoggingMiddleware, ProcessTimeHeader
from app.routers.health import router as health_router
from app.routers.auth import router as auth_router
from app.routers.users import router as users_router
from app.routers.teams import router as teams_router
from app.routers.players import router as players_router
from app.routers.leagues import router as leagues_router
from app.routers.matches import router as matches_router
from app.routers.pitch import router as pitch_router
from app.routers.seasons import router as seasons_router
from app.routers.cups import router as cups_router
from app.routers.internal import router as internal_router
from app.routers.dev import router as dev_router
from app.routers.clock import router as clock_router
from app.routers.records import router as records_router
from app.routers.world import router as world_router
from app.routers.mail import router as mail_router
from app.routers.finance import router as finance_router
from app.routers.injuries import router as injuries_router
from app.routers.free_market import router as free_market_router
from app.routers.youth_academy import router as youth_academy_router
from app.routers.training import router as training_router
from app.routers.transfers import router as transfers_router
from app.routers.awards import router as awards_router

settings = get_settings()

# 配置日志
setup_logging(debug=settings.DEBUG)
logger = get_logger("app")


@asynccontextmanager
async def lifespan(app: FastAPI):
    """Application lifespan handler"""
    # Startup
    logger.info(f"🚀 Starting {settings.APP_NAME} v{settings.APP_VERSION}")
    logger.info(f"📚 API Documentation: http://localhost:{settings.BACKEND_PORT}/docs")
    yield
    # Shutdown
    logger.info("👋 Shutting down...")
    await engine.dispose()
    await redis_client.close()
    await close_cache()


# Create FastAPI application
app = FastAPI(
    title=settings.APP_NAME,
    version=settings.APP_VERSION,
    description="闪电超级联赛 - 在线足球经理游戏 API",
    docs_url="/docs" if settings.DEBUG else None,
    redoc_url="/redoc" if settings.DEBUG else None,
    lifespan=lifespan,
    openapi_tags=[
        {"name": "健康检查", "description": "系统健康状态检查"},
        {"name": "认证", "description": "用户注册、登录、令牌管理"},
        {"name": "用户", "description": "用户信息管理"},
        {"name": "球队", "description": "球队管理"},
        {"name": "球员", "description": "球员管理"},
        {"name": "联赛", "description": "联赛信息、积分榜、赛程"},
        {"name": "比赛", "description": "比赛数据、直播、统计"},
        {"name": "赛季", "description": "赛季管理、赛程生成、比赛调度"},
        {"name": "杯赛", "description": "杯赛信息、小组赛、淘汰赛"},
        {"name": "邮件", "description": "游戏内邮件与通知中心"},
        {"name": "财务", "description": "球队财务管理、交易流水、预算规划"},
        {"name": "训练", "description": "训练计划、成长结算、疲劳管理"},
        {"name": "转会市场", "description": "队间转会报价、挂牌、反报价、解约与历史"},
    ],
)

# CORS middleware
app.add_middleware(
    CORSMiddleware,
    allow_origins=settings.CORS_ORIGINS,
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)

# 请求日志中间件
app.add_middleware(LoggingMiddleware)
app.add_middleware(ProcessTimeHeader)


# Include routers
app.include_router(health_router)
app.include_router(auth_router, prefix="/api/v1")
app.include_router(users_router, prefix="/api/v1")
app.include_router(teams_router, prefix="/api/v1")
app.include_router(players_router, prefix="/api/v1")
app.include_router(leagues_router, prefix="/api/v1")
app.include_router(matches_router, prefix="/api/v1")
app.include_router(pitch_router, prefix="/api/v1")
app.include_router(seasons_router, prefix="/api/v1")
app.include_router(cups_router, prefix="/api/v1")
# TODO: 内部服务路由（Go 比赛引擎回调），生产环境应限制内网访问
app.include_router(internal_router, prefix="/api/v1")
app.include_router(dev_router, prefix="/api/v1")
app.include_router(clock_router, prefix="/api/v1")
app.include_router(records_router, prefix="/api/v1")
app.include_router(world_router, prefix="/api/v1")
app.include_router(mail_router, prefix="/api/v1")
app.include_router(finance_router, prefix="/api/v1")
app.include_router(injuries_router, prefix="/api/v1")
app.include_router(free_market_router, prefix="/api/v1")
app.include_router(youth_academy_router, prefix="/api/v1")
app.include_router(training_router, prefix="/api/v1")
app.include_router(transfers_router, prefix="/api/v1")
app.include_router(awards_router, prefix="/api/v1")


@app.get("/")
async def root():
    """Root endpoint"""
    return {
        "name": settings.APP_NAME,
        "version": settings.APP_VERSION,
        "docs": "/docs" if settings.DEBUG else None,
        "api_prefix": "/api/v1",
    }


@app.get("/api/v1")
async def api_info():
    """API information endpoint"""
    return {
        "name": settings.APP_NAME,
        "version": settings.APP_VERSION,
        "endpoints": {
            "auth": "/api/v1/auth",
            "users": "/api/v1/users",
            "teams": "/api/v1/teams",
            "players": "/api/v1/players",
            "leagues": "/api/v1/leagues",
            "matches": "/api/v1/matches",
            "transfers": "/api/v1/transfers",
        },
    }


if __name__ == "__main__":
    import uvicorn
    uvicorn.run(
        "app.main:app",
        host="0.0.0.0",
        port=int(settings.BACKEND_PORT),
        reload=settings.DEBUG
    )
