import { useEffect, useState } from 'react'
import api from '../../api/client'
import { FinanceTabs } from './FinanceTabs'
import { ClubScreen, money } from '../../hooks/useBriefing'

type Entry = Awaited<ReturnType<typeof api.getFinanceTransactions>>['data']['items'][number]
const categories: Record<string,string> = {
  broadcast:'转播', sponsor:'赞助', match_bonus:'比赛奖金', cup_prize:'杯赛奖金', league_prize:'联赛奖金',
  wage:'工资', transfer:'转会', youth:'青训', penalty:'罚金', manual_adjustment:'其他', medical:'医疗',
  reserve_auto_cover:'准备金补足', reserve_settlement:'准备金结算',
}
type Side = 'income'|'expense'
export function Statement({direction}: {direction:Side}) {
  return <ClubScreen>{data=><Ledger key={data.club.id+direction} direction={direction} id={data.club.id} season={data.season.id} />}</ClubScreen>
}

function Ledger({direction,id,season}: {direction:Side, id:string,season:string}) {
  const [items,setItems]=useState<Entry[] | null>(null)
  const [error,setError]=useState('')
  const [revision,setRevision]=useState(0)
  const [page,setPage]=useState(0)
  const [history,setHistory]=useState(false)
  const income=direction==='income'
  const tone=income?'text-mint':'text-alarm'
  useEffect(()=>{
    let live=true
    setError('')
    setItems(null)
    setPage(0)
    async function fetch() {
      const rows: Entry[]=[]
      for (let i=1;live;i++) {
        const res=await api.getFinanceTransactions(id,{direction,season_id:history?undefined:season,page:i,page_size:100})
        if(!res.success || !res.data) throw new Error(res.message || '无法读取账目')
        rows.push(...res.data.items)
        if(i>=res.data.total_pages){
          if (rows.length!==res.data.total || new Set(rows.map(r=>r.id)).size!==res.data.total) throw new Error('账目发生变化，请重新读取')
          break
        }
      }
      if(live) setItems(rows)
    }
    fetch().catch(e=>{if(live) setError(e.message)})
    return ()=>{live=false}
  },[id,season,history,direction,revision])
  const total=(items||[]).reduce((n,r)=>n+Math.round(Number(r.amount)*100),0)/100
  return <div><FinanceTabs />
    <div className="mb-4 flex gap-2" role="group" aria-label="流水范围">
      <button className={'ls-button '+(!history?'text-gold':'')} aria-pressed={!history} onClick={()=>setHistory(false)}>本赛季</button>
      <button className={'ls-button '+(history?'text-gold':'')} aria-pressed={history} onClick={()=>setHistory(true)}>全部赛季</button>
    </div>
    {error ? <div role="alert" className="ls-panel ls-state">{error}<button className="ls-button" onClick={()=>setRevision(i=>i+1)}>重新读取</button></div>
    : !items ? <p role="status" className="ls-state">正在对账…</p> :
    <section className="ls-panel">
      <div className="flex items-center justify-between gap-3 flex-wrap px-4 py-5">
        <h2 className="font-bold">{income?'收入':'支出'}合计 <span className="text-sm text-dim">共 {items.length} 笔</span></h2>
        <strong className={'text-2xl tabular-nums '+tone}>{money(total)}</strong>
      </div>
      {!items.length && <p className="ls-state">暂无记录</p>}
      {items.slice(page*25,(page+1)*25).map(row=>
        <div key={row.id} className="flex items-center justify-between py-3 px-4 border-t border-line gap-3">
          <div className="min-w-0 break-words">
            <strong className="text-sm">{row.description || categories[row.source_type] || '收支流水'}</strong>
            <div className="text-xs text-dim mt-1">{row.created_at.slice(0,10)} · {row.extra_data?.income_type==='season_ticket'?'套票':categories[row.source_type]||'其他'}</div>
          </div>
          <div className="text-right tabular-nums shrink-0">
            <strong className={tone}>{income?'+':'−'}{money(row.amount)}</strong>
            <div className="text-xs text-dim mt-1">余额 {money(row.balance_after)}</div>
          </div>
        </div>)}
      {items.length>25 && <div className="flex gap-4 items-center justify-center p-3 border-t border-line">
        <button className="ls-button" disabled={!page} onClick={()=>setPage(page-1)}>上一页</button>
        {page+1} / {Math.ceil(items.length/25)}
        <button className="ls-button" disabled={(page+1)*25>=items.length} onClick={()=>setPage(page+1)}>下一页</button>
      </div>}
    </section>}
  </div>
}
