import { type Archive, Timeline } from './Timeline'
import { TrialLink } from './live/TrialLink'
import { lazy, memo, Suspense, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api } from '../../api/client'
import { useAuthStore } from '../../stores/auth'
import { formationName, nextMatch, type Briefing } from '../../hooks/useBriefing'
import ClubCrest from '../../components/ui/ClubCrest'
import { Zap } from '../../components/ui/pixel-icons'
import { useBroadcast, useWidePitch } from './live/useBroadcast'
import { clockText, mmss, positions, sides, stages, textError, type Frame, type Meta, type Note, type Side } from './live/types'
import { CameraMark, CloseUp, Expand, useDirector } from './coverage/CloseUp'
import type { Line } from './coverage/commentary'
import { artwork } from './coverage/artwork'
import ControlBox from './live/ControlBox'
import '../../styles/live.css'

const Stadium=lazy(()=>import('./live/Stadium'))
const idPattern=/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$/

export default function LiveMatch(){
  const [params]=useSearchParams()
  const id=params.get('id')||''
  const trial=params.get('trial')||''
  const logged=useAuthStore(s=>s.isAuthenticated)
  if(!idPattern.test(id)||!idPattern.test(trial)) return <Official id={idPattern.test(id)?id:''} logged={logged}/>
  const path='/matches/'+id+'/trial/'+trial
  return <Broadcast key={path} path={path} logged={logged}/>
}

function Header({logged,speed=0,phase}:{logged:boolean,speed?:number,phase?:string}){
  const [copied,setCopy]=useState('')
  const copy=async()=>{
    try{
      await navigator.clipboard.writeText(location.href)
      setCopy('已复制链接')
    } catch {
      setCopy('请复制地址栏链接')
    }
    window.setTimeout(()=>setCopy(''),2200)
  }
  return <header className="cast-header">
    <Link className="cast-brand" to={logged?'/dashboard':'/'}><Zap width={25} height={25}/><b>闪电超级联赛</b></Link>
    {speed>0 && <div className="cast-context"><strong>{speed===1?'原速':speed+'×'}试赛</strong><span>不计积分</span></div>}
    <div className="cast-links">
      {phase && <span data-phase={phase}>{phase==='watching'?'直播中':phase==='ended'?'已结束':phase==='retrying'?'重新连接中':'接入中'}</span>}
      <button type="button" onClick={copy}>{copied||'分享'}</button>
      <Link to={logged?'/match/schedule':'/login'}>{logged?'返回赛程':'登录'}</Link>
    </div>
  </header>
}

type OfficialInfo={id:string,home_team_name:string,away_team_name:string,scheduled_at:string,status:string,
    home_score:number|null,away_score:number|null,home_logo?:string,away_logo?:string,
    engine_result?:Archive & {penalty_score?:{home:number,away:number}}}
function Official({id,logged}:{id:string,logged:boolean}){
  const [match,set]=useState<OfficialInfo>()
  const [error,warn]=useState('')
  const [attempt,retry]=useState(0)
  useEffect(()=>{
    let alive=true
    let timer=0
    async function load(){
      try {
        let fixture=id
        if(!fixture&&logged){
          const {data}=await api.get<Briefing>('/teams/my-team/briefing')
          fixture=nextMatch(data)?.id??''
        }
        if(!alive)return
        if(!fixture){warn(logged?'暂无正在进行或即将开始的比赛':'请通过完整的比赛链接入场');return}
        const {data}=await api.get<OfficialInfo>('/matches/'+fixture)
        if(!alive)return
        warn('');set(data)
        if(data.status!=='finished')timer=window.setTimeout(load,15000)
      } catch(e){ if(alive) warn(textError(e)) }
    }
    void load()
    return ()=>{alive=false;window.clearTimeout(timer)}
  },[id,logged,attempt])
  const done=match?.status==='finished'
  return <div className="cast">
    <Header logged={logged}/>
    <main className="cast-official">
      {error?<div className="ls-state" role="alert">{error}
        {(id||logged)&&<button className="ls-button" onClick={()=>{warn('');retry(x=>x+1)}}>重试</button>}</div>:
      !match?<div className="ls-state">正在读取比赛…</div>:<>
        <section className="ls-hero">
          <div className="ls-match-top"><span>{match.scheduled_at.slice(0,10)}</span>
            <span>{done?'全场结束':match.status==='scheduled'?'赛前':'等待赛果'}</span></div>
          <div className="ls-match-score">
            {(['home','away'] as const).map((k,i)=> {
              const name=match[k==='home'?'home_team_name':'away_team_name']
              return <div key={k} className="ls-match-club" style={{gridColumn:i===0?1:3,gridRow:1}}><ClubCrest club={{name,logo:match[`${k}_logo`]}} size={85}/><span>{name}</span></div>
            })}
            <div className="ls-kickoff" style={{gridColumn:2,gridRow:1}}><b>{done?match.home_score+' : '+match.away_score:match.scheduled_at.slice(11,16)}</b>
              <span>{match.engine_result?.penalty_score
                ? `点球 ${match.engine_result.penalty_score.home} – ${match.engine_result.penalty_score.away}`
                : done?'完赛比分':'开球时间'}</span></div>
          </div>
          <div className="ls-match-actions">
            {done?logged?<Link className="ls-button ls-action" to={'/match/'+match.id}>比赛详情</Link>:null:
            <TrialLink id={match.id}/>}
          </div>
        </section>
        {!done&&<p className="cast-hint">本场尚无实时画面。赛果公布后，页面将自动更新。</p>}
        {done&&match.engine_result&&<div className="mr-report"><Timeline key={match.id} result={match.engine_result}
          home={match.home_team_name} away={match.away_team_name}/></div>}
      </>}
    </main>
  </div>
}

