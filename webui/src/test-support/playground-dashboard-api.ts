import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { vi } from 'vitest'
import { events } from '../../e2e/mocks/dashboard-data'
import { events as playgroundEvents, eventIds, lines, outputOf, script, scripts } from '../../e2e/mocks/playground'
import { json, mountWithRoutes, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// The playground data of the mock dashboard API (e2e/mocks/playground.ts) for component tests.
export { eventIds, lines, script, scripts }

// Same answers as the operations `getPlaygroundScripts`, `runPlaygroundScript`, `stopPlaygroundScript` and
// `getPlaygroundOutput` of e2e/mocks/playground.ts, which share the list and the output with it. Like there, no state is kept:
// PUT echoes the source as a running script of the next run. The event that a line links to is
// an event of the mock (HTTP, Kafka, job), which the stub of the events answers, like the events that only the playground output links to.
function answerPlayground(url: URL, init?: RequestInit) {
  if (url.pathname === '/api/playground/scripts') {
    return json(scripts)
  }
  const [, name, output] = url.pathname.match(/^\/api\/playground\/scripts\/([^/]+)(\/output)?$/) ?? []
  if (!name) {
    return undefined
  }
  if (output) {
    const answer = outputOf(decodeURIComponent(name), Number(url.searchParams.get('since') ?? 0))
    return answer ? json(answer) : Promise.resolve(new Response('not found', { status: 404 }))
  }
  if (init?.method === 'DELETE') {
    return Promise.resolve(new Response(null, { status: 204 }))
  }
  return json({ name: decodeURIComponent(name), source: JSON.parse(String(init?.body)).source, status: 'running', run: script.run + 1 })
}

// `data` can be overridden to inject events the mock doesn't have.
export function stubDashboardFetch(data: MockEvent[] = [...events, ...playgroundEvents] as MockEvent[]) {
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

// The routes the playground links to, as in src/router/index.ts: the event of a line is shown by its full view (request, message, job run).
// The demo has routes of its own, their names end with `-demo`.
const routes = viewlessRoutes([
  { path: '/playground', name: 'playground' },
  { path: '/playground/:name', name: 'playgroundScript' },
  { path: '/playground', name: 'playground-demo' },
  { path: '/playground/:name', name: 'playgroundScript-demo' },
  { path: '/http/requests/:id', name: 'httpRequest' },
  { path: '/http/requests/:id', name: 'httpRequest-demo' },
  { path: '/kafka/messages/:id', name: 'kafkaMessage' },
  { path: '/kafka/messages/:id', name: 'kafkaMessage-demo' },
  { path: '/jobs/:id', name: 'job' },
  { path: '/jobs/:id', name: 'job-demo' },
])

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw = '/playground') {
  return mountWithRoutes(routes, component, props, location)
}
