import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { clusters, events as mqttEvents } from '../../e2e/mocks/mqtt'
import { json, mountWithRoutes, notFound, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// The MQTT data of the mock dashboard API (e2e/mocks/mqtt.ts) for component tests.
export { clusters, mqttEvents as events }

const cluster = clusters[0].name
const newId = (n: number) => `3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a${n.toString(16).padStart(2, '0')}`

// Messages Mokapi rejected because of a binding, as the REST API lists them (an error, no delivery).
// The mock has none: pass them to `stubDashboardFetch` on top of its events.
export const rejected = {
  id: newId(98),
  traits: { namespace: 'mqtt', name: cluster, type: 'message', topic: 'home/livingroom/temperature', clientId: 'mqtt-client-1' },
  time: '2026-02-15T09:00:00+01:00',
  failure: { status: 'Rejected', reason: 'qos 2 exceeds binding qos 1 of operation publishReading' },
  data: {
    topic: 'home/livingroom/temperature',
    messageId: 'TemperatureMeasurement',
    message: { value: JSON.stringify({ sensorId: '12345', temperature: 25 }) },
    clientId: 'mqtt-client-1',
    qos: 2,
    retain: false,
    error: 'qos 2 exceeds binding qos 1 of operation publishReading',
  },
}
// rejected because the payload matches no message of the topic, the log has no messageId
export const rejectedWithoutMessage = {
  ...rejected,
  id: newId(97),
  time: '2026-02-15T08:59:00+01:00',
  failure: { status: 'Rejected', reason: 'invalid message: not json' },
  data: { ...rejected.data, messageId: '', message: { value: 'not json' }, qos: 0, error: 'invalid message: not json' },
}

// Same answer as the operation `serviceMqtt` of e2e/mocks/mqtt.ts, but without `metrics`; keep it in
// line with it. The message views need the service for the value, the content type and the client
// link (`useMqttMessageEvent`). The mock handler isn't exported.
function answerService(url: URL) {
  const name = url.pathname.match(/^\/api\/services\/mqtt\/([^/]+)$/)?.[1]
  if (!name) {
    return undefined
  }
  const service = clusters[0]
  if (service.name !== decodeURIComponent(name)) {
    return notFound()
  }
  return json({
    name: service.name,
    description: service.description,
    version: service.version,
    contact: service.contact,
    servers: service.servers,
    topics: service.topics.map(topic => ({
      name: topic.name,
      ...('title' in topic ? { title: topic.title } : {}),
      ...('summary' in topic ? { summary: topic.summary } : {}),
      ...('description' in topic ? { description: topic.description } : {}),
      ...('tags' in topic ? { tags: topic.tags } : {}),
      messages: topic.messages,
      ...('operations' in topic ? { operations: topic.operations } : {}),
      ...('parameters' in topic ? { parameters: topic.parameters } : {}),
      ...('instances' in topic ? { instances: topic.instances } : {}),
    })),
    clients: service.clients,
  })
}

// `events` can be overridden to inject data the mock doesn't have, e.g. the rejected messages.
export function stubDashboardFetch(events: MockEvent[] = mqttEvents) {
  stubFetch(events, answerService)
}

// The routes the MQTT views link to, as in src/router/index.ts.
const routes = viewlessRoutes([
  { path: '/mqtt/service/:service', name: 'mqttService' },
  { path: '/mqtt/log/:service', name: 'mqttServiceLog' },
  { path: '/mqtt/service/:service/servers/:server', name: 'mqttServer' },
  { path: '/mqtt/service/:service/topics/:topic', name: 'mqttTopic' },
  { path: '/mqtt/messages/:id', name: 'mqttMessage' },
  { path: '/mqtt/service/:service/requests/:id', name: 'mqttRequest' },
  { path: '/mqtt/service/:service/clients/:clientId', name: 'mqttClient' },
  { path: '/config/:id', name: 'config' },
])

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw) {
  return mountWithRoutes(routes, component, props, location)
}