const Notes=memo(function Notes({notes,hz,speed,hidden,hide}:{notes:Line[],hz:number,speed:number,hidden:boolean,hide:(v:boolean)=>void}){
  const [mode,choose]=useState('all')
  const [count,more]=useState(80)
  const [frozen,pause]=useState(0)
  const [selected,pick]=useState<Line>()
  const auto=useDirector(notes,hz,speed)
  const picture=selected??auto
  const view=useRef<HTMLDivElement>(null)
  const filtered=useMemo(()=>{
    const current=frozen?notes.slice(0,frozen):notes
    if(mode==='all') return current
    return current.filter(n=>n.key)
  },[mode,notes,frozen])
  const latest=()=>{pause(0);pick(undefined);more(80);if(view.current)view.current.scrollTop=0}
  return <>
    {!hidden && picture && <CloseUp line={picture} collapse={()=>{hide(true);pick(undefined)}}/>}
    {hidden && auto && <Expand onClick={()=>hide(false)}/>}
    <div className="cast-subtabs">
      <button aria-pressed={mode==='all'} onClick={()=>{choose('all');latest()}}>全部</button>
      <button aria-pressed={mode==='key'} onClick={()=>{choose('key');latest()}}>关键时刻</button>
      {(!!frozen||!!selected)&&<button onClick={latest}>回到最新{frozen>0&&notes.length>frozen?' +'+(notes.length-frozen):''}</button>}
    </div>
    <div ref={view} className="cast-scroll cast-ticker" onScroll={e=>{
      if(e.currentTarget.scrollTop>32&&!frozen) pause(notes.length)
      else if(e.currentTarget.scrollTop<2&&frozen)pause(0)
    }}>
      {filtered.slice(-count).reverse().map(n=>{
        const body=<><time>{n.stamp}</time><span>{n.text}</span></>
        return artwork(n) ? <button className="cast-event mc-link" data-kind={n.kind} data-side={n.side} key={n.seq}
          aria-pressed={!hidden&&n===picture} onClick={()=>{hide(false);pick(n);pause(notes.length)}}>
          {body}<CameraMark/></button> :
          <div className="cast-event" data-kind={n.kind} data-side={n.side} key={n.seq}>{body}</div>
      })}
      {filtered.length>count&&<button className="cast-earlier" onClick={()=>more(count+100)}>查看更早的记录</button>}
      {!filtered.length&&<p className="cast-hint">暂无记录</p>}
    </div>
  </>
})

function Stats({frame:f}:{frame:Frame}) {
  return <div className="cast-scroll cast-stat-list">
    {[['possession_ticks','控球'],['shots','射门'],['on_target','射正'],['saves','扑救'],['passes','传球'],['completed','传球成功'],['interceptions','拦截'],
      ['tackles','抢断'],['headers','争顶'],['corners','角球'],['offside','越位'],['fouls','犯规'],['yellow','黄牌'],['red','红牌'],['injuries','伤退']].map(([key,label])=>{
      const [h,a]=sides.map(s=>f.clubs[s].stats[key])
      const percent=key==='possession_ticks', total=h+a, ratio=total?Math.round(100*h/total):0
      return <div key={key}><div>
        <b>{percent?ratio+'%':h}</b><span>{label}</span><b>{percent?(total?100-ratio:0)+'%':a}</b>
      </div><div><i style={{width:ratio+'%'}}/><i style={{width:(total?100-ratio:0)+'%'}}/></div></div>
    })}
  </div>
}
function Squad({frame:f, info, notes}:{frame:Frame,info:Meta,notes:Note[]}) {
  const [team,pick]=useState<Side>(0)
  const active=f.actors.filter(a=>info.players[a.i].side===team)
  const rest=info.players.map((p,i)=>({p,i})).filter(({p,i})=>p.side===team&&!active.some(a=>a.i===i))
  const row=(i:number,playing:boolean)=>{
    const player=info.players[i]
    const last=notes.slice().reverse().find(n=>n.kind==='sub'&&n.other===i||['injury','red'].includes(n.kind)&&n.actor===i)
    return <div className="cast-line" data-side={team} key={i}>
      <b>{player.number}</b><span>{player.name}</span><small>{positions[player.position]}</small>
      <em>{playing?(f.ball.owner===i?'持球':'在场'):last?.kind==='red'?'罚下':last?.kind==='injury'?'伤退':last?'换下':'替补'}</em>
    </div>
  }
  return <>
    <div className="cast-subtabs">{sides.map(s=><button key={s} aria-pressed={s===team} onClick={()=>pick(s)}>{f.clubs[s].name}</button>)}</div>
    <div className="cast-scroll cast-roster">{active.map(a=>row(a.i,true))}{rest.map(({i})=>row(i,false))}</div>
  </>
}

