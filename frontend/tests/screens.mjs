// Usage: run against an isolated, seeded local world with the API proxy running.
// Never pass a remote host or a manager account with actual personal data.
import { chromium } from 'playwright'
import assert from 'node:assert/strict'
import { mkdir, writeFile } from 'node:fs/promises'

const baseURL = process.env.LSL_SITE || 'http://127.0.0.1:28715'
const url = new URL(baseURL)
assert.equal(url.hostname, '127.0.0.1')
assert.equal(url.protocol, 'http:')
const dir = process.env.LSL_REPORTS || '../.cache/screens'
await mkdir(dir, {recursive: true})
const browser = await chromium.launch({channel:process.env.LSL_BROWSER_CHANNEL || undefined})
const page = await browser.newPage({baseURL})
page.setDefaultTimeout(10000)
let problems=[]
page.on('pageerror', err=>problems.push(err.message.slice(0,175)))
page.on('response', res=>{
  if(res.status()>=400) problems.push(res.status()+' '+new URL(res.url()).pathname)
})
const summary = []
async function screen(route,width) {
  problems = []
  await page.goto(route,{waitUntil:'domcontentloaded'})
  await page.waitForLoadState('networkidle')
  await page.evaluate(()=>document.fonts.ready)
  const state = await page.evaluate(()=>{
    const main = document.querySelector('main') || document.body
    const get = el=>el.innerText?.trim().replace(/\s+/g,' ') || ''
    const copy=get(main)
    const preview = copy.slice(0,88)
    const errors = copy.match(/.{0,10}(?:加载失败|读取失败|获取失败|请求失败|无法加载|无法读取|未能加载|[Oo]bject Object|Unexpected Application Error|发生错误|暂未开发|敬请期待|undefined|NaN).{0,25}/g)||[]
    const overflow=document.documentElement.scrollWidth-document.documentElement.clientWidth
    const images=[...main.querySelectorAll('img')].filter(im=>im.complete && !im.naturalWidth).length
    const wide=[...main.querySelectorAll('*')].filter(e=>e.clientWidth && e.scrollWidth>e.clientWidth+12 && getComputedStyle(e).overflowX==='visible' && e.getBoundingClientRect().right>innerWidth)
      .map(el=>el.className.toString().slice(0,60)).slice(0,3)
    return {preview,errors,overflow,images,wide}
  })
  if (route.startsWith('/dashboard')) {
    assert.ok(await page.getByRole('link',{name:'赛前准备'}).count() || await page.getByText(/暂无下一场比赛|进入比赛/).count())
  }
  if (!state.preview) problems.push('empty')
  if (state.overflow>1) problems.push('overflow '+state.overflow)
  if (state.images) problems.push('broken images '+state.images)
  if (state.errors.length) problems.push(...state.errors)
  if(new URL(page.url()).pathname==='/login') problems.push('unexpected login')
  const result={route,width,...state,problems:[...new Set(problems)]}
  summary.push(result)
  if (result.problems.length) console.log(width,route,result.problems.join(', ').slice(0,190))
  if (process.env.LSL_SCREENSHOTS) await page.screenshot({ path: dir+'/'+width+'-'+route.slice(1).replaceAll('/','-').replaceAll('?','-')+'.png' })
  await writeFile(dir+'/routes.json',JSON.stringify(summary,null,2)+'\n')
}
try {
  await page.goto('/login')
  await page.getByPlaceholder('请输入邮箱地址').fill('human@lightning.dev')
  await page.getByPlaceholder('请输入密码').fill('human_password')
  const dataReady=page.waitForResponse(res=>res.url().endsWith('/teams/my-team/briefing')&&res.status()===200)
  await page.locator('button[type=submit]').click()
  const {data} = await (await dataReady).json()
  const p='/team/players/'+data.players[0].id
  const active=data.fixtures.find(f=>f.status==='scheduled')
  const last=data.fixtures.filter(f=>f.status==='finished').at(-1)
  const rival=data.standings.find(r=>r.club.id!==data.club.id)
  const routes=[
    '/dashboard','/team','/team/players',p,p+'/history',p+'/transfers',p+'/growth','/teams/'+rival.club.id,
    '/team/tactics','/training/weekly','/training/calendar','/training/fatigue','/training/progress',
    '/match/pre','/match/schedule','/match/live','/match/post',active && '/match/'+active.id,last && '/match/'+last.id,
    '/leagues','/leagues/all','/leagues/'+data.league.id,'/cups','/cups/all','/competitions',
    '/transfer/market','/transfer/free-market','/transfer/my-listings','/transfer/my-offers',
    '/transfer/public-offers','/transfer/history','/transfer/watchlist','/youth/academy','/youth/growth',
    '/youth/rookie-market','/world','/mail','/finance/overview','/finance/income','/finance/expense','/finance/budget'
  ].filter(Boolean)
  for(const width of (process.env.LSL_WIDTHS || '1440,390').split(',').map(Number)){
    await page.setViewportSize({width,height:width>800?950:844})
    for(const route of routes) {
      if (process.env.LSL_PATH && !new RegExp(process.env.LSL_PATH).test(route)) continue
      await screen(route,width)
    }
  }
  const failures=summary.filter(s=>s.problems.length)
  console.log(summary.length,'views,',failures.length,'with errors')
  assert.ok(summary.length)
  assert.equal(failures.length,0)
} finally {
  await browser.close()
}
