import { Link } from 'react-router-dom'
import { useState, type ReactNode } from 'react'
import { ArrowRight, ChevronRight, Mail, Shield, Transfer, Users, Zap } from './ui/pixel-icons'
import ClubCrest from './ui/ClubCrest'
import {
  type Briefing, type Fixture, type SquadMember, type Club, formationName, competition,
  roundName, matchTime, matchDate, matchLink, opponent, isLive, isResult,
} from '../hooks/useBriefing'

export function PanelTitle({ title, to, link, extra }: { title: string, to?: string, link?: string, extra?: ReactNode }) {
  return <div className="ls-panel-title">
    <h2>{title}</h2>{extra}
    {to && <Link to={to}>{link}<ChevronRight width={16} height={16}/></Link>}
  </div>
}

function MatchClub({club, ours}: {club: Club, ours: boolean}) {
  return <Link className="ls-match-club" to={ours ? '/team' : '/teams/'+club.id}>
    <ClubCrest club={club} size={94}/>
    <span>{club.name}</span>
  </Link>
}

export function Scoreboard({data, fixture: f, preview = false}: {data: Briefing, fixture?: Fixture, preview?: boolean}) {
  if (!f) return <section className="ls-hero ls-no-fixture">
    <h1>暂无下一场比赛</h1>
    <Link className="ls-button" to="/match/schedule">查看本季赛程</Link>
  </section>
  const played = isResult(f), live = isLive(f)
  const home = f.home.id === data.club.id
  return <section className="ls-hero">
    <div className="ls-match-top">
      <span>{f.type === 'league' ? data.league.name : competition(f)}　·　{roundName(f)}</span>
      <span>{played ? '已完赛' : live ? '进行中' : f.day === data.season.day ? '今日比赛' : '第 '+f.day+' 天'}</span>
    </div>
    <div className="ls-match-score">
      <MatchClub club={f.home} ours={home}/>
      <div className="ls-kickoff">
        <span>{matchDate(f)}</span>
        <b>{played ? f.home_score+' : '+f.away_score : live ? '直播' : matchTime(f)}</b>
        <span>{home ? '主场' : '客场'}{f.home.stadium ? ' · '+f.home.stadium : '作战'}</span>
      </div>
      <MatchClub club={f.away} ours={!home}/>
    </div>
    <div className="ls-match-actions">
      {preview && !played && !live ?
        <Link className="ls-button ls-action" to="/team/tactics">调整战术<ArrowRight width={19} height={19}/></Link> :
        <Link className="ls-button ls-action" to={matchLink(f)}>{played ? '查看战报' : live ? '进入比赛' : '赛前准备'}<ArrowRight width={19} height={19}/></Link>}
    </div>
  </section>
}

export function FixtureStrip({data, fixture}: {data: Briefing, fixture?: Fixture}) {
  const upcoming = data.fixtures.filter(f => f.status === 'scheduled' && f !== fixture).slice(0, 3)
  const recent = data.fixtures.filter(isResult).slice(upcoming.length - 3)
  const list = upcoming.length === 3 ? upcoming : [...recent, ...upcoming]
  if (!list.length) return null
  return <div className="ls-fixtures">
    {list.map(f => {
      const club = opponent(f, data.club.id)
      return <Link to={matchLink(f)} key={f.id}>
        <ClubCrest club={club} size={33}/>
        <div><span>{matchDate(f)} · {isResult(f) ? f.home_score+'-'+f.away_score : competition(f)}</span>
          <strong>{club.name} <small>{f.home.id === data.club.id ? '主' : '客'}</small></strong></div>
      </Link>
    })}
  </div>
}

