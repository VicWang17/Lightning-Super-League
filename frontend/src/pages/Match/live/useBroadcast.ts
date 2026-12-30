import { useEffect, useRef, useState } from 'react'
import api from '../../../api/client'
import { transcript, type Line } from '../coverage/commentary'
import { livePlay, teamNames } from '../coverage/events'
import { apiRoot, type Frame, type Note, type Packet, type Sample, type Snapshot, textError } from './types'

export function useBroadcast(path:string) {
  const [game,setGame] = useState<Snapshot>()
  const [frame,setFrame] = useState<Frame>()
  const [notes,setNotes] = useState<Note[]>([])
  const [lines,setLines] = useState<Line[]>([])
  const [phase,setPhase] = useState<'loading'|'watching'|'retrying'|'ended'>('loading')
  const [failure,setFailure] = useState('')
  const [attempt,setAttempt] = useState(0)
  const samples = useRef<Sample[]>([])
  const retry = () => setAttempt(x=>x+1)
  useEffect(()=>{
    let alive = true, stream:EventSource|undefined, retryTimer:number|undefined
    let cursor=0, lastTick=-1, lastPaint=0, lastSeq=-1, lastStage=''
    const all:Note[]=[]
    samples.current=[]
    setPhase('loading')
    setFailure('')
    setFrame(undefined)
    setNotes([])
    setLines([])
    setGame(undefined)
    let calls:ReturnType<typeof transcript>
    const connect = (snapshot:Snapshot) => {
      if (!alive) return
      stream = new EventSource(apiRoot + path + '/feed?after='+cursor)
      const resume = () => {
        stream?.close()
        setPhase('retrying')
        window.clearTimeout(retryTimer)
        retryTimer=window.setTimeout(()=>connect(snapshot),1250)
      }
      stream.onerror=()=>{ if (alive) resume() }
      stream.onmessage=event=>{
        if(!alive) return
        let packet:Packet
        try {packet=JSON.parse(event.data)} catch {resume();return}
        const {frame:next,events}=packet
        if(next.tick<lastTick || next.seq<cursor) {resume();return}
        // Validate the whole packet before advancing the cursor. Otherwise a
        // broken packet could leave part of the commentary invisible on retry.
        const fresh=events.filter(n=>n.seq>cursor)
        if (fresh.some((n,i)=>n.seq!==cursor+i+1 || n.tick>next.tick) || cursor+fresh.length!==next.seq) {
          resume()
          return
        }
        for(const note of fresh) {
          all.push(note)
          calls.append(livePlay(note,snapshot.info))
          cursor=note.seq
        }
        const now=performance.now()
        if(lastTick!==next.tick){
          samples.current.push({frame:next, received:now})
          if(samples.current.length>6) samples.current.shift()
        }
        const done=next.stage==='finished'
        if(fresh.length || next.seq!==lastSeq) {
          setNotes(all.slice())
          setLines(calls.lines.slice())
        }
        // Stream motion goes to the renderer. Avoid rebuilding long lists on every frame.
        if(now-lastPaint>=220 || lastStage!==next.stage || next.seq!==lastSeq || done) {
          setFrame(next)
          lastPaint=now
          lastStage=next.stage
          lastSeq=next.seq
        }
        lastTick=next.tick
        setPhase(done?'ended':'watching')
        if(done) stream?.close()
      }
    }
    const controller = new AbortController()
    api.get<Snapshot>(path,{signal:controller.signal}).then(({data})=>{
      if(!alive) return
      setGame(data)
      setFrame(data.frame)
      calls=transcript(teamNames(data.frame),data.info.pitch,data.info.match_id)
      connect(data)
    }).catch(e=>{if(alive)setFailure(textError(e))})
    return ()=>{alive=false;controller.abort();stream?.close();window.clearTimeout(retryTimer)}
  },[path,attempt])
  return {game,frame,notes,lines,phase,failure,retry,samples}
}

// Mobile uses the same score/time feed but never downloads the 3D module.
export function useWidePitch() {
  const [wide, set] = useState(false)
  useEffect(()=>{
    const media=window.matchMedia('(min-width: 700px) and (pointer:fine), (min-width: 1100px)')
    const sync=()=>set(media.matches)
    sync()
    media.addEventListener('change',sync)
    return ()=>media.removeEventListener('change',sync)
  },[])
  return wide
}
