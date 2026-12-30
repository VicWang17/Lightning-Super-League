import { TrialLink } from './live/TrialLink'
import { Link, useSearchParams } from 'react-router-dom'
import { ClubScreen, nextMatch, isResult, isLive, opponent } from '../../hooks/useBriefing'
import { Formation, Scoreboard, PanelTitle } from '../../components/ClubPanels'

export default function PreMatch() {
  const [search] = useSearchParams()
  const id = search.get('id')
  return <ClubScreen>{data => {
    const f = id ? data.fixtures.find(match=>match.id===id) : nextMatch(data)
    if (!f) return <div className="ls-panel ls-state">
      {id ? '本季球队赛程中没有这场比赛' : '暂无下一场比赛'}
      <Link className="ls-button" to="/match/schedule">查看赛程</Link>
    </div>
    const rival = opponent(f, data.club.id)
    const injuries = data.players.filter(p=>['SUSPENDED','INJURED'].includes(p.status.toUpperCase()))
    const available = data.players.filter(p=>p.status === 'ACTIVE')
    const pending = !isResult(f) && !isLive(f)
    return <>
      <div className="ls-page-title">
        <h1>{pending ? '赛前准备' : '比赛信息'}</h1><Link to="/match/schedule">返回赛程</Link>
      </div>
      <div className="ls-pre">
        <div className="ls-pre-main">
          <Scoreboard data={data} fixture={f} preview/>
          {pending && <TrialLink id={f.id}/>}
          {pending && <section className="ls-panel">
            <PanelTitle title="出场情况" link="球员名单" to="/team/players"/>
            <p>{available.length} 人可以出场，含 {available.filter(p=>p.position==='GK').length} 名门将</p>
            {!!data.unavailable.length && <p className="ls-caution">已保存的首发中有 {data.unavailable.length} 人无法出场，请调整阵容。</p>}
            {injuries.map(p=><Link className="ls-task" key={p.id} to={'/team/players/'+p.id}>{p.name}
              <span data-warn>{p.status.toUpperCase()==='SUSPENDED'?'停赛':'伤缺'+(p.injury_days ? ' · 预计 '+p.injury_days+' 天' : '')}</span>
            </Link>)}
          </section>}
          <section className="ls-panel">
            <PanelTitle title={rival.name} link="查看对手" to={'/teams/'+rival.id}/>
            <p>{pending ? '赛前仅预览本队当前阵容。' : '比赛详情可查看本场记录。'}</p>
          </section>
        </div>
        {pending && <div className="ls-pre-main"><Formation data={data}/>
          <div className="ls-panel"><PanelTitle title="训练安排" link="前往训练场" to="/training"/>
            <p>{data.planned ? '今日计划已安排' : '查看当前训练计划并调整球员负荷'}</p></div>
        </div>}
      </div>
    </>
  }}</ClubScreen>
}
