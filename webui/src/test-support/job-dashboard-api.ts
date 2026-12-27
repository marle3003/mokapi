import type { Component } from 'vue'
import type { RouteLocationRaw, RouterHistory } from 'vue-router'
import { jobs } from '../../e2e/mocks/jobs'
import { mountWithRoutes, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// The job runs of the mock dashboard API (e2e/mocks/jobs.ts) for component tests.
export { jobs }

// `events` can be overridden to inject data the mock doesn't have.
export function stubDashboardFetch(events: MockEvent[] = jobs as unknown as MockEvent[]) {
  stubFetch(events)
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
