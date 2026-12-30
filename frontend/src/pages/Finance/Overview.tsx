import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import api from '../../api/client'
import { FinanceTabs } from '../../components/finance/FinanceTabs'
import { ClubScreen, money } from '../../hooks/useBriefing'
import '../../styles/finance.css'

type FinanceData=Awaited<ReturnType<typeof api.getFinanceOverview>>['data']
const health:Record<string,string>={A:'优秀',B:'健康',C:'紧张',D:'危险'}
const source:Record<string,string>={broadcast:'转播收入',sponsor:'商业赞助',season_ticket:'赛季套票',
  match_bonus:'比赛奖金',cup_prize:'杯赛奖金',league_prize:'联赛排名奖',transfer:'球员转会',other:'其他',
  wage:'球员工资',youth:'青训投入',medical:'医疗',penalty:'罚金'}

function Flow({data,income}: {data:FinanceData,income:boolean}){
  const details=income?data.income_breakdown:data.expense_breakdown
  const entries=Object.entries(details).map(([key,v])=>({key,value:Number(v)})).filter(e=>e.value>0)
    .sort((a,b)=>b.value-a.value)
  const total=Number(income?data.total_income:data.total_expense)
  const label=income?'收入':'支出'
  const difference=Math.round(total*100)-entries.reduce((sum,e)=>sum+Math.round(e.value*100),0)
  return <section className="balance-flow ls-panel" data-income={income}>
    <Link className="balance-head" to={income?'/finance/income':'/finance/expense'}>
      <span>赛季{label}</span><span className="text-ice text-sm">明细 →</span>
    </Link>
    <strong className={income?'text-mint':'text-alarm'}>{money(total)}</strong>
    <div className="balance-graph">{entries.map(({key,value},i)=>
      <div key={key} data-order={i} style={{width:100*value/total+'%'}} title={(source[key]||'其他')+' '+money(value)}/>)}</div>
    {!entries.length && <p className="text-dim text-sm">暂时没有{label}记录</p>}
    {entries.map(({key,value},i)=><div className="balance-entry" key={key}>
      <i data-order={i}/><span>{source[key]||'其他'}</span>
      <span className="text-dim">{(100*value/total).toFixed(1)}%</span><strong>{money(value)}</strong>
    </div>)}
    {difference!==0 && <p role="alert" className="text-alarm">分类与合计相差 {money(difference/100)}，请核对流水。</p>}
  </section>
}

export default function FinanceOverview(){
  return <ClubScreen>{club=><Overview key={club.club.id+club.season.id} team={club.club.id} season={club.season.id} day={club.season.day} />}</ClubScreen>
}

function Overview({team,season,day}: {team:string,season:string,day:number}){
  const [data,setData]=useState<FinanceData|null>(null)
  const [error,setError]=useState('')
  const [retry,setRetry]=useState(0)
  useEffect(()=>{
    let active=true
    setError('')
    api.getFinanceOverview(team,season).then(res=>{
      if(!res.data || !res.success) throw new Error(res.message||'无法读取财务数据')
      if(active) setData(res.data)
    }).catch(e=>{if(active) setError(e.message)})
    return ()=>{active=false}
  },[team,season,day,retry])
  if(error || !data) return <section className="ls-panel ls-state">
    {error||'正在读取财务数据…'}{error && <button className="ls-button" onClick={()=>setRetry(i=>i+1)}>重试</button>}
  </section>
  const net=(Math.round(Number(data.total_income)*100)-Math.round(Number(data.total_expense)*100))/100
  const cap=data.wage_cap_info
  const pct=Number(cap.wage_cap)>0?Number(cap.wage_bill)/Number(cap.wage_cap)*100:0
  return <div className="balance-page">
    <FinanceTabs />
    <section className="balance-strip ls-panel">
      <div><span>俱乐部余额</span><strong className="text-gold">{money(data.current_balance)}</strong></div>
      <div><span>本季净收支</span><strong className={net>=0?'text-mint':'text-alarm'}>{net>0?'+':''}{money(net)}</strong></div>
      <div><span>财务评级</span><strong>{data.financial_health} <small>{health[data.financial_health]}</small></strong></div>
    </section>
    <div className="balance-pair">
      <Flow data={data} income />
      <Flow data={data} income={false}/>
    </div>
    <section className="balance-pay ls-panel">
      <div className="balance-head"><h2>工资压力</h2>
        <span className={pct>=100?'text-alarm':pct>90?'text-gold':'text-mint'}>{pct.toFixed(1)}%</span>
      </div>
      <div className="balance-graph"><div style={{width:Math.min(100,pct)+'%',background:pct>=100?'var(--alarm)':pct>90?'var(--gold)':'var(--mint)'}}/></div>
      <div className="balance-head text-sm text-dim">
        <span>季薪 {money(cap.wage_bill)}</span><span>工资参考线 {money(cap.wage_cap)}</span>
      </div>
      {pct>90 && <p className="text-gold mt-4 text-sm">工资占比偏高，签约前请检查剩余额度。</p>}
    </section>
  </div>
}
