import { Link } from 'react-router-dom'
import Entry from './Entry'

export default function Register() {
  return <Entry title="新经理注册">
    <p className="entry-closed">注册暂未开放。已有经理账号可直接登录。</p>
    <Link to="/login" className="entry-play">前往登录</Link>
  </Entry>
}
