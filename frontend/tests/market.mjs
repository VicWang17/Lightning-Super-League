import assert from 'node:assert/strict'
import { chromium } from 'playwright'
import { createServer } from 'vite'

const target = new URL(process.env.VITE_API_URL).origin
process.env.VITE_API_URL = '/api/v1'
const server = await createServer({
  server: { host: '127.0.0.1', port: 0, strictPort: false, proxy: { '/api': { target, changeOrigin: true } } },
})
await server.listen()
const baseURL = server.resolvedUrls.local[0]
const browser = await chromium.launch({ channel: process.env.LSL_BROWSER_CHANNEL || undefined })
const page = await browser.newPage({ baseURL, viewport: { width: 1440, height: 960 } })
page.setDefaultTimeout(15000)
const errors = []
page.on('pageerror', error => errors.push(error.message))
page.on('response', r => { if (r.status() >= 500) errors.push(r.url()) })
const clickOffer = name => page.locator('.fresh-roster-row', { hasText: name }).getByRole('button', { name: '签约' }).click()
const confirm = page.getByRole('button', { name: '确认签约' })
const capture = async name => {
  if (process.env.LSL_SCREENSHOTS) await page.screenshot({ path: process.env.LSL_SCREENSHOTS + '/' + name + '.png' })
}
try {
  await page.goto('/login?redirect=/transfer/free-market')
  await page.getByPlaceholder('请输入邮箱地址').fill('manager@example.com')
  await page.getByPlaceholder('请输入密码').fill('browser-test')
  await page.locator('button[type=submit]').click()
  await clickOffer('林远')
  await confirm.waitFor()
  assert(await confirm.isDisabled())
  await page.getByText(/至少需保留/).waitFor()
  await capture('blocked')
  await page.getByRole('button', { name: '取消' }).click()
  await clickOffer('陈星')
  await confirm.waitFor()
  assert(await confirm.isEnabled())
  await capture('preview')
  await confirm.click()
  await page.getByText('签约成功', { exact: true }).waitFor()
  await capture('signed')
  await page.reload()
  await page.getByText('林远', { exact: true }).waitFor()
  assert.equal(await page.getByText('陈星', { exact: true }).count(), 0)
  assert.deepEqual(errors, [])
} catch (error) {
  console.error(await page.locator('body').innerText(), errors)
  await capture('failure')
  throw error
} finally {
  await browser.close()
  await server.close()
}
