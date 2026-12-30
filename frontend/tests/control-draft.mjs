// Two independent manager sessions on a disposable, already-running local trial.
import {chromium} from 'playwright'
import assert from 'node:assert/strict'

const url = new URL(process.argv[2])
assert.equal(url.origin, 'http://127.0.0.1:28715')
assert.ok(url.searchParams.has('trial'))
const browser = await chromium.launch()
const button = (page,name) => page.getByRole('button',{name,exact:true})
const errors=[]
let posts=0
async function manager(width) {
  const page=await browser.newPage({baseURL:url.origin,viewport:{width,height:910},hasTouch:true})
  page.setDefaultTimeout(30000)
  page.on('pageerror',e=>errors.push(e.message))
  page.on('request',r=>{if(r.method()==='POST' && r.url().endsWith('/control')) posts++})
  await page.goto('/login')
  await page.getByPlaceholder('请输入邮箱地址').fill('human@lightning.dev')
  await page.getByPlaceholder('请输入密码').fill('human_password')
  const ready=page.waitForResponse(r=>r.url().endsWith('/teams/my-team/briefing')&&r.status()===200)
  await page.locator('button[type=submit]').click()
  await ready
  await page.goto(url.href)
  await button(page,'指挥').click()
  await page.locator('.cast-levels').first().waitFor()
  return page
}
try {
  const a=await manager(390)
  const b=await manager(757)
  const pick=async (p,row)=>{
    const choice=p.locator('.cast-levels').nth(row).locator('button:enabled[aria-pressed=false]').first()
    const name=await choice.getAttribute('aria-label')
    await choice.click()
    return button(p,name)
  }
  const saved=await pick(a,0)
  await button(a,'数据').click()
  await button(a,'指挥').click()
  assert.equal(await saved.getAttribute('aria-pressed'),'true')
  await pick(b,1)
  await button(b,'核对指令').click()
  await button(b,'确认下达').click()
  const discard=button(a,'放弃草稿，读取最新安排')
  await discard.waitFor()
  assert.equal(await saved.getAttribute('aria-pressed'),'true')
  assert.ok(await saved.isDisabled())
  assert.ok(await a.locator('.cast-send .ls-action').isDisabled())
  await discard.click()
  await discard.waitFor({state:'detached'})
  assert.equal(await saved.getAttribute('aria-pressed'),'false')
  assert.equal(posts,1)
  assert.deepEqual(errors,[])
  console.log('PASS: retained draft across tabs, refused stale submission, discarded only on request, one real order.')
}finally{
  await browser.close()
}
