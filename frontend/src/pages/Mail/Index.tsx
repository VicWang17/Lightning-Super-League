import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api } from '../../api/client'
import { MAIL_CATEGORY_LABELS, type MailDetail, type MailListResponse, MailCategory } from '../../types/mail'
import { PageHeader } from '../../components/ui/PageHeader'
import '../../styles/mail.css'

const categories = Object.values(MailCategory)
const PAGE_SIZE = 30
const date = (value:string) => new Date(/[Z+]|-\d\d:\d\d$/.test(value) ? value : value+'Z').toLocaleString('zh-CN',{
  month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',hour12:false,timeZone:'Asia/Shanghai',
})

function linkTo(mail: MailDetail){
  const route=mail.related_url || ''
  if(!/^\/[A-Za-z0-9]/.test(route)) return
  const [path,query]=route.split('?')
  const legacy: Record<string,string>={
    '/tactics':'/team/tactics', '/training':'/training/weekly', '/finance/sponsor':'/finance/overview',
    '/league':'/leagues', '/schedule':'/match/schedule', '/contracts':'/team/players',
    '/medical':'/team/players','/season/summary':'/leagues',
  }
  if(path.startsWith('/fixtures/')) return '/match/pre?id='+encodeURIComponent(path.slice(10))
  if(path.startsWith('/matches/')) return '/match/'+encodeURIComponent(path.slice(9))
  return (legacy[path] || path)+(query?'?'+query:'')
}

