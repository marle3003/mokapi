import type { Component } from 'vue'
import type { RouteLocationRaw, RouterHistory } from 'vue-router'
import { config, jobs } from '../../e2e/mocks/jobs'
import { json, mountWithRoutes, notFound, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// The job runs and the configs of the scripts of the mock dashboard API (e2e/mocks/jobs.ts) for component tests.
export { config as configs, jobs }

// Like the operations `configs`, `config` and `configData` of e2e/mocks/dashboard.ts (the handlers aren't exported), for the
// configs of the scripts that start the jobs. The source comes with its file name in the header. Keep them in line.
function answerConfigs(url: URL) {
  if (url.pathname === '/api/configs') {
    return json(Object.values(config))
  }
  const [, id, data] = url.pathname.match(/^\/api\/configs\/([^/]+)(\/data)?$/) ?? []
  if (!id) {
    return undefined
  }
  const found = config[id as keyof typeof config]
  if (!found) {
    return notFound()
  }
  return data
    ? Promise.resolve(new Response(found.data, { headers: { 'Content-Disposition': `inline; filename="${found.filename}"` } }))
    : json(found)
}

// `events` can be overridden to inject data the mock doesn't have.
export function stubDashboardFetch(events: MockEvent[] = jobs as unknown as MockEvent[]) {
  stubFetch(events, answerConfigs)
}

// The routes the job views link to, as in src/router/index.ts.
const routes = viewlessRoutes([
  { path: '/jobs', name: 'jobs' },
  { path: '/jobs/:id', name: 'job' },
  { path: '/timeline', name: 'timeline' },
  { path: '/config/:id', name: 'config' },
])

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw = '/jobs', attached = false, history?: RouterHistory) {
  return mountWithRoutes(routes, component, props, location, attached, history)
}
