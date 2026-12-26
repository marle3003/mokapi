// @vitest-environment node
import net from 'node:net'
import { afterEach, describe, expect, it, vi } from 'vitest'
import playwright from './playwright.config.ts'
import config from './vite.config.ts'

afterEach(() => vi.unstubAllEnvs())

describe('proxy of the dev server', () => {
  // a lookup of "localhost" sometimes got stuck until the next one, and the dashboard kept loading for 5 s
  it('reaches Mokapi through an IP address, not through a host name', () => {
    vi.stubEnv('MOKAPI_DASHBOARD_API', undefined)

    const target = new URL(config({ mode: 'dashboard' }).server.proxy['/api'])

    expect(net.isIP(target.hostname), target.href).toBe(4)
    expect(target.port).toBe('8090')
  })
})

describe('servers of the Playwright tests', () => {
  // the lookup of "localhost" got stuck in the Playwright process as well, where route.fetch() loads from these URLs.
  // The project demo-dashboard runs against a Mokapi of its own.
  it('are used through an IP address, not through a host name', () => {
    const urls = [
      playwright.use.baseURL,
      ...playwright.projects.filter(p => p.name !== 'demo-dashboard').flatMap(p => [p.use.baseURL, ...p.use.storageState.origins.map(o => o.origin)]),
      ...playwright.webServer.map(s => s.url),
    ].filter(Boolean)

    expect(urls.filter(url => !net.isIP(new URL(url).hostname))).toEqual([])
  })
})