export default function MailPage(){
  const [params,setParams]=useSearchParams()
  const category=categories.find(c=>c===params.get('category'))
  const unread=params.get('filter')==='unread'
  const id=params.get('id')
  const page=Math.max(0,Math.floor(Number(params.get('page'))||1)-1)
  const [list,setList]=useState<MailListResponse|null>(null)
  const [reading,setReading]=useState<MailDetail|null>(null)
  const [revision,setRevision]=useState(0)
  const [listError,setListError]=useState('')
  const [readError,setReadError]=useState('')
  const [busy,setBusy]=useState(false)
  const change=(patch: Record<string,string|null>)=>{
    const next=new URLSearchParams(params)
    Object.entries(patch).forEach(([k,v])=>v?next.set(k,v):next.delete(k))
    setParams(next)
  }
  useEffect(()=>{
    let active=true
    setListError('')
    api.getMails({category,is_read:unread?false:undefined,limit:PAGE_SIZE,offset:page*PAGE_SIZE})
      .then(res=>{
        if(!res.success || !res.data) throw new Error(res.message || '收件箱读取失败')
        if(active) setList(res.data)
      })
      .catch(err=>{if(active) setListError(err.message)})
    return ()=>{active=false}
  },[category,unread,page,revision])
  useEffect(()=>{
    let active=true
    setReadError('')
    setReading(null)
    if(!id) return
    api.getMailDetail(id).then(res=>{
      if(!res.success || !res.data) throw new Error(res.message || '这封邮件无法打开')
      if(active){
        setReading(res.data)
        setRevision(n=>n+1)
        window.dispatchEvent(new Event('club:changed'))
      }
    }).catch(err=>{if(active) setReadError(err.message)})
    return ()=>{active=false}
  },[id])
  async function mark(mailId?: string){
    if(busy) return
    setBusy(true)
    try {
      const res=mailId? await api.markMailsRead([mailId]):await api.markAllMailsRead(category)
      if(!res.success) throw new Error(res.message || '未能标记已读')
      if(!mailId && unread && page) change({page:null})
      setRevision(n=>n+1)
    }catch(e){
      setListError(e instanceof Error?e.message:'标记已读失败')
    }finally{setBusy(false)}
  }
  const target=reading && linkTo(reading)
  return <div className="postbox" data-open={!!id}>
    <PageHeader title="收件箱" action={<div className="flex gap-2 items-center">
      {list && <strong className="text-gold">{list.unread_count} 未读</strong>}
      <button className="ls-button" disabled={busy || !list?.unread_count} onClick={()=>mark()}>
        {category?'本类标为已读':'全部标为已读'}
      </button>
    </div>} />
    <nav className="post-filter" aria-label="邮件分类">
      <button aria-pressed={!category} onClick={()=>change({category:null,page:null,id:null})}>全部</button>
      {categories.map(c=><button aria-pressed={category===c} key={c} onClick={()=>change({category:c,page:null,id:null})}>
        {MAIL_CATEGORY_LABELS[c]}</button>)}
    </nav>
    <div className="post-columns">
      <section className="post-list ls-panel">
        <div className="flex items-center justify-between border-b border-line p-4 text-sm">
          <span>{list?'共 '+list.total+' 封':'邮件列表'}</span>
          <label className="flex gap-2 items-center cursor-pointer"><input type="checkbox" checked={unread}
            onChange={()=>change({filter:unread?null:'unread',page:null,id:null})}/>只看未读</label>
        </div>
        {listError ? <div role="alert" className="ls-state">{listError}<button className="ls-button" onClick={()=>setRevision(n=>n+1)}>重试</button></div>
        : !list ? <div className="ls-state">正在读取邮件…</div> : <>
          {!list.items.length && <div className="ls-state">{unread?'没有未读邮件':'没有邮件'}</div>}
          {list.items.map(m=><div className="post-item" data-current={m.id===id} key={m.id}>
            <button className="post-open" aria-current={m.id===id} onClick={()=>change({id:m.id})}>
              <span className="flex justify-between gap-2 text-xs text-dim"><span>{m.sender_name}</span><time>{date(m.created_at)}</time></span>
              <strong className={m.is_read?'text-dim':'text-ink'}>{m.subject}</strong>
              {(m.priority==='urgent' || m.priority==='high') && <span className="text-xs text-gold">重要</span>}
              {m.summary && <span className="block text-xs text-dim truncate">{m.summary}</span>}
            </button>
            {!m.is_read && <button className="post-mark" title="标为已读" aria-label={m.subject+' 标为已读'}
              disabled={busy} onClick={()=>mark(m.id)}><span/></button>}
          </div>)}
          {(page>0 || list.total>PAGE_SIZE) && <div className="flex items-center justify-between gap-3 p-3 text-sm">
            <button className="ls-button" disabled={page===0} onClick={()=>change({page:String(page),id:null})}>上一页</button>
            第 {page+1} 页
            <button className="ls-button" disabled={(page+1)*PAGE_SIZE>=list.total} onClick={()=>change({page:String(page+2),id:null})}>下一页</button>
          </div>}
        </>}
      </section>
      <section className="post-detail ls-panel">
        {id && <button className="text-ice text-sm mb-5" onClick={()=>change({id:null})}>← 返回列表</button>}
        {readError ? <div role="alert">{readError}</div> : !id ? <div className="ls-state">选择一封邮件查看内容</div>
        : !reading || reading.id!==id ? <div className="ls-state">正在打开邮件…</div> :
        <article>
          <div className="text-sm text-mint">{MAIL_CATEGORY_LABELS[reading.category]} · {reading.sender_name}</div>
          <h2 className="text-xl font-bold mt-3">{reading.subject}</h2>
          <time className="block text-dim text-sm py-3 border-b border-line">{date(reading.created_at)}</time>
          <div className="whitespace-pre-line my-5 leading-8">{reading.body}</div>
          {target && <Link className="btn-primary" to={target}>{reading.action_label||'查看详情'}</Link>}
          {reading.expires_at && <p className="text-gold mt-5 text-sm">截止时间 {date(reading.expires_at)}</p>}
          {reading.read_at && <p className="text-xs text-dim mt-5">已读于 {date(reading.read_at)}</p>}
        </article>}
      </section>
    </div>
  </div>
}
