export type Side = 0 | 1
export type Stage = 'first'|'interval'|'second'|'extra_first'|'extra_second'|'shootout'|'finished'
export type Pair<T> = [T, T]
export type Bio = { id: string, name: string, position: string, number: number, side: Side }
export type Club = { id: string, name: string, formation: string, used: number, stats: Record<string,number> }
export type Meta = {
  match_id: string, version: string, hz: number, pitch: [number,number,number,number],
  players: Bio[], knockout: boolean,
}
export type Point = {x: number, y: number, z: number, vx: number, vy: number}
export type Actor = Point & {i:number, slot:number, angle:number, pose:string, started:number, duration:number}
export type Flight = Point & {vz:number, owner:number, kind:string}
export type Clock = { time:number, added:number, tick:number, stage:Stage }
export type Frame = Clock & {
  interval:number, direction:number, score:Pair<number>, penalties:Pair<number>,
  result?:string, winner:number, clubs:Pair<Club>, actors:Actor[], ball:Flight, seq:number,
}
export type Note = Clock & {
  seq:number, kind:string, side:number, actor:number, other:number, text:string,
  score:Pair<number>, spot:[number,number,number], restart?:string, flight?:string,
  penalty_score?:Pair<number>, one_touch?:boolean
}
export type Snapshot = {speed:number, frame:Frame, info:Meta, mine:Side | null}
export type Packet = {frame:Frame, events: Note[]}
export type Sample = {frame:Frame, received:number}
export type Order = {
  key:string, revision:number, tactics?:Record<string,number>, subs?:{out:string,in:string}[], formation?:string, order?:string[]
}
export type Receipt = {revision:number, submitted:number, state:string, message:string}
export type Control = {
  tick:number, stage:Stage, revision:number, side:Side, used:number, remaining:number,
  base:Record<string,number>, tactics:Record<string,number>, formation:string,
  pending:(Order & {submitted:number, automatic:boolean})|null, status:Record<string,string>,
  fitness:Record<string,number>, slots:string[], receipts:Record<string,Receipt>,
}
export const stages:Record<Stage,string> = {
  first:'上半场', interval:'中场', second:'下半场', extra_first:'加时上半场', extra_second:'加时下半场', shootout:'点球决胜', finished:'全场结束',
}
export function mmss(ticks:number, hz:number) {
  const seconds = Math.floor(Math.max(ticks,0) / hz)
  return [Math.floor(seconds/60), seconds%60].map(x=>String(x).padStart(2,'0')).join(':')
}
export function clockText(c:Clock,hz:number) {
  return mmss(c.time,hz) + (c.added ? ' +'+mmss(c.added,hz) : '')
}
export const sides = [0,1] as const
export const positions: Record<string,string> = { GK:'门将', DF:'后卫', MF:'中场', FW:'前锋' }
export const apiRoot:string = import.meta.env.VITE_API_URL || 'http://localhost:8000/api/v1'
export const important = new Set(['goal','red','yellow','sub','substitution','injury','penalty','penalty_result','half','end','added','start','post','shootout','formation'])
export function textError(e:unknown) {
  return e instanceof Error ? e.message : '未能连接比赛服务'
}
