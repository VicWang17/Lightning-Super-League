import { useState } from 'react'
import type { Club } from '../../hooks/useBriefing'

// 32×36 grid. Use actual team art first. The monogram remains stable across seasons.
const strips = [
  ['#144282','#091e44','#ffce46'], ['#d93f44','#6d1632','#ffde78'],
  ['#2c9479','#083e43','#cdf7d5'], ['#387ce6','#112e6a','#fff8db'],
  ['#894ed1','#421959','#ffe09d'], ['#e96a24','#81262b','#fff1b1'],
  ['#ddecf9','#205c99','#ffbf4d'], ['#277693','#123555','#90f9e9'],
  ['#363d5a','#141b32','#ff7770'], ['#ffbf39','#7b312a','#fffbea'],
]
const signs = [
  'M16 7h8v2h-2v3h-2v3h-2v1h5v2h-2v2h-2v2h-2v2h-2v2h-2v2h-2v-4h2v-4h1v-1H9v-2h2v-3h2v-3h2V7Z',
  'M7 9h3v2h4v2h5v-2h3V9h3v7h-3v-2h-2v2h-5v2h5v2h2v3h-4v-2h-3v2h2v3h-4v-2h-2v-4H9v-3h3v-2H9v-2H7Z',
  'M15 9h2v3h2v3h6v2h-2v2h-3v3h1v3h-2v-2h-2v-1h-2v1h-2v2h-2v-3h1v-3H9v-2H7v-2h6v-3h2Z',
  'M7 11h2v2h2v2h2v-2h2v-4h2v4h2v2h2v-2h2v-2h2v5h-2v4H9v-4H7Zm3 11h12v2H10Z',
  'M6 11h4v2h4v2h2v-4h2V9h4v2h2v2h-4v3h3v-2h3v4h-3v2h-4v2h-2v3h-2v-3h-2v-2H9v-2H6v-2h5v-1H8v-2H6Z',
  'M12 8h8v3h3v3h2v5h-3v3h-3v3h-6v-3h-3v-3H7v-5h2v-3h3Zm2 5v2h-2v3h2v2h4v-2h2v-3h-2v-2Z',
]
const shield = 'M2 3h7V2h4V1h6v1h4v1h7v16h-2v5h-3v4h-3v2h-3v2h-2v2h-2v-2h-2v-2h-3v-2H7v-4H4v-5H2Z'
export default function ClubCrest({club, size = 32}: {club: Pick<Club, 'name' | 'logo'>, size?: number}) {
  const [broken, setBroken] = useState('')
  const logo = club.logo
  if (logo && broken !== logo) return <img className="ls-crest" alt="" width={size} height={size} src={logo} onError={()=>setBroken(logo)} />
  let code = 0
  for (const letter of club.name) code = (code * 31 + letter.charCodeAt(0)) >>> 0
  const bolt = /闪电杰尼/.test(club.name)
  const dragon = /赤龙/.test(club.name)
  const [kit, base, trim] = strips[bolt ? 0 : dragon ? 1 : code % strips.length]
  const sign = signs[bolt ? 0 : dragon ? 1 : (code >>> 7) % signs.length]
  return <svg width={size} height={size} className="ls-crest" viewBox="0 0 32 36" shapeRendering="crispEdges" aria-hidden="true">
    <path d={shield} fill="#050e22" stroke="#050e22" strokeWidth="2"/>
    <path d={shield} fill={trim}/>
    <path d="M4 5h6V4h4V3h4v1h4v1h6v14h-2v4h-3v4h-3v2h-3v2h-2v-2h-3v-2H9v-4H6v-4H4Z" fill={base}/>
    <path d="M6 7h5V6h4V5h2v1h4v1h5v11h-2v4h-3v3h-3v2h-4v-2h-3v-3H8v-4H6Z" fill={kit}/>
    <path d={code%2 ? 'M7 8h4v13H9v-3H7Zm14 0h4v10h-2v3h-2Z' : 'M6 16h2v-2h3v-2h3v-2h3V8h8v4h-3v2h-3v2h-3v2h-3v2h-3v2H8v-4H6Z'} fill={base} opacity=".6"/>
    <path d={sign} fillRule="evenodd" transform="translate(1 1)" fill={base} stroke={base} strokeWidth="1.5"/>
    <path d={sign} fillRule="evenodd" fill={trim}/>
    <path d="M2 3h7V2h4V1h6v1h-5v1h-4v1H3v10H2Z" fill="#fff" opacity=".8"/>
  </svg>
}

export function LeagueMark({size = 36}: {size?: number}) {
  return <svg aria-hidden="true" width={size} height={size} viewBox="0 0 36 36" shapeRendering="crispEdges">
    <path fill="#ffd359" d="M17 1h15v3h-3v4h-4v4h-3v2h9v3h-4v4h-4v4h-5v4h-4v4H9v-4h2v-4h2v-5H4v-3h3v-4h3V9h3V5h4Z"/>
    <path fill="#fff6c9" d="M17 1h15v2H19v3h-4v4h-4v4H8v4H4v-1h3v-4h3V9h3V5h4Z"/>
    <path fill="#e78a28" d="M29 14h2v3h-4v4h-4v4h-5v4h-4v4H9v-2h4v-4h4v-4h5v-4h4v-3h3Z"/>
  </svg>
}
