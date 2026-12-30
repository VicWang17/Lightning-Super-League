import type {ReactNode} from 'react'
import { Link } from 'react-router-dom'
import '../../styles/entry.css'

export default function Entry({title,children}:{title:string,children:ReactNode}){
  return <main className="ls-entry entry-account">
    <div className="entry-access">
      <Link to="/" className="entry-logo"><img src="/logo.png" alt="闪电超级联赛"/></Link>
      <section className="entry-card">
        <h1>{title}</h1>
        {children}
      </section>
      <Link to="/" className="entry-back">返回主菜单</Link>
    </div>
  </main>
}
