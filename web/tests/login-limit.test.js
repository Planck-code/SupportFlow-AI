import test from 'node:test'
import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { chromium } from 'playwright-core'

test('登录页显示服务状态和限流等待秒数', async t => {
  const baseURL = process.env.E2E_URL
  assert.ok(baseURL && ['127.0.0.1', 'localhost'].includes(new URL(baseURL).hostname))
  assert.equal(process.env.E2E_LOCAL_MOCK, '1')
  const browser = await chromium.launch({ channel: process.env.E2E_BROWSER || 'msedge' })
  t.after(() => browser.close())
  const page = await browser.newPage({ baseURL })
  await page.goto('/login')
  await page.getByLabel('邮箱').fill(randomUUID() + '@example.test')
  await page.getByLabel('密码').fill(randomUUID())
  if (process.env.E2E_LOGIN_OUTAGE === '1') {
    const [res] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/auth/login'),
      page.getByRole('button', { name: '登录', exact: true }).click(),
    ])
    assert.equal(res.status(), 503)
    await page.locator('.auth-form').getByText('登录服务暂不可用，请稍后再试。', {exact:true}).waitFor()
    return
  }
  const limit = Number(process.env.E2E_ACCOUNT_LIMIT || 5)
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
