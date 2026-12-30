import { memo, useEffect, useMemo, useState, type CSSProperties } from 'react'
import { Camera } from 'pixelarticons/react/Camera'
import { ChevronDown } from '../../../components/ui/pixel-icons'
import type { Line } from './commentary'
import { artwork } from './artwork'
import { candidate, delayFor, show, type Showing } from './director'
import '../../../styles/close-up.css'

export function CameraMark() {
  return <Camera width={16} height={16} aria-hidden="true"/>
}

// Every frame is a past event with its own clock. Never label a previous
// highlight with the latest commentary or the current scoreboard.
export const CloseUp=memo(function CloseUp({line,collapse}:{line:Line,collapse:()=>void}) {
  const [failed,setFailed]=useState('')
  const src=artwork(line)
  if(!line.cut || !src) return null
  const {title,shot}=line.cut
  const person=!['coach','stadium','whistle','supporters','crowd','net','post'].includes(shot) && line.cut.subject
  const missing=failed===src
  const fullFrame=!!person && shot!=='header' && shot!=='goal'
  return <figure className="mc-picture" data-shot={shot} data-side={line.side} data-seq={line.seq}
    data-full={fullFrame && !missing || undefined} data-missing={missing||undefined}>
    {!missing && <div className="mc-window" key={src} style={{'--still':'url("'+src+'")'} as CSSProperties}>
      <img src={src} alt="" decoding="async" onError={()=>setFailed(src)}/>
    </div>}
    <div className="mc-bar">
      <span><CameraMark/><span className="mc-label">特写</span>{line.stamp}</span>
      <button type="button" aria-label="收起特写" title="收起特写" onClick={collapse}><ChevronDown width={20} height={20}/></button>
    </div>
    <figcaption>
      <strong>{title}</strong>
      {person && <span>{person.number ? <b>{person.number}</b> : null}{person.name}</span>}
      {missing && <span>图片暂时不可用</span>}
    </figcaption>
  </figure>
})

export function Expand({onClick}:{onClick:()=>void}) {
  return <button type="button" className="mc-expand" onClick={onClick}><CameraMark/>展开特写</button>
}

// Timers use real time even when the trial is accelerated. Keep the last
// timestamped still in place so that the feed never jumps under the pointer.
export function useDirector(lines:Line[],hz:number,speed:number) {
  const next=useMemo(()=>candidate(lines,hz,speed),[lines,hz,speed])
  const [current,set]=useState<Showing>()
  useEffect(()=>{
    if(!next) return
    const delay=delayFor(next,current,hz,performance.now(),speed)
    if(delay===undefined) return
    const publish=()=>set(show(next,current,performance.now()))
    if(!delay) {publish();return}
    const timer=window.setTimeout(publish,delay)
    return ()=>window.clearTimeout(timer)
  },[next,current,hz,speed])
  return current?.line
}
