import assert from 'node:assert/strict'
import { chromium } from 'playwright-core'
import { preview } from 'vite'

export async function launchBrowser() {
  const channel = process.env.E2E_BROWSER || 'msedge'
  try {
    return await chromium.launch({ channel, headless: true })
  } catch (error) {
    throw new Error(`Cannot launch browser "${channel}". Install it and check E2E_BROWSER.`, { cause: error })
  }
}

// Existing Compose demos use E2E_URL. Isolated Go tests supply only a loopback API.
export async function webURL(t) {
  if (process.env.E2E_URL) {
    assert.ok(['127.0.0.1', 'localhost'].includes(new URL(process.env.E2E_URL).hostname))
    return process.env.E2E_URL
  }
  assert.equal(new URL(process.env.API_PROXY_TARGET).hostname, '127.0.0.1')
  const server = await preview({ preview: { host: '127.0.0.1', port: 0 } })
  t.after(() => server.close())
  return 'http://127.0.0.1:' + server.httpServer.address().port
}
