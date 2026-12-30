import { lazy } from 'react'
import { createBrowserRouter, Navigate, Outlet, useLocation } from 'react-router-dom'
import { useAuthStore } from './stores/auth'
import MainLayout from './components/layout/MainLayout'
import Home from './pages/Home/Index'
import Dashboard from './pages/Dashboard/Index'
import Login from './pages/Auth/Login'
const Register = lazy(() => import('./pages/Auth/Register'))

// League Pages
const LeagueList = lazy(() => import('./pages/League/Index'))
const LeagueDetail = lazy(() => import('./pages/League/Detail'))

// Cup Pages
const CupList = lazy(() => import('./pages/Cup/Index'))
const CupDetail = lazy(() => import('./pages/Cup/Detail'))

// Team Pages
const TeamDetail = lazy(() => import('./pages/Team/Detail'))
const PlayerDetail = lazy(() => import('./pages/Team/PlayerDetail'))
const PlayerHistory = lazy(() => import('./pages/Players/History'))
const PlayerTransfers = lazy(() => import('./pages/Players/Transfers'))
const PlayerGrowth = lazy(() => import('./pages/Players/Growth'))
const Tactics = lazy(() => import('./pages/Team/Tactics'))

// Training Pages
const TrainingWeekly = lazy(() => import('./pages/Training/Weekly'))
const TrainingCalendar = lazy(() => import('./pages/Training/Calendar'))
const PlayerFatigue = lazy(() => import('./pages/Training/Fatigue'))
const TrainingProgress = lazy(() => import('./pages/Training/Progress'))

// Match Pages
const Schedule = lazy(() => import('./pages/Match/Schedule'))
const PreMatch = lazy(() => import('./pages/Match/PreMatch'))
const LiveMatch = lazy(() => import('./pages/Match/LiveMatch'))
const PostMatch = lazy(() => import('./pages/Match/PostMatch'))
const MatchDetail = lazy(() => import('./pages/Match/Detail'))

// Transfer Pages
const MarketPage = lazy(() => import('./pages/Transfer/MarketPage'))
const FreeMarket = lazy(() => import('./pages/Transfer/FreeMarket'))
const Watchlist = lazy(() => import('./pages/Transfer/Watchlist'))
const MyListings = lazy(() => import('./pages/Transfer/MyListings'))
const PublicOffers = lazy(() => import('./pages/Transfer/PublicOffers'))
const MyOffers = lazy(() => import('./pages/Transfer/MyOffers'))
const TransferHistory = lazy(() => import('./pages/Transfer/History'))

// Youth Pages
const YouthAcademy = lazy(() => import('./pages/Youth/Academy'))
const AcademyPlayerDetail = lazy(() => import('./pages/Youth/AcademyPlayerDetail'))
const YouthGrowth = lazy(() => import('./pages/Youth/Growth'))
const RookieMarket = lazy(() => import('./pages/Youth/RookieMarket'))

// Finance Pages
const FinanceOverview = lazy(() => import('./pages/Finance/Overview'))
const BudgetPlanning = lazy(() => import('./pages/Finance/BudgetPlanning'))
const IncomeDetails = lazy(() => import('./pages/Finance/Income'))
const ExpenseDetails = lazy(() => import('./pages/Finance/Expense'))
const WorldPage = lazy(() => import('./pages/World/Index'))

// 邮件中心
const MailPage = lazy(() => import('./pages/Mail/Index'))

// 404 Page
const NotFound = () => (
  <div className="flex flex-col items-center justify-center min-h-[60vh]">
    <h1 className="text-6xl font-bold text-mint mb-4 pixel-title">404</h1>
    <p className="text-dim mb-6">页面未找到</p>
    <a href="/dashboard" className="text-mint hover:underline">
      返回主页
    </a>
  </div>
)

// 路由守卫组件 - 需要登录
function RequireAuth() {
  const { isAuthenticated } = useAuthStore()

  const { pathname, search, hash } = useLocation()
  if (!isAuthenticated) {
    return <Navigate to={`/login?redirect=${encodeURIComponent(pathname + search + hash)}`} replace />
  }

  return <Outlet />
}

