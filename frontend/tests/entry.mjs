// Local entry regression. No email, registration or external service calls.
import {chromium} from 'playwright'
import {mkdir} from 'node:fs/promises'
import assert from 'node:assert/strict'
const dir=process.env.LSL_REPORTS||'../.cache/entry'
const baseURL=process.env.LSL_SITE||'http://127.0.0.1:28715'
assert.equal(new URL(baseURL).hostname,'127.0.0.1')
const browser=await chromium.launch()
await mkdir(dir,{recursive:true})
try{
 for (const [width,height] of [[1440,900],[390,844],[320,660],[812,375]]) {
  const page=await browser.newPage({baseURL,viewport:{width,height}})
  page.setDefaultTimeout(9000)
  const errors=[]
  const shot=async name=>{
   await page.evaluate(()=>document.fonts.ready)
   await page.screenshot({path:dir+'/'+width+'-'+name+'.png',fullPage:true})
   assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
  }
  page.on('pageerror',e=>errors.push(String(e)))
  await page.goto('/')
  await page.waitForLoadState('networkidle')
  await shot('home')
  await page.getByRole('button',{name:'玩法说明'}).click()
  await page.getByRole('dialog').waitFor()
  await shot('guide')
  await page.keyboard.press('Escape')
  await page.getByRole('link',{name:'进入游戏'}).click()
  await page.getByRole('button',{name:'登录',exact:true}).waitFor()
  await shot('login')
  await page.getByText('新经理注册说明').click()
  await shot('register')
  await page.getByText('前往登录').click()
  await page.goto('/match/schedule')
  const email=page.getByPlaceholder('请输入邮箱地址'),password=page.getByPlaceholder('请输入密码')
  await email.fill('human@lightning.dev')
  await password.fill('invalid')
  await page.getByRole('button',{name:'显示密码'}).click()
  assert.equal(await password.getAttribute('type'),'text')
  await page.getByRole('button',{name:'隐藏密码'}).click()
  assert.equal(await password.getAttribute('type'),'password')
  await page.locator('button[type=submit]').click()
  await page.getByText('邮箱或密码错误').waitFor()
  await password.fill('human_password')
  await page.locator('button[type=submit]').click()
  await page.waitForURL('**/match/schedule')
  assert.deepEqual(errors,[])
  console.log('PASS',width,height)
  await page.close()
 }
}finally{await browser.close()}
