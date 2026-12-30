import { useEffect, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import api from '../../api/client'

import ClubCrest from '../../components/ui/ClubCrest'
import { competition, formationName, roundName, useBriefing } from '../../hooks/useBriefing'
import { positions } from './live/types'
import { type Archive, Timeline } from './Timeline'

interface MatchPayload {
  id: string
  fixture_type: string
  season_day: number
  round_number: number
  home_logo?: string
  away_logo?: string
  home_team_id: string
  away_team_id: string
  home_team_name?: string
  away_team_name?: string
  home_score?: number
  away_score?: number
  status: 'scheduled' | 'ongoing' | 'finished'
  scheduled_at: string
  cup_stage?: string
  cup_group?: string
  engine_result?: EngineResult
}

interface EngineResult extends Archive {
  mvp_player_id?: string
  winner_team_id?: string
  resolution?: string
  penalty_score?: { home: number; away: number }
  stats?: Record<string, number>
  player_stats?: PlayerStat[]
}

interface PlayerSetup {
  player_id: string
  name: string
  position: string
  number?: number
}

interface LineupsPayload {
  published: boolean
  reveal_at: string
  home_team_name?: string
  away_team_name?: string
  home_lineup: PlayerSetup[]
  away_lineup: PlayerSetup[]
  home_bench: PlayerSetup[]
  away_bench: PlayerSetup[]
  home_formation: string
  away_formation: string
}

interface PlayerStat {
  player_id: string
  name: string
  position: string
  team: 'home' | 'away'
  number?: number
  minutes_played?: number
  goals: number
  assists: number
  shots: number
  passes: number
  tackles: number
  saves: number
  rating: number
}

const teams = ['home', 'away'] as const
type TeamSide = typeof teams[number]
type Report = { match: MatchPayload; squads?: LineupsPayload }

export default function MatchDetail() {
  const { id } = useParams()
  const [params] = useSearchParams()
  const {data} = useBriefing()
  const fixtureId = id || params.get('id')
  const [report, setReport] = useState<Report>()
  const [message, setMessage] = useState('')
  const [retry, reload] = useState(0)
  const clubId = data?.club.id
  useEffect(() => {
    let cancelled = false
    async function load() {
      setMessage('')
      setReport(undefined)
      let fid = fixtureId
      if (!fid) {
        const team = (await api.get<{id:string}>('/teams/my-team')).data?.id
        if (!team) throw new Error('未找到球队')
        const latest = await api.get<{items:{id:string}[]}>(`/matches/?team_id=${team}&status=finished&page_size=1`)
        if (!latest.success || !latest.data) throw new Error('无法读取赛程')
        fid = latest.data.items[0]?.id
        if (!fid) {
          if (!cancelled) setMessage('球队还没有完赛记录')
          return
        }
      }
      if (cancelled) return
      const url = '/matches/'+encodeURIComponent(fid)
      const match = await api.get<MatchPayload>(url)
      if (cancelled) return
      if (!match.success || !match.data) throw new Error('找不到这场比赛')
      const squads = await api.get<LineupsPayload>(url+'/lineups').catch(() => undefined)
      if (!cancelled) setReport({match:match.data, squads:squads?.success ? squads.data : undefined})
    }
    load().catch(err => { if (!cancelled) setMessage(err instanceof Error ? err.message : '无法读取战报') })
    return () => { cancelled = true }
  }, [fixtureId, retry])

  const back = <Link to="/match/schedule">← 返回赛程</Link>
  if (!report) return <section className="ls-panel ls-state" role="status">
    {message || '正在读取比赛…'}
    {message && <><button className="ls-button" onClick={()=>reload(retry+1)}>重新读取</button>{back}</>}
  </section>
  const {match:m, squads} = report
  const r = m.engine_result
  const played = m.status === 'finished'
  const stage = {type:m.fixture_type, round:m.round_number, stage:m.cup_stage || null}
  const name = (s:TeamSide) => m[`${s}_team_name`] || (s === 'home' ? '主队' : '客队')
  const scores = played && m.home_score != null && m.away_score != null
  const ourSide = teams.find(s=>m[`${s}_team_id`] === clubId)
  const winner = r?.winner_team_id || (scores && m.home_score !== m.away_score
    ? (m.home_score! > m.away_score! ? m.home_team_id : m.away_team_id) : undefined)
  const outcome = scores && ourSide ? (winner ? (winner===clubId ? '胜利' : '失利') : r?.penalty_score ? '' : '平局') : ''
  const state = played ? (r?.resolution==='penalties' ? '点球决胜' : r?.resolution==='extra_time' ? '加时结束' : '全场结束')
    : m.status==='scheduled' ? '未开赛' : m.status==='ongoing' ? '进行中' : '未完赛'
  const players = r?.player_stats || []
  const mvp = players.find(p=>p.player_id===r?.mvp_player_id)
  return <div className="mr-report" key={m.id}>
    <header>{back}<span>{competition(stage)} · {roundName(stage)}　{m.scheduled_at.slice(0,16).replace('T',' ')}</span></header>
    <section className="mr-board ls-panel">
      {teams.map(s=>{
        const formation = squads?.[`${s}_formation`]
        return <Link key={s} className="mr-club" data-team={s} to={s===ourSide ? '/team' : '/teams/'+m[`${s}_team_id`]}>
          <ClubCrest size={64} club={{name:name(s), logo:m[`${s}_logo`]}}/>
          <div><strong>{name(s)}</strong><span>{s==='home' ? '主场' : '客场'}
            {formation && '　'+(formationName[formation]||formation)}{ourSide===s && <em>我的球队</em>}</span></div>
        </Link>
      })}
      <div className="mr-score">
        <span>{state}{outcome && ' · '+outcome}</span>
        {scores ? <strong>{m.home_score}<i>:</i>{m.away_score}</strong> : <strong>{played ? '—' : m.scheduled_at.slice(11,16)}</strong>}
        {r?.penalty_score && <span>点球 {r.penalty_score.home} – {r.penalty_score.away}</span>}
      </div>
    </section>
    {played && r && <>
      <div className="mr-summary">
        <Comparison stats={r.stats||{}}/>
        <Timeline result={r} home={name('home')} away={name('away')}/>
      </div>
      {players.length > 0 && <section className="ls-panel">
        <header><h2>球员表现</h2>{mvp && <span>本场最佳　<b>{mvp.name}</b>　{mvp.rating?.toFixed(1)}</span>}</header>
        {teams.map(s=><div key={s} className="mr-table" tabIndex={0} aria-label={name(s)+'球员数据'}>
          <table><thead><tr><th>{name(s)}</th>{['位置','时间','进球','助攻','射门','传球','抢断','扑救','评分'].map(t=><th key={t}>{t}</th>)}</tr></thead>
            <tbody>{players.filter(p=>p.team===s).map(p=><tr key={p.player_id} data-best={mvp===p}>
              <th><small>{p.number ?? '–'}</small>{p.name}</th>
              <td>{positions[p.position]||p.position}</td><td>{p.minutes_played!=null ? p.minutes_played+'′' : '—'}</td>
              {[p.goals,p.assists,p.shots,p.passes,p.tackles,p.saves].map((v,i)=><td key={i}>{v??'—'}</td>)}
              <td>{p.rating?.toFixed(1) ?? '—'}</td></tr>)}</tbody></table>
        </div>)}
      </section>}
    </>}
    {played && !r && <p className="ls-panel ls-state">本场没有保存详细战报</p>}
    {!played && (squads?.published ? <div className="mr-summary">{teams.map(s=>
      <section key={s} className="ls-panel">{(['lineup','bench'] as const).map(group=>
        <div key={group}><header><h2>{name(s)} · {group==='lineup'?'首发':'替补'}</h2></header>
          {squads[`${s}_${group}`].map(p=><p key={p.player_id} className="mr-player">
            <small>{p.number??'–'}</small>{p.name}<span>{positions[p.position]||p.position}</span>
          </p>)}</div>)}</section>)}</div> :
      <div className="ls-panel ls-state">{squads ? '阵容尚未公布，公布时间 '+squads.reveal_at.slice(0,16).replace('T',' ') : '无法读取阵容'}
        <button className="ls-button" onClick={()=>reload(retry+1)}>刷新</button></div>)}
  </div>
}

const metrics = [
  ['possession','控球率','%'],['shots','射门'],['shots_on_target','射正'],['passes','传球'],
  ['pass_accuracy','传球成功率','%'],['saves','扑救'],['corners','角球'],['offsides','越位'],
  ['fouls','犯规'],['yellow_cards','黄牌','','yellows'],['red_cards','红牌','','reds'],
]
function Comparison({stats}:{stats:Record<string,number>}) {
  return <section className="ls-panel"><header><h2>技术统计</h2><span className="mr-key">主队　　 客队</span></header>
    <div className="mr-stats">{metrics.map(([key,label,unit,alias])=>{
      const [a,b] = teams.map(s=>stats[key+'_'+s] ?? (alias ? stats[alias+'_'+s] : undefined))
      const total = a!=null && b!=null ? a+b : 0
      const value = (n?:number)=>n==null ? '—' : Number(n.toFixed(1))+(unit || '')
      return <div key={key}><b>{value(a)}</b><span>{label}</span><b>{value(b)}</b>
        <div>{total>0 && <i style={{width:100*a!/total+'%'}}/>}</div></div>
    })}</div>
  </section>
}
