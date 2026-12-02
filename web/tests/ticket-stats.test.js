import assert from 'node:assert/strict'
import test from 'node:test'
import { chromium } from 'playwright-core'
import { preview } from 'vite'

// Called from TestTicketStatsHTTP with an isolated API, signed session and known fixture.
test('admin cards share one aggregate request per filter scope', { timeout: 60000 }, async t => {
  assert.ok(process.env.B2_TEST_TOKEN)
  assert.equal(new URL(process.env.API_PROXY_TARGET).hostname, '127.0.0.1')
  const server = await preview({ preview: { host: '127.0.0.1', port: 0 } })
  t.after(() => server.close())
  const browser = await chromium.launch({ channel: process.env.E2E_BROWSER || 'msedge' })
  t.after(() => browser.close())
  const page = await browser.newPage()
  await page.addInitScript(token => sessionStorage.setItem('supportflow.session', token), process.env.B2_TEST_TOKEN)
  const stats = [], pages = []
  page.on('request', req => {
    const url = new URL(req.url())
    if (url.pathname.endsWith('/admin/ticket-stats')) stats.push(url.search)
    if (url.pathname === '/api/v1/tickets') pages.push(url.searchParams)
  })
  const waitCount = (state, count) => page.waitForFunction(([state, count]) =>
    document.querySelector('.status-card.' + state + ' strong')?.textContent === count, [state, String(count)])
  await page.goto('http://127.0.0.1:' + server.httpServer.address().port + '/tickets')
  await waitCount('open', 1)
  assert.deepEqual(stats, [''])
  assert.equal(pages.length, 1)
  const loaded = page.waitForResponse(r => new URL(r.url()).searchParams.get('status') === 'closed')
  await page.locator('.status-card.closed').click()
  await loaded
  assert.deepEqual(stats, [''])
  // Hold a real response until the next scope has completed.
  let release, held
  const gate = new Promise(resolve => { release = resolve })
  const pending = new Promise(resolve => { held = resolve })
  const delayed = '**/admin/ticket-stats?category=billing'
  await page.route(delayed, async route => {
    const response = await route.fetch()
    held()
    await gate
    await route.fulfill({ response })
  })
  const category = page.locator('select').filter({ has: page.locator('option[value=billing]') })
  await category.selectOption('billing')
  await pending
  await category.selectOption('technical')
  await waitCount('closed', 1)
  const oldDone = page.waitForEvent('requestfinished', r => r.url().endsWith('/ticket-stats?category=billing'))
  release()
  await oldDone
  await waitCount('resolved', 0)
  assert.deepEqual(stats, ['', '?category=billing', '?category=technical'])
  await page.route('**/admin/ticket-stats?*unassigned=true', route => route.fulfill({ status: 500, json: {} }))
  const failed = page.waitForResponse(r => r.status() === 500)
  await page.locator('select').filter({ has: page.locator('option[value=unassigned]') }).selectOption('unassigned')
  await failed
  await waitCount('open', '—')
  assert.equal(pages.some(params => params.get('page_size') === '1'), false)
})
