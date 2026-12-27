import { vi } from 'vitest'
import type { Component } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type RouteLocationRaw } from 'vue-router'
import { configs, events, unlistedConfigs } from '../../e2e/mocks/dashboard-data'
import { findLdapEntry } from '../../e2e/mocks/ldap'
import { logEntries } from '../../e2e/mocks/logs'
import { search, type SearchResultItem } from '../../e2e/mocks/search'
import { stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// The search of the mock dashboard API (e2e/mocks/search.ts, ldap.ts) for component tests: the answer of /api/search/query,
// the events and log entries that it lists, an entry of a directory and the files. The services that a result is shown in are
// the business of the test (`services`), the views that need them are replaced there.
export { events, logEntries, search }
export type { SearchResultItem }

const answer = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json' } }))

// The service of the URL `/api/services/<type>/<name>` and the directory entry are answered like the operations `service...`
// and `ldapEntry` of e2e/mocks/dashboard.ts and ldap.ts, so keep them in line.
export function stubDashboardFetch(services: Record<string, unknown> = {}) {
  stubFetch([...events, ...logEntries] as MockEvent[], url => {
    if (url.pathname === '/api/search/query') {
      const outcome = search(Object.fromEntries(url.searchParams))
      return answer(outcome.status, outcome.body)
    }
    const entry = url.pathname.match(/^\/api\/services\/ldap\/([^/]+)\/entry$/)
    if (entry) {
      const found = findLdapEntry(decodeURIComponent(entry[1]!), url.searchParams.get('dn') ?? '')
      return found ? answer(200, found) : answer(404, {})
    }
    const service = url.pathname.match(/^\/api\/services\/([a-z]+)\/([^/]+)$/)
    if (service) {
      const found = services[`${service[1]}/${decodeURIComponent(service[2]!)}`]
      return found ? answer(200, found) : answer(404, {})
    }
    // the source of a file, with its name in the header like the operation `configData` of e2e/mocks/dashboard.ts
    const source = url.pathname.match(/^\/api\/configs\/([^/]+)\/data$/)
    if (source) {
      const found = [...configs, ...unlistedConfigs].find(c => c.id === source[1])
      return Promise.resolve(found
        ? new Response('openapi: 3.0.0', { headers: { 'content-type': 'text/plain', 'content-disposition': `attachment; filename="${found.filename}"` } })
        : new Response('', { status: 404 }))
    }
    const config = url.pathname.match(/^\/api\/configs\/([^/]+)$/)
    if (config) {
      const found = [...configs, ...unlistedConfigs].find(c => c.id === config[1])
      return found ? answer(200, found) : answer(404, {})
    }
    return undefined
  })
}

// The mock API has no events that arrive. A check asks for the recorded events and more than a page (the shown ones and 21
// more), it is answered with `count` events that are newer than any other.
export function newEventsArrive(count: number) {
  const fetchMock = vi.mocked(globalThis.fetch)
  const real = fetchMock.getMockImplementation()!
  const template = events.find(e => e.traits.namespace === 'http')!
  fetchMock.mockImplementation(async (input, init) => {
    const response = await real(input, init)
    const url = String(input)
    const isCheck = url.includes('group=recorded') && Number(new URL(url, 'http://dashboard').searchParams.get('limit')) > 20
    if (!isCheck) {
      return response
    }
    const body = await response.clone().json()
    const arrived = Array.from({ length: count }, (_, i) => {
      const id = `arrived${i}`
      const time = new Date(Date.now() + (count - i) * 1000).toISOString()
      return { type: 'Event', title: id, fragments: [], params: { type: 'event', id, 'traits.namespace': 'http' }, time, event: { ...template, id, time } }
    })
    return new Response(JSON.stringify({ ...body, results: [...arrived, ...body.results ?? []] }), { status: 200, headers: { 'content-type': 'application/json' } })
  })
}

// The routes that the search links to and that Open as tab leads to, as in src/router/index.ts.
const routes = viewlessRoutes([
  { path: '/search', name: 'search' },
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
  { path: '/config/:id', name: 'config' },
  { path: '/http/service/:service', name: 'httpService' },
  { path: '/kafka/service/:service', name: 'kafkaService' },
  { path: '/mqtt/service/:service', name: 'mqttService' },
  { path: '/websocket/service/:service', name: 'websocketService' },
  { path: '/mail/service/:service', name: 'mailService' },
  { path: '/ldap/service/:service', name: 'ldapService' },
  { path: '/http/services/:service/paths/:endpoint(.*)*', name: 'httpEndpoint' },
  { path: '/kafka/service/:service/topics/:topic', name: 'kafkaTopic' },
  { path: '/mqtt/service/:service/topics/:topic', name: 'mqttTopic' },
  { path: '/websocket/service/:service/channels/:channel', name: 'websocketChannel' },
  { path: '/mail/service/:service/maiboxes/:name', name: 'smtpMailbox' },
])

// Mounts a component with a memory router at `location`. The view is attached to the document, because the search moves and
// reads the focus.
export async function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw = { name: 'search' }) {
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push(location)
  const wrapper = mount(component, { props, global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper, router }
}
