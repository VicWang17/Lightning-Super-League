import { artwork } from './artwork'
import type { Line } from './commentary'

export interface Showing {
  line:Line
  at:number
  recent:Map<string,number>
}

// Coalesce a catch-up packet to one picture. Within the newest action
// (e.g. header, shot, goal) the result takes priority over the build-up.
export function candidate(lines:Line[],hz:number,speed=1) {
  let best:Line|undefined
  const latest=lines[lines.length-1]
  // A save can be followed by a dozen ordinary passes before the minimum
  // display time of the previous image has elapsed in a fast trial.
  const window=hz*Math.max(1.2,1.6*speed)
  for(let i=lines.length-1;i>=0;i--) {
    const line=lines[i]
    if(latest.tick!=null && line.tick!=null && latest.tick-line.tick>Math.max(window,30*hz)) break
    if(!line.cut || !artwork(line)) continue
    if(!best) {
      best=line
      if(line.kind==='end') break
    } else if(line.cut.rank>best.cut!.rank && (latest.tick!-line.tick!)<=window) {
      best=line
    }
  }
  return best
}

export function delayFor(line:Line,current:Showing|undefined,hz:number,now:number,speed=1) {
  if(!line.cut || (current && line.seq<=current.line.seq)) return
  const {rank,shot}=line.cut
  if(rank===5 || line.kind==='end') return 0
  // Hold a shot briefly for a goal, save or rebound. Cancel it if the
  // result arrives first, without slowing down the score or the commentary.
  const settle=rank>=4 && line.kind!=='penalty'?0:480
  if(!current) return settle
  if(rank<4) {
    const last=current.recent.get(artwork(line)!)
    if(last!=null && (line.tick??0)-last<Math.max(15*60,120*speed)*hz) return
  }
  let hold=rank>=4?1400:rank===3?3600:rank===2?8000:15000
  if(rank<4 && current.line.cut!.rank===5) hold=Math.max(8500,hold)
  if(rank<=2 && current.line.cut!.shot===shot) hold=22000
  return Math.max(settle,hold-(now-current.at))
}

export function show(line:Line,previous:Showing|undefined,at:number):Showing {
  const recent=new Map(previous?.recent)
  recent.set(artwork(line)!,line.tick??0)
  return {line,recent,at}
}
