import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { vi } from 'vitest'
import { events } from '../../e2e/mocks/http'
import { lines, script } from '../../e2e/mocks/playground'
import { json, mountWithRoutes, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// The playground data of the mock dashboard API (e2e/mocks/playground.ts) for component tests.
export { lines, script }

// Same answers as the operations `getPlaygroundScripts`, `runPlaygroundScript`, `stopPlaygroundScript` and
// `getPlaygroundOutput` of e2e/mocks/playground.ts (that file exports no handlers). Like there, no state is kept:
// PUT echoes the source as a running script of the next run. Keep them in line. The event that the last line links to is
// one of the HTTP events, which the stub of the events answers.
function answerPlayground(url: URL, init?: RequestInit) {
  if (url.pathname === '/api/playground/scripts') {
    return json([script])
  }
  const [, name, output] = url.pathname.match(/^\/api\/playground\/scripts\/([^/]+)(\/output)?$/) ?? []
  if (!name) {
    return undefined
  }
  if (output) {
    const since = Number(url.searchParams.get('since') ?? 0)
    return json({ lines: lines.filter(line => line.seq > since), next: lines[lines.length - 1].seq })
  }
  if (init?.method === 'DELETE') {
    return Promise.resolve(new Response(null, { status: 204 }))
  }
  return json({ name: decodeURIComponent(name), source: JSON.parse(String(init?.body)).source, status: 'running', run: script.run + 1 })
}

// `data` can be overridden to inject events the mock doesn't have.
export function stubDashboardFetch(data: MockEvent[] = events as MockEvent[]) {
  stubFetch(data)
  const stubbed = globalThis.fetch
  vi.stubGlobal('fetch', vi.fn((input: RequestInfo | URL, init?: RequestInit) =>
    answerPlayground(new URL(String(input), 'http://localhost'), init) ?? stubbed(input, init)))
}

// What the view sent to run or stop a script: the path and the body of each PUT or DELETE.
export function scriptRequests(method: 'PUT' | 'DELETE') {
  return vi.mocked(fetch).mock.calls
    .filter(([, init]) => init?.method === method)
    .map(([input, init]) => ({ path: new URL(String(input), 'http://localhost').pathname, body: init?.body as string | undefined }))
}

// The routes the playground links to, as in src/router/index.ts: the event of a line is shown by its full view.
const routes = viewlessRoutes([
  { path: '/playground', name: 'playground' },
  { path: '/http/requests/:id', name: 'httpRequest' },
])

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw = '/playground') {
  return mountWithRoutes(routes, component, props, location)
}
