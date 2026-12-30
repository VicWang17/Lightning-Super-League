import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../../../api/client'

export function TrialLink({id}:{id:string}){
  const [active,set]=useState<{trial:string;speed:number}|null>()
  const [down,warn]=useState(false)
  useEffect(()=>{
    let alive=true
    const load=()=>api.get<{trial:string;speed:number}|null>('/matches/'+id+'/trial')
      .then(({data})=>{if(alive){set(data);warn(false)}})
      .catch(()=>{if(alive)warn(true)})
    void load()
    const interval=window.setInterval(load,15000)
    return ()=>{alive=false;window.clearInterval(interval)}
  },[id])
  if(down) return <span className="cast-alert">试赛服务连接中断</span>
  return active?<Link className="ls-button ls-action" to={'/match/live?id='+id+'&trial='+active.trial}>
    观看{active.speed===1?'原速':active.speed+' 倍速'}试赛 · 不计积分
  </Link>:null
}
