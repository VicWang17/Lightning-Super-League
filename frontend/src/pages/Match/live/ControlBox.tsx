import { useCallback, useEffect, useRef, useState } from 'react'
import api from '../../../api/client'
import { tacticFields } from '../../../components/tacticFields'
import { formationName } from '../../../hooks/useBriefing'
import { mmss, positions, textError, type Control, type Frame, type Meta, type Order, type Receipt } from './types'

type Props = {path:string, info:Meta, frame:Frame, online:boolean, visible:boolean}
const halfOnly = new Set(['playmaker_focus','marking_strategy','offside_trap'])
const newKey = () => crypto.randomUUID()

const identity = (c:Control) => [c.revision,c.stage,c.slots.join(',')].join('/')

export default function ControlBox({path,info,frame,online,visible}:Props) {
  const [current, set] = useState<Control>()
  const [draft, pin] = useState<Control>()
  const [problem, warn] = useState('')
  const [last, setLast] = useState<string>()
  const [sending, busy] = useState(false)
  const [ack, notice] = useState<Receipt>()
  const [failed, retry] = useState<Order>()
  const serial = useRef(0)
  const refresh = useCallback(async()=>{
    const n = ++serial.current
    try {
      const {data}= await api.get<Control>(path+'/control')
      if(n!==serial.current) return
      set(data)
      warn('')
    } catch (err) {
      if(n===serial.current) warn(textError(err))
    }
  },[path])
  useEffect(()=>{
    if (!visible) return
    void refresh()
    const timer=window.setInterval(refresh,1600)
    return ()=>{++serial.current;window.clearInterval(timer)}
  },[refresh,frame.stage,visible])
  const send=async(order:Order)=>{
    if(sending) return
    busy(true)
    setLast(order.key)
    notice(undefined)
    retry(undefined)
    try{
      const result=await api.post<Receipt>(path+'/control',order)
      notice(result.data)
      if (result.data.state !== 'error') pin(undefined)
    }catch(err) {
      const message=textError(err)
      notice({revision:order.revision,state:'error',submitted:frame.tick,message})
      if(/network|fetch|连接|重试|写入|中断/i.test(message)) retry(order)
    }finally{
      await refresh()
      busy(false)
    }
  }
  if(!current) return <div className="cast-hint">{problem||'读取本队战术…'}</div>
  const status=last ? current.receipts[last] ?? ack : ack
  // A newer lineup may invalidate the draft. Keep its original context for
  // inspection, never silently submit it on top of another device's changes.
  const stale = draft != null && identity(draft) !== identity(current)
  const board = stale ? draft : current
  return <div className="cast-control">
    {problem && <p className="cast-alert" role="alert">{problem}</p>}
    {status && <div role="status" className={'cast-receipt '+status.state}>{status.message}
      {failed && !current.receipts[failed.key] && <button type="button" disabled={sending} onClick={()=>send(failed)}>重试同一指令</button>}
    </div>}
    {stale && <div className="cast-alert" role="alert">场上安排已更新。下方是未提交的旧草稿。
      <button type="button" className="ls-button" onClick={()=>pin(undefined)}>放弃草稿，读取最新安排</button>
    </div>}
    <Board key={identity(board)} current={board} {...{info,frame}} pin={pin}
      enabled={!stale&&!problem&&online&&!sending&&current.stage===frame.stage} send={send}/>
  </div>
}

