import type { Component } from 'vue'
import type { RouteLocationRaw, RouterHistory } from 'vue-router'
import { apps, configs, events, eventsById } from '../../e2e/mocks/http'
import { max, sum } from '../../e2e/mocks/metrics'
import { streamFormat } from '../../lib/http-stream'
import { describeConfig } from '../../e2e/mocks/helpers'
import { json, mountWithRoutes, notFound, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// The HTTP data of the mock dashboard API (e2e/mocks/http.ts) for component tests.
export { apps, events, eventsById }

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

// Like the function `hasStreamingResponse` of e2e/mocks/http.ts (not exported).
function hasStreamingResponse(operation: { method: string, responses?: { statusCode: number | string, contents?: { type: string }[] }[] }) {
  return (operation.responses ?? []).some(r => (r.contents ?? []).some(c => streamFormat(c.type) !== undefined))
}

// Same answer as the operation `serviceHttp` of e2e/mocks/http.ts (that handler isn't exported): the service with its paths,
// each operation with its counters, and the webhooks. Keep the two in line.
function answerService(url: URL) {
  const name = url.pathname.match(/^\/api\/services\/http\/([^/]+)$/)?.[1]
  if (!name) {
    return undefined
  }
  const service = apps.find(a => a.name === decodeURIComponent(name))
  if (!service) {
    return notFound()
  }
  return json({
    name: service.name,
    description: service.description,
    version: service.version,
    ...service.contact ? { contact: service.contact } : {},
    servers: service.servers,
    ...('configs' in service && service.configs ? { configs: service.configs.map(describeConfig) } : {}),
    ...('tags' in service ? { tags: service.tags } : {}),
    ...(service.webhooks ? { webhooks: service.webhooks.map(w => ({
      name: w.name,
      ...('summary' in w ? { summary: w.summary } : {}),
      ...('description' in w ? { description: w.description } : {}),
      operations: w.operations.map(o => ({
        method: o.method,
        ...('summary' in o ? { summary: o.summary } : {}),
        operationId: o.operationId,
        deprecated: ('deprecated' in o ? o.deprecated : false),
        ...('tags' in o ? { tags: o.tags } : {}),
      })),
    })) } : {}),
    paths: service.paths.map(p => ({
      path: p.path,
      ...('summary' in p ? { summary: p.summary } : {}),
      ...('description' in p ? { description: p.description } : {}),
      status: p.status,
      ...('errors' in p ? { errors: p.errors } : {}),
      operations: p.operations.map(o => {
        const labels = [{ name: 'service', value: service.name }, { name: 'endpoint', value: p.path }, { name: 'method', value: o.method.toUpperCase() }] as const
        return {
          method: o.method,
          ...('summary' in o ? { summary: o.summary } : {}),
          ...('description' in o ? { description: o.description } : {}),
          ...('operationId' in o ? { operationId: o.operationId } : {}),
          deprecated: ('deprecated' in o ? o.deprecated : false),
          ...('tags' in o ? { tags: o.tags } : {}),
          status: o.status,
          ...('errors' in o ? { errors: o.errors } : {}),
          ...(hasStreamingResponse(o) ? { streaming: true } : {}),
          ...('override' in o ? { override: o.override } : {}),
          metrics: {
            requests_total: sum('http_requests_total', ...labels),
            requests_errors_total: sum('http_requests_errors_total', ...labels),
            request_timestamp: max('http_request_timestamp', ...labels),
          },
        }
      }),
    })),
  })
}

export function stubDashboardFetch(data: MockEvent[] = events as MockEvent[]) {
  stubFetch(data, url => answerService(url) ?? answerWebhooks(url) ?? answerOperations(url) ?? answerConfig(url) ?? answerConfigData(url))
}

// The routes the HTTP views link to, as in src/router/index.ts.
const routes = viewlessRoutes([
  { path: '/http/services/:service', name: 'httpService' },
  { path: '/http/services/:service/paths/:endpoint(.*)*', name: 'httpEndpoint' },
  { path: '/http/services/:service/webhooks/:webhook/:method?', name: 'httpWebhook' },
  { path: '/http/requests/:id', name: 'httpRequest' },
  { path: '/http/log/:service', name: 'httpServiceLog' },
  { path: '/http/log/:service/streams', name: 'httpServiceStreams' },
  { path: '/config/:id', name: 'config' },
])

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw, attached = false, history?: RouterHistory) {
  return mountWithRoutes(routes, component, props, location, attached, history)
}
