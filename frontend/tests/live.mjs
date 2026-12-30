// End-to-end smoke test. Use only a current, isolated trial with the sandbox manager.
import {chromium} from 'playwright'
import {mkdir, writeFile} from 'node:fs/promises'
import assert from 'node:assert/strict'

const url = new URL(process.argv[2])
assert.equal(url.hostname, '127.0.0.1')
assert.equal(url.protocol, 'http:')
assert.equal(url.pathname, '/match/live')
assert.ok(url.searchParams.get('trial'))
const dir=process.env.LSL_REPORTS||'../.cache/cast'
await mkdir(dir,{recursive:true})
const results=[]
async function test(cpu,manager,width,height,touch=false) {
 const name=width+'-'+(cpu?'cpu':'gl')+(manager?'-manager':'-guest')
 const browser=await chromium.launch({args:cpu?['--disable-webgl']:['--enable-unsafe-swiftshader']})
 try{
  const page=await browser.newPage({baseURL:url.origin,viewport:{width,height},deviceScaleFactor:1,hasTouch:touch})
  page.setDefaultTimeout(13500)
  const errors=[]
  const resources=new Set()
  page.on('pageerror',e=>errors.push(String(e)))
  page.on('response',r=>{
   if(r.status()>=400) errors.push(r.status()+' '+new URL(r.url()).pathname)
   if(/Stadium|three|ground\.ts|live\/players/.test(r.url())) resources.add(new URL(r.url()).pathname)
  })
  if(manager) {
   await page.goto('/login')
   await page.getByPlaceholder('请输入邮箱地址').fill('human@lightning.dev')
   await page.getByPlaceholder('请输入密码').fill('human_password')
   const ready=page.waitForResponse(r=>r.url().endsWith('/teams/my-team/briefing')&&r.status()===200)
   await page.locator('button[type=submit]').click()
   await ready
  }
  await page.goto(url.href,{waitUntil:'domcontentloaded'})
  await page.getByText('直播中',{exact:true}).waitFor()
  const arena=page.getByRole('img',{name:/实时三维球场/})
  const button=(name)=>page.getByRole('button',{name,exact:true})
  const shot=label=>page.screenshot({path:dir+'/'+name+label+'.png'})
  const widthCheck=async()=>assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width)
  const stamp=()=>page.locator('.cast-clock time').textContent()
  const time=await stamp()
  const start=Date.now()
  const stadium=width>=700&&!touch
  if(stadium) {
   await arena.waitFor()
   await page.waitForFunction(()=>Number(document.querySelector('.cast-stage')?.dataset.actors)>=10)
   const tick=Number(await arena.getAttribute('data-tick'))
   await page.waitForFunction(t=>Number(document.querySelector('.cast-stage')?.dataset.tick)>t+8,tick)
   const mode=await arena.getAttribute('data-renderer')
   assert.equal(mode,cpu?'software':'webgl')
  }else{assert.equal(await arena.count(),0);assert.equal(resources.size,0)}
  await page.evaluate(()=>document.fonts.ready)
  await widthCheck()
  await shot('')
  assert.equal(await button('指挥').count(),manager?1:0)
  await button('数据').click()
  await page.getByText('控球',{exact:true}).waitFor()
  await button('阵容').click()
  const players=await page.locator('.cast-line').count()
  assert.ok(players>=8)
  if(manager){
   await button('指挥').click()
   await page.getByText('进攻节奏',{exact:true}).waitFor()
   const rects=await page.locator('.cast-slider').evaluateAll(els=>els.map(el=>{const r=el.getBoundingClientRect();return [r.top,r.bottom]}))
   assert.equal(rects.length,12)
   for(let i=1;i<rects.length;i++) assert.ok(rects[i][0]>=rects[i-1][1]-.5,'sliders overlap')
   await widthCheck()
   await shot('-control')
   await button('换人').click()
   await button('阵型').click()
   await widthCheck()
  }
  await button('实况').click()
  await page.waitForFunction(t=>document.querySelector('.cast-clock time').textContent!==t,time)
  if(stadium){
   await button('隐藏号码').click()
   await button('文字模式').click()
   assert.equal(await arena.count(),0)
   await button('返回球场').click()
   await arena.waitFor()
  }
  assert.deepEqual(errors,[])
  const item={name,time,next:await stamp(),duration_ms:Date.now()-start,resources:[...resources],players,errors}
  console.log(name,time,item.next,item.duration_ms)
  results.push(item)
 }finally{await browser.close()}
}
for (const args of [[false,true,1440,940],[true,false,1280,800],[false,true,390,844,true],[false,false,320,680,true],
  [false,true,757,909],[false,false,896,414,true]]){
 await test(...args)
 await writeFile(dir+'/results.json',JSON.stringify(results,null,2)+'\n')
}
