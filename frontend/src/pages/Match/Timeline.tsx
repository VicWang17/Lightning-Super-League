import { useMemo, useRef, useState } from 'react'
import { CameraMark, CloseUp, Expand } from './coverage/CloseUp'
import { archivedPlays, type Archive } from './coverage/events'
import { transcript, type Line } from './coverage/commentary'
import { artwork } from './coverage/artwork'
import '../../styles/report.css'

export type { Archive } from './coverage/events'

const step = 50

export function Timeline({result,home,away}:{result:Archive,home:string,away:string}) {
  const entries = useMemo(()=>{
    const calls = transcript([home,away],undefined,result.match_id)
    for (const play of archivedPlays(result,[home,away])) calls.append(play)
    return calls.lines
  },[result,home,away])
  const markers = useMemo(()=>entries.filter(e=>e.key), [entries])
  const [onlyKey, filter] = useState(markers.length>0)
  const [page, go] = useState(0)
  const [selected, choose] = useState<Line>()
  const [collapsed, collapse] = useState(false)
  const panel = useRef<HTMLElement>(null)
  const list = onlyKey ? markers : entries
  const visible = list.slice(page*step,(page+1)*step)
  const picture = selected ?? visible.find(e=>e.kind==='goal' && artwork(e)) ?? visible.find(artwork)
  const turn = (n:number)=>{go(n);choose(undefined)}
  function reveal(line?:Line) {
    choose(line)
    collapse(false)
    requestAnimationFrame(()=>panel.current?.querySelector('figure')?.scrollIntoView({block:'nearest'}))
  }
  return <section className="ls-panel mr-feed" ref={panel} data-picture={!!picture && !collapsed}>
    <header><h2>实况</h2><div>{[true,false].map(key=><button key={String(key)} aria-pressed={onlyKey===key} disabled={key && !markers.length}
      onClick={()=>{filter(key);turn(0)}}>{key ? '关键时刻' : '全部'}</button>)}</div></header>
    {picture && (collapsed ? <Expand onClick={()=>reveal(selected)}/> : <CloseUp line={picture} collapse={()=>collapse(true)}/>)}
    {list.length>step && <select aria-label="解说区间" value={page} onChange={e=>turn(Number(e.target.value))}>
      {Array.from({length:Math.ceil(list.length/step)},(_,i)=><option key={i} value={i}>
        第 {i+1} 页　{list[i*step].stamp} – {list[Math.min(list.length,(i+1)*step)-1].stamp}</option>)}
    </select>}
    <ol key={String(onlyKey)+page} tabIndex={0}>
      {visible.map((e,i)=>{
        const content=<><time>{e.stamp}</time><span>{e.text}</span></>
        return <li key={i} data-team={['home','away'][e.side]} data-type={e.kind.toUpperCase()}>
          {artwork(e) ? <button type="button" className="mc-link" aria-pressed={!collapsed&&e===picture}
            onClick={()=>reveal(e)}>{content}<CameraMark/></button> : content}
        </li>
      })}
      {!entries.length && <li>本场没有保存解说</li>}
    </ol>
  </section>
}
