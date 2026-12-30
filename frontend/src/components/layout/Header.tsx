import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Calendar, ChevronDown, Logout, Mail, User, Wallet } from '../ui/pixel-icons'
import ClubCrest from '../ui/ClubCrest'
import { useGameClock } from '../../hooks/useGameClock'
import { money, useBriefing } from '../../hooks/useBriefing'
import { useAuthStore } from '../../stores/auth'

function SeasonTime() {
  const { data, reload } = useBriefing()
  const { virtualNow, mode, error, loading } = useGameClock()
  const time = virtualNow.toTimeString().slice(0,5)
  const last = useRef('')
  useEffect(() => {
    if (loading || error) return
    const minute = virtualNow.toISOString().slice(0,16)
    if (last.current && last.current !== minute) reload()
    last.current = minute
  }, [virtualNow, loading, error, reload])
  const s = data?.season
  return <Link className="ls-clock" to="/match/schedule" title={mode === 'step' ? '游戏时间 · 手动推进' : '查看赛程'}>
    <Calendar width={19} height={19} />
    {s && <span><span className="ls-hide-sm">第 {s.number} 赛季　·　</span><span className="ls-hide-sm">第 </span>{s.day}<small> / {s.total} 天</small></span>}
    <b>{loading || error ? '--:--' : time}</b>
  </Link>
}

export default function Header() {
  const { data, error, reload } = useBriefing()
  const { user, logout } = useAuthStore()
  const [open, setOpen] = useState(false)
  const navigate = useNavigate()
  const popup = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    function outside(evt: PointerEvent) { if (!popup.current?.contains(evt.target as Node)) setOpen(false) }
    function escape(evt: KeyboardEvent) { if (evt.key === 'Escape') setOpen(false) }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open])
  const manager = user?.nickname || user?.username || '经理'
  return <>
    <header className="ls-header"><div className="ls-toolbar">
      <Link to="/dashboard" className="ls-club">
        {data && <ClubCrest club={data.club} size={42}/>}
        <div><strong>{data?.club.name || '闪电超级联赛'}</strong>
          <span>{data?.league.name}</span></div>
      </Link>
      <SeasonTime />
      {data && <Link to="/finance/overview" className="ls-money" title="俱乐部余额"><Wallet width={20} height={20}/> {money(data.balance)}</Link>}
      <Link to="/mail" className="ls-mail" aria-label={`收件箱，${data?.unread || 0} 封未读`}>
        <Mail width={23} height={23}/>{!!data?.unread && <b>{data.unread > 99 ? '99+' : data.unread}</b>}
      </Link>
      <div ref={popup} className="ls-account">
        <button aria-label={manager+'的账户'} aria-expanded={open} onClick={()=>setOpen(o=>!o)}>
          <User width={21} height={21}/><span>{manager}</span><ChevronDown width={16} height={16}/>
        </button>
        {open && <div className="ls-menu"><strong>{manager}</strong>
          <button onClick={()=>{ logout(); navigate('/login', {replace:true}) }}><Logout width={18} height={18}/>退出登录</button>
        </div>}
      </div>
    </div></header>
    {error && data && <div role="alert" className="ls-warning">俱乐部数据未能更新　<button onClick={reload}>重试</button></div>}
  </>
}
