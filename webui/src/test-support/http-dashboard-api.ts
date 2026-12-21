import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { apps, configs, events } from '../../e2e/mocks/http'
import { json, mountWithRoutes, notFound, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// The HTTP data of the mock dashboard API (e2e/mocks/http.ts) for component tests.
export { apps, events }

// Same answer as the operation `httpWebhooks` of e2e/mocks/http.ts (that handler isn't exported):
// the operations of the webhooks of an API, filtered by `name` and `method`. Keep the two in line.
function answerWebhooks(url: URL) {
  const serviceName = url.pathname.match(/^\/api\/services\/http\/([^/]+)\/webhooks$/)?.[1]
  if (!serviceName) {
    return undefined
  }
  const service = apps.find(a => a.name === decodeURIComponent(serviceName))
  if (!service) {
    return notFound()
  }
  const name = url.searchParams.get('name')
  const method = url.searchParams.get('method')
  const operations = (service.webhooks ?? [])
    .filter(w => !name || w.name === name)
    .flatMap(w => w.operations)
    .filter(o => !method || o.method.toLowerCase() === method.toLowerCase())
    .map(o => ({ deprecated: false, ...o, status: 'valid' }))
  return json(operations)
}

// The script of a webhook call is shown by the file name of its config (`getConfig`)
function answerConfig(url: URL) {
  const id = url.pathname.match(/^\/api\/configs\/([^/]+)$/)?.[1]
  if (!id) {
    return undefined
  }
  const config = configs[id as keyof typeof configs]
  return config ? json(config) : notFound()
}

export function stubDashboardFetch(data: MockEvent[] = events as MockEvent[]) {
  stubFetch(data, url => answerWebhooks(url) ?? answerConfig(url))
}

// The routes the HTTP views link to, as in src/router/index.ts.
const routes = viewlessRoutes([
  { path: '/http/services/:service', name: 'httpService' },
  { path: '/http/services/:service/paths/:endpoint(.*)*', name: 'httpEndpoint' },
  { path: '/http/services/:service/webhooks/:webhook/:method', name: 'httpWebhook' },
  { path: '/http/requests/:id', name: 'httpRequest' },
  { path: '/http/log/:service', name: 'httpServiceLog' },
  { path: '/http/log/:service/streams', name: 'httpServiceStreams' },
  { path: '/config/:id', name: 'config' },
])

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw) {
  return mountWithRoutes(routes, component, props, location)
}
