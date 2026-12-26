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

// Same answer as the operation `httpOperations` of e2e/mocks/http.ts (that handler isn't exported):
// the operations of an API, filtered by `path` and `method`, each with its path. Keep the two in line.
function answerOperations(url: URL) {
  const serviceName = url.pathname.match(/^\/api\/services\/http\/([^/]+)\/operations$/)?.[1]
  if (!serviceName) {
    return undefined
  }
  const service = apps.find(a => a.name === decodeURIComponent(serviceName))
  if (!service) {
    return notFound()
  }
  const path = url.searchParams.get('path')
  const method = url.searchParams.get('method')
  const operations = service.paths
    .filter(p => !path || p.path === path)
    .flatMap(p => p.operations.map(o => ({ ...o, path: p.path })))
    .filter(o => !method || o.method.toLowerCase() === method.toLowerCase())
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

// The source of a config like the operation `configData` of e2e/mocks/dashboard.ts: with its file name in the header. The
// mock sends the specification of the service, here it is a short text.
function answerConfigData(url: URL) {
  const id = url.pathname.match(/^\/api\/configs\/([^/]+)\/data$/)?.[1]
  const config = configs[id as keyof typeof configs]
  if (!config) {
    return id ? notFound() : undefined
  }
  return Promise.resolve(new Response('{"openapi":"3.0.0"}', {
    headers: { 'content-type': 'application/json', 'Content-Disposition': `inline; filename="${config.filename}"` },
  }))
}

export function stubDashboardFetch(data: MockEvent[] = events as MockEvent[]) {
  stubFetch(data, url => answerWebhooks(url) ?? answerOperations(url) ?? answerConfig(url) ?? answerConfigData(url))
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
