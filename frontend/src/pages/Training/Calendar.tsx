import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../../api/client'
import { ClubScreen, type Briefing, matchLink, opponent } from '../../hooks/useBriefing'
import type { TrainingPlanSlot, TrainingResultItem } from '../../types/training'
import { TrainingPageShell } from './components/TrainingPageShell'

const periods = { morning: '上午', afternoon: '下午', evening: '晚上' } as const
const keys = Object.keys(periods) as (keyof typeof periods)[]
type Week = { plans: TrainingPlanSlot[], results: TrainingResultItem[], courses: Map<string, string> }

export default function TrainingCalendar() {
  return <ClubScreen>{data => <Calendar key={data.club.id+data.season.id} data={data} />}</ClubScreen>
}

function Calendar({data}: {data: Briefing}) {
  const {club,season,fixtures} = data
  const [week,setWeek] = useState(Math.max(0,Math.floor((season.day-1)/7)))
  const [loaded, setLoaded] = useState<Week | null>(null)
  const [error,setError] = useState('')
  const [retry,setRetry] = useState(0)
  const [dayFilter,setDayFilter] = useState(0)
  const start = 1+week*7
  const days = Math.min(season.total-start+1,7)
  useEffect(() => {
    let active = true
    setLoaded(null)
    setError('')
    setDayFilter(0)
    Promise.all([
      api.getTeamTrainingPlan(club.id,season.id,start,days),
      api.getTrainingResults(club.id,season.id,{start_day:start,days,limit:500}),
      api.getTrainingItems(),
    ]).then(([p,r,c])=>{
      if (!p.success || !r.success || !c.success) throw new Error('训练日程读取失败')
      if (active) setLoaded({plans:p.data,results:r.data,courses:new Map(c.data.map(x=>[x.id,x.name]))})
    }).catch(e=>{ if(active) setError(e.message || '无法读取日程') })
    return ()=>{active=false}
  },[club.id,season.id,season.day,start,days,retry])

  const results = loaded?.results.filter(r=>!dayFilter || r.season_day===dayFilter) || []
  return <TrainingPageShell>
    <div className="plan-controls">
      <div className="training-mode-panel">
        {Array.from({length:Math.ceil(season.total/7)},(_,i)=>
          <button className={'training-mode-card'+(week===i ? ' is-active':'')} key={i} aria-pressed={week===i} onClick={()=>setWeek(i)}>第 {i+1} 周</button>)}
      </div>
      <Link className="training-ghost-btn" to="/training/weekly">编辑周计划</Link>
    </div>
    {error ? <div role="alert" className="ls-panel ls-state">{error}<button className="ls-button" onClick={()=>setRetry(n=>n+1)}>重试</button></div>
    : !loaded ? <div className="training-loading">读取第 {week+1} 周…</div> : <>
      <div className="training-board mb-5">
        <div className="training-week-head"><span>赛季日</span>{keys.map(k=><span key={k}>{periods[k]}</span>)}</div>
        {Array.from({length:days},(_,i)=>{
          const day=start+i
          const fixture=fixtures.find(f=>f.day===day)
          const done=loaded.results.some(r=>r.season_day===day)
          return <div className="training-day-row" key={day}>
            <div className="training-day-header" data-today={day===season.day}>
              <strong>第{day}天</strong>
              <span>{day===season.day?'今天':done?'已训练':day<season.day?'已过':'待执行'}</span>
            </div>
            {keys.map(k=>{
              const p=loaded.plans.find(p=>p.season_day===day && p.slot===k)
              const attended=loaded.results.filter(r=>r.season_day===day && r.slot===k)
              if(k==='evening' && fixture) return <Link key={k} className="training-slot-block text-gold bg-raised text-center text-sm" to={matchLink(fixture)}>
                <strong>{fixture.home.id===club.id?'主场':'客场'}</strong>{opponent(fixture,club.id).name}</Link>
              return <div className="training-slot-block text-sm" key={k}>
                {p?.groups?.length ? p.groups.map(g=><span className="break-words" key={g.group_id}>
                  <strong className="text-mint">{g.name}</strong> {loaded.courses.get(g.training_item_id)||'未选课'}
                </span>) : <span className={p?.training_item?'text-ink text-center':'text-dim text-center'}>
                  {p?.training_item?.name || (attended.length ? Array.from(new Set(attended.map(x=>x.training_item_name))).join('、') : p?.status==='cancelled'?'已取消':'—')}
                </span>}
              </div>
            })}
          </div>
        })}
      </div>
      <div className="training-panel p-4">
        <div className="plan-controls">
          <h2 className="text-base font-bold">训练记录 <span className="text-dim text-sm">{results.length} 人次</span></h2>
          <select aria-label="训练日期" value={dayFilter} onChange={e=>setDayFilter(Number(e.target.value))}>
            <option value={0}>整周</option>
            {Array.from({length:days},(_,i)=><option key={i} value={i+start}>第 {i+start} 天</option>)}
          </select>
        </div>
        {!results.length ? <p className="text-dim text-sm">尚无训练记录，赛季每天 22:00 结算。</p> :
        <div className="max-h-96 overflow-y-auto">
          {results.map(r=><div className="grid grid-cols-[1fr_2fr_auto] items-center gap-2 text-sm py-3 border-t border-line" key={r.id}>
            <strong>{r.player_name || '未记录姓名'}</strong>
            <div>{r.training_item_name || r.training_item_id}<div className="text-xs text-dim">第 {r.season_day} 天 · {periods[r.slot]}</div></div>
            <div className="text-right">体能 {r.fitness_before} → {r.fitness_after}<div className="text-xs text-dim">疲劳 {r.fatigue_before} → {r.fatigue_after}</div>
            {!!r.breakthroughs?.length && <strong className="text-mint">{r.breakthroughs.length} 项突破</strong>}</div>
          </div>)}
        </div>}
      </div>
    </>}
  </TrainingPageShell>
}
