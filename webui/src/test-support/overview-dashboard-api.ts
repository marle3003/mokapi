import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { events } from '../../e2e/mocks/dashboard-data'
import { getInfo } from '../../e2e/mocks/helpers'
import { jobList } from '../../e2e/mocks/jobs'
import { max, metrics, sum } from '../../e2e/mocks/metrics'
import { apps as httpServices } from '../../e2e/mocks/http'
import { clusters as kafkaClusters } from '../../e2e/mocks/kafka'
import { services as mailServices } from '../../e2e/mocks/mail'
import { servers as ldapServers } from '../../e2e/mocks/ldap'
import { clusters as mqttClusters } from '../../e2e/mocks/mqtt'
import { services as websocketServices } from '../../e2e/mocks/websocket'
import { json, mountWithRoutes, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// What the overview loads from the mock dashboard API (e2e/mocks/): the events of all protocols, the services with their
// counters, the metrics `app` and `websocket` and the jobs. Load this module with `await import()` after
// `vi.stubGlobal('open', ...)` (`loadOverviewDashboard()`): the mail mock calls `open` when it is evaluated.
export { events, jobList, metrics }

type Service = ReturnType<typeof getInfo> & { items?: unknown[], webhooks?: unknown[], metrics: Record<string, number> }

const counters = (type: string, name: string, ...names: string[]) =>
  Object.fromEntries(names.map(counter => [counter, sum(`${type}_${counter}`, { name: 'service', value: name })]))

// Same answer as the function `getServices` of e2e/mocks/dashboard.ts (it isn't exported). Keep the two in line.
function services(type: string | null): Service[] {
  const channels = (list: { name: string, tags?: { name: string }[] }[]) =>
    list.map(c => ({ name: c.name, ...(c.tags ? { tags: c.tags.map(t => t.name) } : {}) }))
  const all: { type: string, list: { name: string }[], items: (x: never) => unknown[], more: (x: never) => object, counters: string[], timestamp: string }[] = [
    {
      type: 'http', list: httpServices, counters: ['requests_total', 'requests_errors_total'], timestamp: 'request_timestamp',
      items: (x: (typeof httpServices)[number]) => x.paths.flatMap(p => p.operations.map(o => ({
        name: p.path, method: o.method, ...('tags' in o && o.tags ? { tags: o.tags } : {}),
      }))),
      more: (x: (typeof httpServices)[number]) => x.webhooks
        ? { webhooks: x.webhooks.flatMap(w => w.operations.map(o => ({ name: w.name, method: o.method }))) }
        : {},
    },
    { type: 'kafka', list: kafkaClusters, counters: ['messages_total'], timestamp: 'message_timestamp', items: (x: (typeof kafkaClusters)[number]) => channels(x.topics), more: () => ({}) },
    { type: 'mail', list: mailServices, counters: ['mails_total'], timestamp: 'mail_timestamp', items: (x: (typeof mailServices)[number]) => x.mailboxes.map(m => ({ name: m.name })), more: () => ({}) },
    { type: 'ldap', list: ldapServers, counters: ['requests_total'], timestamp: 'request_timestamp', items: () => [], more: () => ({}) },
    { type: 'mqtt', list: mqttClusters, counters: ['messages_total'], timestamp: 'message_timestamp', items: (x: (typeof mqttClusters)[number]) => channels(x.topics), more: () => ({}) },
    { type: 'websocket', list: websocketServices, counters: ['messages_total', 'messages_error_total'], timestamp: 'message_timestamp', items: (x: (typeof websocketServices)[number]) => channels(x.channels), more: () => ({}) },
  ]
  return all.filter(group => !type || group.type === type).flatMap(group => group.list.map(x => ({
    ...getInfo(x as never, group.type),
    ...(group.type === 'ldap' ? {} : { items: group.items(x as never) }),
    ...group.more(x as never),
    metrics: {
      ...counters(group.type, x.name, ...group.counters),
      [group.timestamp]: max(`${group.type}_${group.timestamp}`, { name: 'service', value: x.name }),
    },
  } as Service)))
}

// Same answers as the operations `services`, `metrics`, `metricsType` and `jobs`; keep them in line.
function answerOverview(url: URL) {
  if (url.pathname === '/api/services') {
    return json(services(url.searchParams.get('type')))
  }
  if (url.pathname === '/api/jobs') {
    return json(jobList)
  }
  if (url.pathname === '/api/metrics') {
    return json(metrics)
  }
  const type = url.pathname.match(/^\/api\/metrics\/([^/]+)$/)?.[1]
  return type ? json(metrics.filter(m => m.name.startsWith(type + '_'))) : undefined
}

// `data` can be overridden to inject events the mock doesn't have.
export function stubDashboardFetch(data: MockEvent[] = events as MockEvent[]) {
  stubFetch(data, answerOverview)
}

// The routes the overview links to, as in src/router/index.ts.
const routes = viewlessRoutes([
  { path: '/dashboard', name: 'dashboard' },
  { path: '/configs', name: 'configs' },
  { path: '/system', name: 'system' },
  ...['http', 'kafka', 'mail', 'ldap', 'mqtt', 'websocket', 'jobs'].map(type => ({ path: `/${type}`, name: type })),
  { path: '/http/service/:service', name: 'httpService' },
  { path: '/kafka/service/:service', name: 'kafkaService' },
  { path: '/mail/service/:service', name: 'mailService' },
  { path: '/ldap/service/:service', name: 'ldapService' },
  { path: '/mqtt/service/:service', name: 'mqttService' },
  { path: '/websocket/service/:service', name: 'websocketService' },
  { path: '/http/requests/:id', name: 'httpRequest' },
  { path: '/kafka/messages/:id', name: 'kafkaMessage' },
  { path: '/kafka/service/:service/requests/:id', name: 'kafkaRequest' },
  { path: '/mqtt/messages/:id', name: 'mqttMessage' },
  { path: '/mqtt/service/:service/requests/:id', name: 'mqttRequest' },
  { path: '/websocket/messages/:id', name: 'websocketMessage' },
  { path: '/websocket/service/:service/events/:id', name: 'websocketEvent' },
  { path: '/ldap/requests/:id', name: 'ldapRequest' },
  { path: '/mail/mails/:id', name: 'smtpMail' },
  { path: '/jobs/:id', name: 'job' },
])

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw = { name: 'dashboard' }, attached = false) {
  return mountWithRoutes(routes, component, props, location, attached)
}
