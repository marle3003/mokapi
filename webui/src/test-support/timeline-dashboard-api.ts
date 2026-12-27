import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { events as httpEvents } from '../../e2e/mocks/http'
import { events as kafkaEvents } from '../../e2e/mocks/kafka'
import { events as mqttEvents } from '../../e2e/mocks/mqtt'
import { jobs } from '../../e2e/mocks/jobs'
import { json, mountWithRoutes, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// The events of the mock dashboard API (e2e/mocks/) that are linked into chains with `causedBy`
// (HTTP, Kafka, MQTT and jobs) for component tests of the Timeline. Like the mock itself they are
// listed per protocol, not by time: the Timeline orders them.
export const events = [...httpEvents, ...kafkaEvents, ...mqttEvents, ...jobs] as MockEvent[]

// The Timeline loads the events and the configs, whose file names it shows for the scripts of events.
export function stubDashboardFetch(data: MockEvent[] = events, configs: unknown[] = []) {
  stubFetch(data, url => url.pathname === '/api/configs' ? json(configs) : undefined)
}

// The routes the Timeline links to, as in src/router/index.ts.
const routes = viewlessRoutes([
  { path: '/timeline', name: 'timeline' },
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

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw = { name: 'timeline' }, attached = false) {
  return mountWithRoutes(routes, component, props, location, attached)
}