function Face({player}: {player: SquadMember}) {
  const [failed, setFailed] = useState(false)
  const url = player.avatar?.replace(/^\/?avatars\//, '/avatars/')
  return url && !failed ? <img src={url} alt="" onError={()=>setFailed(true)}/> : <b>{player.number || player.position}</b>
}

export function Formation({data}: {data: Briefing}) {
  const shape = formationName[data.formation]
  const people = data.starters.map(id=>data.players.find(p=>p.id===id)).filter((p): p is SquadMember => !!p)
  let n = 0
  const lines = [1, ...(shape || '2-3-2').split('-').map(Number)].map(count=>{
    const line = people.slice(n, n+count)
    n += count
    return line
  })
  return <section className="ls-panel ls-lineup">
    <PanelTitle title={data.saved ? '首发阵容' : '预计首发'} extra={<strong>{shape || '—'}</strong>} to="/team/tactics" link="战术板"/>
    {people.length === 8 && shape ? <div className="ls-pitch">
      <svg viewBox="0 0 400 320" aria-hidden="true" preserveAspectRatio="none" className="ls-lines">
        <g stroke="currentColor" strokeWidth="1.5" fill="none">
          <rect x="12" y="6" width="376" height="308" /><path d="M12 160h376M100 6v54h200V6M150 6v20h100V6M100 314v-54h200v54M150 314v-20h100v20"/>
          <circle cx="200" cy="160" r="43"/><circle fill="currentColor" cx="200" cy="160" r="2"/>
          <path d="M165 60q35 30 70 0M165 260q35-30 70 0M12 18q12 0 12-12M376 6q0 12 12 12M12 302q12 0 12 12M376 314q0-12 12-12"/>
        </g>
      </svg>
      {lines.reverse().map((line, index)=><div key={index}>{line.map(p=>
        <Link key={p.id} to={'/team/players/'+p.id} title={p.name+' · '+p.position+' · '+p.rating} aria-label={p.name}>
          <Face player={p}/>
          <span>{p.name.split(' ')[0]}</span>
        </Link>)}</div>)}
    </div> : <div className="ls-state">现有阵容不足 8 人，请检查球员名单。<Link to="/team/players" className="ls-button">查看名单</Link></div>}
  </section>
}

export function Table({data}: {data: Briefing}) {
  return <section className="ls-panel ls-standings">
    <PanelTitle title={data.league.name} link="完整积分榜" to="/leagues"/>
    {data.standings.length ? <table aria-label="本季联赛积分榜">
      <thead><tr><th>排名</th><th>俱乐部</th><th>场次</th><th>胜</th><th>平</th><th>负</th><th>净胜球</th><th>积分</th></tr></thead>
      <tbody>{data.standings.map(row=>{
        const own = row.club.id === data.club.id
        return <tr key={row.club.id} data-own={own}>
          <td>{row.played ? row.rank : '–'}</td>
          <td><Link to={own ? '/team' : '/teams/'+row.club.id}><ClubCrest club={row.club} size={23}/>{row.club.name}</Link></td>
          <td>{row.played}</td><td>{row.won}</td><td>{row.drawn}</td><td>{row.lost}</td>
          <td>{row.gd > 0 ? '+'+row.gd : row.gd}</td><td>{row.points}</td>
        </tr>
      })}</tbody>
    </table> : <p className="ls-state">本季积分榜尚未公布</p>}
  </section>
}

export function Affairs({data}: {data: Briefing}) {
  const missing = data.players.filter(p=>['INJURED','SUSPENDED'].includes(p.status.toUpperCase()))
  const expiry = data.players.filter(p=>p.end === data.season.number)
  const items = [
    { to:'/team/players', icon: Users, name:'一线队', value:missing.length ? missing.length+' 人伤停' : data.players.length+' 人', warn: missing.length > 0 },
    { to:'/training', icon: Zap, name:'今日训练', value:data.planned ? '已安排' : '查看计划' },
    { to:'/team/players', icon: Shield, name:'本季合同到期', value:expiry.length+' 人', warn: expiry.length > 0 },
    { to:'/transfer/my-offers', icon: Transfer, name:'待处理报价', value:data.pending_offers+' 份', warn: data.pending_offers > 0 },
  ]
  return <section className="ls-panel ls-affairs">
    <PanelTitle title="俱乐部事务" to="/mail" link={'收件箱'+(data.unread ? '（'+data.unread+'）':'')}/>
    {items.map(({name, to, icon: Icon, value, warn})=>
      <Link className="ls-task" key={name} to={to}>
        <Icon width={20} height={20}/>{name}<span data-warn={warn}>{value}</span><ChevronRight width={15} height={15}/>
      </Link>)}
    <div className="ls-letters">
      {data.messages.length ? data.messages.slice(0,2).map(m=>
        <Link key={m.id} to={'/mail?id='+m.id}><Mail width={18} height={18}/><span>{m.subject}</span></Link>
      ) : <Link to="/mail"><Mail width={20} height={20}/>暂无未读邮件</Link>}
    </div>
  </section>
}
