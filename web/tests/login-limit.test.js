import test from 'node:test'
import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { launchBrowser, webURL } from './browser.js'

const outage = process.env.E2E_LOGIN_OUTAGE === '1'
test(outage ? 'login503: Redis 停机提示' : 'login429: 限流等待秒数', async t => {
  assert.equal(process.env.E2E_LOCAL_MOCK, '1')
  const baseURL = await webURL(t)
  const browser = await launchBrowser()
  t.after(() => browser.close())
  const page = await browser.newPage({ baseURL })
  await page.goto('/login')
  await page.getByLabel('邮箱').fill(randomUUID() + '@example.test')
  await page.getByLabel('密码').fill(randomUUID())
  if (outage) {
    const [res] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/auth/login'),
      page.getByRole('button', { name: '登录', exact: true }).click(),
    ])
    assert.equal(res.status(), 503)
    await page.locator('.auth-form').getByText('登录服务暂不可用，请稍后再试。', {exact:true}).waitFor()
    return
  }
  const limit = Number(process.env.E2E_ACCOUNT_LIMIT || 5)
  assert.ok(Number.isInteger(limit) && limit > 0)
  for (let i = 0; i <= limit; i++) {
    const [res] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/auth/login'),
      page.getByRole('button', { name: '登录', exact: true }).click(),
    ])
    assert.equal(res.status(), i === limit ? 429 : 401)
    if (i === limit) {
      const wait = Number(res.headers()['retry-after'])
      assert.ok(Number.isInteger(wait) && wait > 0)
      await page.locator('.auth-form').getByText(`登录尝试过于频繁，请在 ${wait} 秒后再试。`, {exact:true}).waitFor()
    }
  }
})
