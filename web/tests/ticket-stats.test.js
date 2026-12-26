import assert from 'node:assert/strict'
import test from 'node:test'
import { launchBrowser, webURL } from './browser.js'

// Called from TestTicketStatsHTTP with an isolated API, signed session and known fixture.
async function openCards(t) {
  assert.ok(process.env.B2_TEST_TOKEN)
  const base = await webURL(t)
  const browser = await launchBrowser()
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
  await page.goto(base + '/tickets')
  await waitCount('open', 1)
  const category = page.locator('select').filter({ has: page.locator('option[value=billing]') })
  return { page, stats, pages, waitCount, category }
}

test('filters: 统计卡片筛选与请求范围', { timeout: 60000 }, async t => {
  const { page, stats, pages, waitCount, category } = await openCards(t)
  assert.deepEqual(stats, [''])
  assert.equal(pages.length, 1)
  const loaded = page.waitForResponse(r => new URL(r.url()).searchParams.get('status') === 'closed')
  await page.locator('.status-card.closed').click()
  await loaded
  assert.deepEqual(stats, [''])
  await category.selectOption('billing')
  await waitCount('closed', 0)
  await waitCount('resolved', 1)
  assert.deepEqual(stats, ['', '?category=billing'])
  await page.route('**/admin/ticket-stats?*unassigned=true', route => route.fulfill({ status: 500, json: {} }))
  const failed = page.waitForResponse(r => r.status() === 500)
  await page.locator('select').filter({ has: page.locator('option[value=unassigned]') }).selectOption('unassigned')
  await failed
  await waitCount('open', '—')
  assert.equal(pages.some(params => params.get('page_size') === '1'), false)
})

test('stale: 旧响应不得覆盖新筛选结果', { timeout: 60000 }, async t => {
  const { page, stats, waitCount, category } = await openCards(t)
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
  await category.selectOption('billing')
  await pending
  await category.selectOption('technical')
  await waitCount('closed', 1)
  await waitCount('resolved', 0)
  const oldDone = page.waitForEvent('requestfinished', r => r.url().endsWith('/ticket-stats?category=billing'))
  release()
  await oldDone
  // Let the delayed XHR and Vue updates finish before checking both scopes' distinct counts.
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))))
  assert.equal(await page.locator('.status-card.resolved strong').textContent(), '0')
  assert.equal(await page.locator('.status-card.closed strong').textContent(), '1')
  assert.deepEqual(stats, ['', '?category=billing', '?category=technical'])
})
