import { Link, useLocation } from 'react-router-dom'
import { useEffect, useRef } from 'react'
import { Home, Users, Trophy, Calendar, Transfer, Tree, Sword, Wallet, Zap, Globe, Mail, Target, Menu } from '../ui/pixel-icons'
import { LeagueMark } from '../ui/ClubCrest'

const sections = [
  [
    { path: '/dashboard', label: '主看台', icon: Home },
    { path: '/team', label: '更衣室', icon: Users },
    { path: '/team/tactics', label: '战术板', icon: Target },
    { path: '/training', label: '训练场', icon: Zap },
  ],
  [
    { path: '/match/schedule', label: '赛程', icon: Calendar },
    { path: '/leagues', label: '联赛', icon: Trophy },
    { path: '/cups', label: '杯赛', icon: Sword },
    { path: '/world', label: '世界', icon: Globe },
  ],
  [
    { path: '/transfer', label: '转会市场', icon: Transfer },
    { path: '/youth', label: '青训学院', icon: Tree },
    { path: '/finance', label: '俱乐部财务', icon: Wallet },
    { path: '/mail', label: '收件箱', icon: Mail },
  ],
]

export default function TopNav() {
  const {pathname} = useLocation()
  const drawer = useRef<HTMLDialogElement>(null)
  useEffect(() => { drawer.current?.close() }, [pathname])
  function active(path: string) {
    if (path === '/team') return /^\/(team$|team\/players|teams\/|players\/)/.test(pathname)
    if (path === '/match/schedule') return pathname.startsWith('/match/')
    if (path === '/leagues') return pathname.startsWith('/competitions') || pathname.startsWith(path)
    return pathname === path || pathname.startsWith(path+'/')
  }
  const item = ({path, label, icon: Icon}: typeof sections[number][number]) =>
    <Link key={path} to={path} aria-current={active(path) ? 'page' : undefined} onClick={()=>drawer.current?.close()}>
      <Icon width={21} height={21}/>{label}
    </Link>
  const links = sections.map(group => <div className="ls-section" key={group[0].path}>{group.map(item)}</div>)
  const primary = [sections[0][0],sections[0][1],sections[0][2],sections[1][0]]
  return <>
    <aside className="ls-side">
      <Link to="/dashboard" className="ls-logo"><LeagueMark size={34}/><span>闪电超级联赛</span></Link>
      <nav aria-label="俱乐部导航">{links}</nav>
    </aside>
    <nav aria-label="快捷入口" className="ls-dock">
      {primary.map(item)}
      <button data-current={!primary.some(i=>active(i.path))} onClick={()=>drawer.current?.showModal()}><Menu width={21} height={21}/>更多</button>
    </nav>
    <dialog ref={drawer} aria-label="全部入口" className="ls-drawer" onClick={e=>{ if (e.target === drawer.current) drawer.current?.close() }}>
      <div><div className="ls-logo"><LeagueMark size={28}/>闪电超级联赛<button aria-label="关闭菜单" onClick={()=>drawer.current?.close()}>×</button></div>
        <nav>{links}</nav>
      </div>
    </dialog>
  </>
}
