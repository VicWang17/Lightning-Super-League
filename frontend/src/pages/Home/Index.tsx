import { useRef } from 'react'
import { Link } from 'react-router-dom'
import { useIsAuthenticated } from '../../stores/auth'
import { ArrowRight, Cancel } from '../../components/ui/pixel-icons'
import '../../styles/entry.css'

export default function Home() {
  const logged=useIsAuthenticated()
  const guide=useRef<HTMLDialogElement>(null)
  return <main className="ls-entry ls-start">
    <div className="entry-center">
      <h1><img className="entry-title" src="/title.png" alt="闪电超级联赛"/></h1>
      <div className="entry-menu">
        <Link className="entry-play" to={logged?'/dashboard':'/login'}>
          {logged?'继续执教':'进入游戏'} <ArrowRight width={23} height={23}/>
        </Link>
        <button type="button" className="entry-guide" onClick={()=>guide.current?.showModal()}>玩法说明</button>
      </div>
    </div>
    <div className="entry-bottom">八人制足球经理</div>
    <dialog ref={guide} className="entry-card entry-handbook" aria-labelledby="guide-title">
      <header><h2 id="guide-title">玩法说明</h2>
        <button type="button" aria-label="关闭说明" onClick={()=>guide.current?.close()}><Cancel width={24} height={24}/></button></header>
      <dl>
        <dt>排出八人首发</dt>
        <dd>在更衣室查看位置和体能，去战术板排出一名门将和七名场上球员。</dd>
        <dt>安排训练</dt>
        <dd>按周安排球队的训练与休息。比赛密集时，留意球员的疲劳和伤病。</dd>
        <dt>经营俱乐部</dt>
        <dd>在转会市场寻找合适的球员，签约前先核对工资和俱乐部余额。</dd>
        <dt>跟进比赛日</dt>
        <dd>从主看台进入赛前准备。赛后可在赛程中复盘进球、球员表现和比赛数据。</dd>
      </dl>
      <Link className="entry-play" to={logged?'/dashboard':'/login'}>{logged?'返回主看台':'经理登录'}<ArrowRight width={21} height={21}/></Link>
    </dialog>
  </main>
}
