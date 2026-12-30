import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { useLocation } from 'react-router-dom'
import api from '../api/client'
import { useAuthStore } from '../stores/auth'

export interface Club {
  id: string
  name: string
  logo?: string | null
  stadium?: string | null
}

export interface Fixture {
  id: string
  type: string
  stage: string | null
  round: number
  day: number
  at: string
  status: string
  home: Club
  away: Club
  home_score: number | null
  away_score: number | null
}

export interface SquadMember {
  id: string
  name: string
  avatar?: string | null
  position: string
  number: number | null
  rating: number
  fitness: number
  fatigue: number
  status: string
  end: number | null
  injury_days?: number | null
}

export interface Briefing {
  club: Club
  season: { id: string, number: number, day: number, total: number, starts: string, status: string }
  league: { id: string, name: string, level: number }
  fixtures: Fixture[]
  standings: { club: Club, rank: number, points: number, played: number, won: number, drawn: number, lost: number, gd: number, gf: number, ga: number }[]
  players: SquadMember[]
  formation: string
  saved: boolean
  starters: string[]
  unavailable: string[]
  balance: number | string | null
  wage_bill: number | string
  wage_cap: number | string | null
  unread: number
  messages: { id: string, sender?: string, subject: string }[]
  pending_offers: number
  academy: number
  planned: number
}

interface State { data: Briefing | null, error: string, reload: () => void }

const Context = createContext<State | null>(null)
export function BriefingProvider({children}: { children: ReactNode }) {
  const [data, setData] = useState<Briefing | null>(null)
  const [error, setError] = useState('')
  const latest = useRef(0)
  const { pathname } = useLocation()
  const userId = useAuthStore(s => s.user?.id)
  const reload = useCallback(async () => {
    const n = ++latest.current
    try {
      const result = await api.get<Briefing>('/teams/my-team/briefing')
      if (!result.data) throw new Error(result.message || '当前没有执教的球队')
      if (n === latest.current) { setData(result.data); setError('') }
    } catch (err) {
      if (n === latest.current) setError(err instanceof Error ? err.message : '无法读取俱乐部数据')
    }
  }, [])
  useEffect(() => {
    setData(null)
    setError('')
  }, [userId])
  useEffect(() => {
    void reload()
    const refresh = () => { if (!document.hidden) void reload() }
    const interval = window.setInterval(refresh, 30000)
    document.addEventListener('visibilitychange', refresh)
    let timer = 0
    const updated = () => {
      window.clearTimeout(timer)
      timer = window.setTimeout(reload, 100)
    }
    window.addEventListener('club:changed', updated)
    return () => {
      latest.current++
      window.clearInterval(interval)
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', refresh)
      window.removeEventListener('club:changed', updated)
    }
  }, [pathname, userId, reload])
  return <Context.Provider value={{ data, error, reload }}>{children}</Context.Provider>
}

export function useBriefing() {
  const state = useContext(Context)
  if (!state) throw new Error('BriefingProvider is required')
  return state
}

export function ClubScreen({children}: {children: (data: Briefing) => ReactNode}) {
  const {data, error, reload} = useBriefing()
  if (!data) return <div className="ls-panel ls-state" role={error ? 'alert' : 'status'}>
    {error || '正在读取俱乐部数据…'}
    {error && <button className="ls-button" onClick={reload}>重新读取</button>}
  </div>
  return <>{children(data)}</>
}

export const formationName: Record<string, string> = {
  F01:'2-3-2', F02:'2-2-3', F03:'1-3-3', F04:'3-2-2',
  F05:'1-2-4', F06:'3-3-1', F07:'2-4-1', F08:'1-4-2',
}
export const money = (n: number | string | null) => n == null ? '—' : Number(n).toLocaleString('zh-CN', { maximumFractionDigits: 2 })
export const isLive = (f: Fixture) => ['ongoing','in_progress','live'].includes(f.status)
export const isResult = (f: Fixture) => ['finished','completed'].includes(f.status)
export const nextMatch = (data: Briefing) => data.fixtures.find(isLive) || data.fixtures.find(f => f.status === 'scheduled')
export const opponent = (match: Fixture, id: string) => match.home.id === id ? match.away : match.home
export const matchLink = (match: Fixture) => isResult(match) ? '/match/'+match.id : (isLive(match) ? '/match/live?id=' : '/match/pre?id=')+match.id
export const matchTime = (match: Fixture) => match.at.slice(11,16)
export const matchDate = (match: Fixture) => Number(match.at.slice(5,7))+'月'+Number(match.at.slice(8,10))+'日'
export const competition = (f: Pick<Fixture, 'type'>) => f.type === 'league' ? '联赛' : f.type.includes('lightning') ? '闪电杯' : f.type.includes('jenny') ? '杰尼杯' : f.type === 'playoff' ? '升降级附加赛' : '杯赛'
export function roundName(f: Pick<Fixture, 'type' | 'stage' | 'round'>) {
  if (f.type === 'league') return '第 '+f.round+' 轮'
  const stage = f.stage?.toLowerCase() || ''
  const stages: Record<string, string> = { group: '小组赛', final: '决赛', semifinal: '半决赛', semi_final: '半决赛', quarterfinal: '八强赛', quarter_final: '八强赛' }
  return stages[stage] || (stage && /[\u4e00-\u9fff]/.test(stage) ? stage : '第 '+f.round+' 轮')
}
