import { clockText, mmss, type Frame, type Meta, type Note, type Pair } from '../live/types'

// Only fields available to spectators. Historical records can be as sparse
// as a bare string. Never fill them in from today's squad or the final score.
type Person = { id?: string, name: string, number?: number, position?:string, side?:number }
type Score = { home:number, away:number }
export interface ArchiveEvent {
  id?:number
  minute?:number
  kind?:string
  type?:string
  clock_ticks?:number
  added_ticks?:number
  tick?:number
  stage?:string
  team?:string
  player_id?:string
  player_name?:string
  player_number?:number
  player2_id?:string
  player2_name?:string
  player2_number?:number
  opponent_id?:string
  opponent_name?:string
  opponent_number?:number
  result?:string
  zone?:string
  narrative?:string
  detail?:string
  score?:Score
  penalty_score?:Score
  own_goal?:boolean
  spot?:[number,number,number]
  milestones?:string[]
}
export interface Archive {
  match_id?:string
  hz?:number
  events?:ArchiveEvent[]
  narratives?:string[]
  player_stats?:{player_id:string, team:string, position?:string}[]
}
export interface Play {
  seq:number
  stamp:string
  kind:string
  side:number
  raw:string
  player?:Person
  other?:Person
  stage?:string
  tick?:number
  spot?:[number,number,number]
  restart?:string
  flight?:string
  score?:Pair<number>
  own?:boolean
  firstTime?:boolean
  legacy?:ArchiveEvent
}

export function livePlay(n:Note, info:Meta):Play {
  const player = info.players[n.actor]
  return {
    seq:n.seq, stamp:clockText(n,info.hz), kind:n.kind, side:n.side, raw:n.text,
    player, other:info.players[n.other], stage:n.stage, tick:n.tick, spot:n.spot,
    restart:n.restart, flight:n.flight, score:n.score, firstTime:n.one_touch,
    own:n.kind==='goal' && !!player && player.side!==n.side,
  }
}

const aliases:Record<string,string> = {
  yellow_card:'yellow', red_card:'red', substitution:'sub', woodwork:'post',
  kickoff:'start', kick_off:'start', half_time:'half', halftime:'half',
  fulltime:'end', full_time:'end', added_time:'added', throw_in:'throw',
  keeper_save:'save', minor_injury:'injury', major_injury:'injury',
  penalty_shootout:'shootout', own_goal:'goal', shot_block:'block',
}
const sideOf = (team?:string) => team==='home'?0:team==='away'?1:-1

export function archivedPlays(r:Archive, teams:Pair<string>):Play[] {
  const roster = new Map(r.player_stats?.map(p=>[p.player_id,p]))
  const evs = r.events ?? []
  if (!evs.some(e=>e.narrative) && r.narratives?.length) {
    return r.narratives.map((raw,i)=>({seq:i+1,stamp:'',kind:'',side:-1,raw}))
  }
  return evs.map((e,i)=>{
    const type = e.type?.toLowerCase() ?? ''
    const kind = e.kind || aliases[type] || type
    const own = e.own_goal || type==='own_goal'
    // In the older engine "team" can mean possession AFTER a failed duel.
    // A confirmed participant is a better source for the player's shirt.
    const actor = e.player_id ? roster.get(e.player_id) : undefined
    const actorSide = sideOf(actor?.team)
    const team = sideOf(e.team)
    const explicit = team>=0 ? team : teams[0]===teams[1] ? -1 : teams.findIndex(t=>t && t===e.team)
    let side = explicit
    if (!e.kind && actorSide>=0) side = own ? 1-actorSide : actorSide
    else if (!e.kind && (own || e.result==='fail' || e.result==='missed')) side = -1
    const other = e.player2_name ? {name:e.player2_name,id:e.player2_id,number:e.player2_number}
      : e.opponent_name ? {name:e.opponent_name,id:e.opponent_id,number:e.opponent_number} : undefined
    const stamp = e.clock_ticks!=null && r.hz
      ? mmss(e.clock_ticks,r.hz)+(e.added_ticks?' +'+mmss(e.added_ticks,r.hz):'')
      : e.minute!=null ? mmss(Math.round(e.minute*60),1) : ''
    // The legacy engine attaches career notes to the attempt. Voice those
    // notes with the corresponding goal when the separate goal is present.
    let legacy=e.kind ? undefined : e
    const prev=evs[i-1],next=evs[i+1]
    if(legacy && e.result==='goal' && e.milestones && next?.type==='goal' && next.player_id===e.player_id)
      legacy={...e,milestones:undefined}
    if(legacy && kind==='goal' && prev?.result==='goal' && prev.milestones && prev.player_id===e.player_id)
      legacy={...e,milestones:prev.milestones,player2_name:prev.player2_name}
    return {
      seq:e.id || i+1, stamp, kind, side, raw:e.narrative || '', other, own,
      player:e.player_name?{id:e.player_id,name:e.player_name,number:e.player_number,position:actor?.position,
        side:actorSide>=0?actorSide:undefined}:undefined,
      stage:e.stage, tick:e.tick, spot:e.spot, restart:e.detail,
      score:e.score?[e.score.home,e.score.away]:undefined,
      flight:kind==='save' && type==='save' ? 'shot' : undefined,
      firstTime:kind==='receive' && (e.narrative?.endsWith('顺势做球') || e.narrative?.endsWith('迎球直接打门')),
      legacy,
    }
  })
}

export function teamNames(f:Frame):Pair<string> {
  return [f.clubs[0].name,f.clubs[1].name]
}