function Board({current:c, info, frame, enabled, send, pin}:{
  pin:(value: Control|undefined)=>void
  current: Control, info:Meta, frame:Frame, enabled:boolean, send:(order:Order)=>void
}) {
  const mid=c.stage==='interval'
  const pending=c.pending
  const [tab,show]=useState<'tactics'|'subs'|'formation'>('tactics')
  const [settings,change]=useState({...c.tactics,...pending?.tactics})
  const [shape,chooseShape]=useState(pending?.formation??c.formation)
  const [subs,setSubs]=useState(pending?.subs??[])
  const [arrange,reorder]=useState(c.slots)
  const [activeSlot,select]=useState<number>()
  const [confirm,ask]=useState(false)
  const [exit,setOut]=useState('')
  const [enter,setIn]=useState('')
  const squad=info.players.filter(p=>p.side===c.side)
  const byId=(id:string)=>squad.find(p=>p.id===id)
  const describe=(id:string)=>{
    const p=byId(id)
    return p ? `${p.number} ${p.name} · ${positions[p.position]??p.position} · ${c.fitness[id]}%` : '空位'
  }
  // The private request can be newer than the last public frame.
  const remaining = Math.max(0,c.remaining-Math.max(0,frame.tick-c.tick))
  const locked=remaining>0&&!pending&&!mid
  const available=3-c.used-subs.length
  const starters=c.slots.filter(id=>!!id&&!subs.some(ch=>ch.out===id))
  const bench=squad.filter(p=>c.status[p.id]==='bench'&&!subs.some(ch=>ch.in===p.id)&&(exit!==c.slots[0]||p.position==='GK'))
  const slots=arrange.map(id=>subs.find(s=>s.out===id)?.in??id)
  const values=Object.fromEntries(Object.entries(settings).filter(([k,v])=>v!==c.tactics[k]))
  const moved=arrange.some((id,i)=>id!==c.slots[i])
  const changed=!!Object.keys(values).length || !!subs.length || moved || shape!==c.formation
  const complete=(!pending && changed) || (!!pending && (
    JSON.stringify({...c.tactics,...pending.tactics})!==JSON.stringify(settings) ||
    JSON.stringify(subs)!==JSON.stringify(pending.subs??[]) || moved || shape!==c.formation))
  const editing = complete || !!exit || activeSlot!==undefined
  const [initial] = useState(c)
  useEffect(()=>{pin(editing ? initial : undefined)}, [editing,initial,pin])
  const assign=(i:number)=>{
    if(i===0||!slots[i]) return
    if(activeSlot===undefined){select(i);return}
    const next=[...arrange]
    ;[next[activeSlot],next[i]]=[next[i],next[activeSlot]]
    reorder(next)
    select(undefined)
  }
  const transmit=()=>{
    if(!complete || !enabled || locked) return
    if(!confirm){ask(true);return}
    send({key:newKey(),revision:c.revision,tactics:values,subs,formation:shape!==c.formation?shape:undefined,
          order:moved?slots:undefined})
    ask(false)
  }
  const cooldown=mmss(Math.ceil(remaining/info.hz),1)
  const times=mid?'中场立即执行':pending?'死球前可改令':locked?'冷却剩余 '+cooldown:'下一次死球执行'
  return <>
    <div className="cast-order-meta"><span>{times}</span><span>已换 {c.used} / 3</span></div>
    <div className="cast-subtabs">{(['tactics','subs','formation'] as const).map((name,i)=>
      <button key={name} type="button" aria-pressed={tab===name} onClick={()=>show(name)}>{['战术','换人','阵型'][i]}</button>)}</div>
    <div className="cast-scroll cast-orders">
      {tab==='tactics' && <fieldset disabled={locked||!enabled}>
        {tacticFields.map(field=>{
          const {key:k,label,left,right,max}=field
          const limit=mid?2:1
          const fixed=halfOnly.has(k)&&!mid
          const val=settings[k]
          return <div key={k} className={'cast-slider '+(fixed?'cast-mid-only':'')}>
            <div><b>{label}</b><small>{fixed?'仅中场':left+' — '+right}</small></div>
            <div className="cast-levels">{Array.from({length:max+1},(_,v)=>
              <button type="button" key={v} aria-label={label+' 第'+(v+1)+'档'} aria-pressed={val===v}
                data-saved={c.tactics[k]===v} title={label+' 第'+(v+1)+'档'}
                disabled={fixed||Math.abs(v-c.base[k])>limit}
                onClick={()=>{change({...settings,[k]:v});ask(false)}}>{v+1}</button>
            )}</div>
          </div>
        })}
        <p className="cast-hint">下划线标记当前档位。{mid?'中场可相对赛前调整两档。':'比赛中最多偏离本半场基准一档。'}</p>
      </fieldset>}
      {tab==='subs' && <fieldset disabled={locked||!enabled}>
        {subs.map(s=><div className="cast-switch" key={s.out}><span>↓ {byId(s.out)?.name}　↑ {byId(s.in)?.name}</span>
          <button type="button" onClick={()=>{setSubs(subs.filter(x=>x.out!==s.out));ask(false)}}>移除</button></div>)}
        {available>0&&starters.length ? <>
          <label>换下<select value={exit} onChange={e=>{setOut(e.target.value);setIn('');ask(false)}}>
            <option value="">选择场上球员</option>{starters.map(id=><option value={id} key={id}>{describe(id)}</option>)}
          </select></label>
          <label>换上<select disabled={!exit} value={enter} onChange={e=>setIn(e.target.value)}>
            <option value="">{bench.length?'选择替补球员':'没有符合条件的替补'}</option>
            {bench.map(p=><option key={p.id} value={p.id}>{describe(p.id)}</option>)}
          </select></label>
          <button className="ls-button" type="button" disabled={!enter||!exit} onClick={()=>{
            setSubs([...subs,{out:exit,in:enter}]);setOut('');setIn('');ask(false)
          }}>加入换人安排</button>
          <p className="cast-hint">体能百分比仅本队可见。每场可换三人，包含自动换人和伤退。</p>
        </> : <p className="cast-hint">本场换人名额已用完</p>}
      </fieldset>}
      {tab==='formation'&&<fieldset disabled={!mid||!enabled}>
        <p className="cast-hint">{mid?'选择两名场上球员交换位置，门将保持原位。':'中场休息时可以换阵和交换位置。'}</p>
        <label>场上阵型<select value={shape} onChange={e=>{chooseShape(e.target.value);ask(false)}}>
          {Object.entries(formationName).map(([k,name])=><option value={k} key={k}>{name}</option>)}
        </select></label>
        <div className="cast-shape">
          {['1',...formationName[shape].split('-')].map((n,idx,arr)=>{
            const start=arr.slice(0,idx).reduce((sum,k)=>sum+Number(k),0)
            return <div key={idx}>{slots.slice(start,start+Number(n)).map((id,j)=>
              <button key={j} disabled={idx===0||!id} title={describe(id)} aria-pressed={start+j===activeSlot}
                onClick={()=>{assign(start+j);ask(false)}}>{byId(id)?.number??'—'}</button>
            )}</div>
          }).reverse()}
        </div>
        {slots.map((id,j)=><button type="button" key={j} className="cast-slot" disabled={!j||!id}
         aria-pressed={j===activeSlot} onClick={()=>{assign(j);ask(false)}}>{describe(id)}</button>)}
      </fieldset>}
    </div>
    <div className="cast-send">
      {confirm&&<div className="cast-review">
        {tacticFields.filter(f=>f.key in values).map(f=><span key={f.key}>{f.label} {c.tactics[f.key]+1} → {values[f.key]+1}</span>)}
        {subs.map(s=><span key={s.out}>{byId(s.out)?.name} → {byId(s.in)?.name}</span>)}
        {shape!==c.formation&&<span>阵型 {formationName[c.formation]} → {formationName[shape]}</span>}
        {moved&&<span>门将起，后场至前场　{slots.map(id=>byId(id)?.number??'—').join(' · ')}</span>}
        {!changed&&pending&&<span>取消此前的待执行调整</span>}
        <p>{mid?'中场调整立即生效。':pending?'整批替换待执行安排，冷却从首次提交计时。':'下一次死球执行，提交起冷却五分钟。'}</p>
      </div>}
      <div>
        {confirm&&<button className="ls-button" onClick={()=>ask(false)}>返回</button>}
        <button type="button" className="ls-button ls-action" disabled={!enabled||locked||!complete}
          onClick={transmit}>{locked?'冷却 '+cooldown:confirm?'确认下达':pending?'修改待执行安排':'核对指令'}</button>
      </div>
    </div>
  </>
}