// 路由守卫组件 - 已登录用户不能访问（如登录页、注册页）
function RequireGuest() {
  const { isAuthenticated } = useAuthStore()

  const { search } = useLocation()
  if (isAuthenticated) {
    const next = new URLSearchParams(search).get('redirect') || ''
    const valid = /^\/(dashboard|team|teams|training|players|match|leagues|cups|competitions|transfer|youth|world|mail|finance)([/?#]|$)/.test(next)
    return <Navigate to={valid ? next : '/dashboard'} replace />
  }

  return <Outlet />
}

export const router = createBrowserRouter([
  // 公共页面
  {
    path: '/',
    element: <Home />,
  },

  // 公开比赛专用全屏布局，权限在每次经理操作时由服务器校验。
  { path: '/match/live', element: <LiveMatch /> },

  // 访客专属页面（已登录用户不能访问）
  {
    element: <RequireGuest />,
    children: [
      {
        path: '/login',
        element: <Login />,
      },
      {
        path: '/register',
        element: <Register />,
      },
    ],
  },

  // 需要登录的页面
  {
    element: <RequireAuth />,
    children: [
      {
        path: '/',
        element: <MainLayout />,
        children: [
          {
            path: 'dashboard',
            element: <Dashboard />,
          },

          // 球队管理
          {
            path: 'team',
            children: [
              {
                path: '',
                element: <Navigate to="/team/players" replace />,
              },
              {
                path: 'players',
                element: <TeamDetail />,
              },
              {
                path: 'players/:id',
                children: [
                  { path: '', element: <PlayerDetail /> },
                  { path: 'history', element: <PlayerHistory /> },
                  { path: 'transfers', element: <PlayerTransfers /> },
                  { path: 'growth', element: <PlayerGrowth /> },
                ],
              },
              {
                path: 'tactics',
                element: <Tactics />,
              },
              {
                path: 'training',
                element: <Navigate to="/training/weekly" replace />,
              },
            ],
          },

          // 训练系统
          {
            path: 'training',
            children: [
              {
                path: '',
                element: <Navigate to="/training/weekly" replace />,
              },
              {
                path: 'weekly',
                element: <TrainingWeekly />,
              },
              {
                path: 'calendar',
                element: <TrainingCalendar />,
              },
              {
                path: 'fatigue',
                element: <PlayerFatigue />,
              },
              {
                path: 'progress',
                element: <TrainingProgress />,
              },
            ],
          },

          // 球队详情 (公开访问)
          {
            path: 'teams/:id',
            element: <TeamDetail />,
          },

          // 球员详情 (公开访问)
          {
            path: 'players/:id',
            children: [
              { path: '', element: <PlayerDetail /> },
              { path: 'history', element: <PlayerHistory /> },
              { path: 'transfers', element: <PlayerTransfers /> },
              { path: 'growth', element: <PlayerGrowth /> },
            ],
          },

          // 比赛
          {
            path: 'match',
            children: [
              {
                path: 'pre',
                element: <PreMatch />,
              },
              {
                path: 'post',
                element: <PostMatch />,
              },
              {
                path: 'schedule',
                element: <Schedule />,
              },
              {
                path: ':id',
                element: <MatchDetail />,
              },
            ],
          },

          // 联赛
          {
            path: 'leagues',
            children: [
              {
                path: '',
                element: <LeagueList />,
              },
              {
                path: 'all',
                element: <LeagueList />,
              },
              {
                path: ':id',
                element: <LeagueDetail />,
              },
            ],
          },

          // 杯赛
          {
            path: 'cups',
            children: [
              {
                path: '',
                element: <CupList />,
              },
              {
                path: 'all',
                element: <CupList />,
              },
              {
                path: ':id',
                element: <CupDetail />,
              },
            ],
          },

          // 所有比赛（联赛+杯赛汇总）
          {
            path: 'competitions',
            element: <LeagueList />,
          },

          // 转会市场
          {
            path: 'transfer',
            children: [
              {
                path: '',
                element: <Navigate to="/transfer/market" replace />,
              },
              {
                path: 'market',
                element: <MarketPage />,
              },
              {
                path: 'free-market',
                element: <FreeMarket />,
              },
              {
                path: 'watchlist',
                element: <Watchlist />,
              },
              {
                path: 'my-listings',
                element: <MyListings />,
              },
              {
                path: 'public-offers',
                element: <PublicOffers />,
              },
              {
                path: 'my-offers',
                element: <MyOffers />,
              },
              {
                path: 'history',
                element: <TransferHistory />,
              },
            ],
          },

          // 青训系统
          {
            path: 'youth',
            children: [
              {
                path: '',
                element: <YouthAcademy />,
              },
              {
                path: 'academy',
                element: <YouthAcademy />,
              },
              {
                path: 'academy/:academyPlayerId',
                element: <AcademyPlayerDetail />,
              },
              {
                path: 'growth',
                element: <YouthGrowth />,
              },
              {
                path: 'rookie-market',
                element: <RookieMarket />,
              },
            ],
          },

          // 世界排名
          {
            path: 'world',
            element: <WorldPage />,
          },

          // 邮件中心
          {
            path: 'mail',
            element: <MailPage />,
          },

          // 财务中心
          {
            path: 'finance',
            children: [
              {
                path: '',
                element: <FinanceOverview />,
              },
              {
                path: 'overview',
                element: <FinanceOverview />,
              },
              {
                path: 'budget',
                element: <BudgetPlanning />,
              },
              {
                path: 'income',
                element: <IncomeDetails />,
              },
              {
                path: 'expense',
                element: <ExpenseDetails />,
              },
            ],
          },
        ],
      },
    ],
  },

  // 404
  {
    path: '*',
    element: <NotFound />,
  },
])

export default router
