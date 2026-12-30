import { Outlet, useLocation } from 'react-router-dom'
import { Suspense, useEffect } from 'react'
import Header from './Header'
import TopNav from './TopNav'
import { BriefingProvider } from '../../hooks/useBriefing'

export default function MainLayout() {
  const { pathname } = useLocation()
  useEffect(() => { window.scrollTo({ top: 0 }) }, [pathname])
  return <BriefingProvider>
    <div className="ls-shell">
      <a className="ls-skip" href="#main">跳到正文</a>
      <TopNav />
      <div className="ls-stage">
        <Header />
        <main id="main" className="ls-main">
          <Suspense fallback={<div className="ls-state" role="status">载入中…</div>}><Outlet /></Suspense>
        </main>
      </div>
    </div>
  </BriefingProvider>
}
