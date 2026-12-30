import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { ArrowRight, Eye, EyeOff } from '../../components/ui/pixel-icons'
import { useAuthStore } from '../../stores/auth'
import { api } from '../../api/client'
import Entry from './Entry'

export default function Login() {
  const setUser=useAuthStore(s=>s.setUser)
  const [visible,show]=useState(false)
  const [error,notify]=useState('')
  const [busy,setBusy]=useState(false)
  const submit=async(event:FormEvent<HTMLFormElement>)=>{
    event.preventDefault()
    if(busy) return
    const fields=new FormData(event.currentTarget)
    notify('')
    setBusy(true)
    try{
      const {success,data,message}=await api.login({
        username:String(fields.get('email')).trim(),password:String(fields.get('password')),
      })
      if(success&&data) setUser(data)
      else notify(message||'登录失败，请检查邮箱和密码。')
    }catch(err){
      notify(err instanceof Error&&!/fetch|network|JSON/i.test(err.message)?err.message:'连接失败，请稍后重试。')
    }finally{
      setBusy(false)
    }
  }
  return <Entry title="经理登录">
    <form onSubmit={submit} aria-busy={busy}>
      <label htmlFor="email">邮箱地址</label>
      <input type="email" name="email" id="email" autoComplete="username" required
        autoCapitalize="none" placeholder="请输入邮箱地址" readOnly={busy}/>
      <label htmlFor="password">密码</label>
      <div className="entry-password">
        <input name="password" id="password" type={visible?'text':'password'} autoComplete="current-password" required
          placeholder="请输入密码" readOnly={busy}/>
        <button type="button" aria-pressed={visible} aria-label={visible?'隐藏密码':'显示密码'} onClick={()=>show(!visible)}>
          {visible?<EyeOff width={21} height={21}/>:<Eye width={21} height={21}/>}
        </button>
      </div>
      {error&&<div className="entry-error" role="alert">{error}</div>}
      <button type="submit" className="entry-play" disabled={busy}>{busy?'登录中…':'登录'}<ArrowRight width={20} height={20}/></button>
    </form>
    <Link className="entry-register" to="/register">新经理注册说明</Link>
  </Entry>
}
