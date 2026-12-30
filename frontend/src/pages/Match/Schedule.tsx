import { Link } from 'react-router-dom'
import { useState } from 'react'
import ClubCrest from '../../components/ui/ClubCrest'
import { ChevronRight } from '../../components/ui/pixel-icons'
import { ClubScreen, type Briefing, type Fixture, competition, roundName, matchDate, matchTime, matchLink, isLive, isResult, nextMatch } from '../../hooks/useBriefing'

function summary(data: Briefing, matches: Fixture[]) {
  let won = 0, lost = 0, gd = 0
  for (const f of matches) {
    const diff = ((f.home_score ?? 0) - (f.away_score ?? 0)) * (f.home.id === data.club.id ? 1 : -1)
    gd += diff
    if (diff > 0) won++
    if (diff < 0) lost++
  }
  return [
    ['已赛', matches.length+' 场'],
    ['战绩', `${won} 胜　${matches.length - won - lost} 平　${lost} 负`],
    ['胜率', matches.length ? Math.round(won * 100 / matches.length)+'%' : '—'],
    ['净胜球', gd > 0 ? '+'+gd : gd],
  ]
}

export default function Schedule() {
  const [filter, setFilter] = useState('全部')
  return <ClubScreen>{data => {
    const matches = data.fixtures
    const done = matches.filter(isResult)
    const next = nextMatch(data)
    const filters: Record<string, Fixture[]> = {
      '全部': matches, '未完赛': matches.filter(f=>!isResult(f)), '已完赛': done,
      '联赛': matches.filter(f=>f.type === 'league'), '杯赛': matches.filter(f=>f.type.includes('cup')),
    }
    return <div className="ls-schedule">
      <div className="ls-page-title"><h1>赛程</h1><span>第 {data.season.number} 赛季 · {data.club.name}</span></div>
      <div className="ls-panel ls-record">{summary(data, done).map(([title, value])=>
        <div key={title}><span>{title}</span><strong>{value}</strong></div>)}</div>
      <section className="ls-panel">
        <div className="ls-choices" aria-label="按赛事筛选">
          {Object.keys(filters).map(key=><button key={key} aria-pressed={key === filter} onClick={()=>setFilter(key)}>{key}</button>)}
        </div>
        {filters[filter].map(f=>{
          const played = isResult(f), ours = f.home.id === data.club.id
          const diff = ((f.home_score ?? 0)-(f.away_score ?? 0)) * (ours ? 1 : -1)
          const time = played ? f.home_score+' : '+f.away_score : isLive(f) ? '进行中' : matchTime(f)
          return <div className="ls-game-row" key={f.id} data-next={next===f}>
            <div className="ls-date">{matchDate(f)}<span>第 {f.day} 天</span></div>
            <div className="ls-cup">{competition(f)}<span>{roundName(f)}</span></div>
            <div className="ls-pair">
              <Link to={ours ? '/team' : '/teams/'+f.home.id}>{f.home.name}<ClubCrest club={f.home} size={32}/></Link>
              <Link className="ls-score" to={matchLink(f)} data-result={!played ? '' : diff===0 ? 'draw' : diff>0 ? 'win' : 'loss'}>{time}</Link>
              <Link to={!ours ? '/team' : '/teams/'+f.away.id}><ClubCrest club={f.away} size={32}/>{f.away.name}</Link>
            </div>
            <Link className="ls-row-link" to={matchLink(f)}>{played ? '战报' : isLive(f) ? '直播' : next===f ? '赛前准备' : '前瞻'}<ChevronRight width={17} height={17}/></Link>
          </div>
        })}
        {!filters[filter].length && <div className="ls-state">没有符合条件的比赛</div>}
      </section>
    </div>
  }}</ClubScreen>
}