function Broadcast({path,logged}:{path:string,logged:boolean}){
  const {game, frame:f, notes,lines,phase,failure,retry,samples}=useBroadcast(path)
  const [tab,show]=useState('实况')
  const wide=useWidePitch()
  const [numbers,toggle]=useState(true)
  const [textOnly,hide]=useState(false)
  const [collapsed,collapse]=useState(false)
  if(failure||!game||!f) return <div className="cast"><Header logged={logged}/><main className="ls-state">
    {failure||'正在接入比赛…'}{failure&&<button className="ls-button" onClick={retry}>重新连接</button>}
  </main></div>
  const {info,mine}=game
  const current=lines[lines.length-1]
  const ended=f.stage==='finished',mid=f.stage==='interval'
  const manager=mine!==null&&!ended&&f.stage!=='shootout'
  const currentTab=tab==='指挥'&&!manager?'实况':tab
  const render=wide&&!textOnly
  return <div className="cast">
    <Header speed={game.speed} logged={logged} phase={phase}/>
    <main className={'cast-main '+(render?'cast-with-pitch':'cast-text')}>
      <section className="cast-score">
        {sides.map(s=>{
          const club=f.clubs[s]
          return <div className="cast-team" data-side={s} key={s}>
            <ClubCrest club={club} size={58}/><div><h2>{club.name}</h2>
              <small>{s===0?'主场':'客场'}　{formationName[club.formation]??club.formation}{mine===s&&<span className="cast-mine">　我的球队</span>}</small></div>
          </div>
        })}
        <div className="cast-clock">
          <div><b>{f.score[0]}</b><span>{stages[f.stage]}<time>{mid?mmss(Math.ceil(f.interval/info.hz),1):clockText(f,info.hz)}</time></span><b>{f.score[1]}</b></div>
          {(f.stage==='shootout'||f.result==='penalties')&&<strong>点球 {f.penalties.join(' : ')}</strong>}
        </div>
      </section>
      {phase==='retrying' && <div role="alert" className="cast-interrupt">连接中断，画面已暂停。正在恢复比赛并补发解说…</div>}
      {wide&&<section className="cast-tv">
        {render&&<Suspense fallback={<div className="cast-stage">正在搭建球场…</div>}>
          <Stadium {...{info,samples,numbers}} speed={game.speed}/>
        </Suspense>}
        <div className="cast-switch-view">
          <span data-side="0"><i/>{f.clubs[0].name} {f.direction===1?'→':'←'}</span>
          <span data-side="1"><i/>{f.clubs[1].name} {f.direction===1?'←':'→'}</span>
          {render&&<button aria-pressed={numbers} onClick={()=>toggle(!numbers)}>{numbers?'隐藏号码':'显示号码'}</button>}
          <button onClick={()=>hide(!textOnly)}>{render?'文字模式':'返回球场'}</button>
        </div>
      </section>}
      <div className="cast-latest" data-kind={current?.kind} data-side={current?.side}>
        <time>{current?.stamp}</time><span>{current?.text??'接收解说中…'}</span>
      </div>
      <aside className="cast-side">
        <div className="cast-tabs">{['实况','数据','阵容',...(manager?['指挥']:[])].map(name=>
          <button key={name} type="button" aria-pressed={currentTab===name} onClick={()=>show(name)}>{name}</button>)}
        </div>
        {currentTab==='实况'?<Notes notes={lines} hz={info.hz} speed={game.speed} hidden={collapsed} hide={collapse}/>:currentTab==='数据'?<Stats frame={f}/>:
          currentTab==='阵容'?<Squad info={info} frame={f} notes={notes}/>:null}
        {manager&&<div style={{display:currentTab==='指挥'?'contents':'none'}}>
          <ControlBox path={path} frame={f} info={info} online={phase==='watching'} visible={currentTab==='指挥'}/>
        </div>}
      </aside>
    </main>
  </div>
}
