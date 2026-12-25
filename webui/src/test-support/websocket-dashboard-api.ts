import type { Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { services, events as websocketEvents } from '../../e2e/mocks/websocket'
import { json, mountWithRoutes, notFound, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// The WebSocket data of the mock dashboard API (e2e/mocks/websocket.ts) for component tests.
export { services, websocketEvents as events }

// Same answer as the operation `serviceWebsocket` of e2e/mocks/websocket.ts, but without `metrics`;
// keep it in line with it. The message views need the service for the value, the content type and
// the client link (`useWebsocketMessageEvent`). The mock handler isn't exported.
function answerService(url: URL) {
  const name = url.pathname.match(/^\/api\/services\/websocket\/([^/]+)$/)?.[1]
  if (!name) {
    return undefined
  }
  const service = services[0]
  if (service.name !== decodeURIComponent(name)) {
    return notFound()
  }
  return json({
    name: service.name,
    description: service.description,
    version: service.version,
    contact: service.contact,
    servers: service.servers,
    channels: service.channels.map(channel => ({
      name: channel.name,
      ...('title' in channel ? { title: channel.title } : {}),
      ...('summary' in channel ? { summary: channel.summary } : {}),
      ...('description' in channel ? { description: channel.description } : {}),
      ...('tags' in channel ? { tags: channel.tags } : {}),
      messages: channel.messages,
      ...('parameters' in channel ? { parameters: channel.parameters } : {}),
      ...('instances' in channel ? { instances: channel.instances } : {}),
    })),
    clients: service.clients,
  })
}

// `events` can be overridden to inject data the mock doesn't have.
export function stubDashboardFetch(events: MockEvent[] = websocketEvents) {
  stubFetch(events, answerService)
}

// The routes the WebSocket views link to, as in src/router/index.ts.
const routes = viewlessRoutes([
  { path: '/websocket/service/:service', name: 'websocketService' },
  { path: '/websocket/log/:service', name: 'websocketServiceLog' },
  { path: '/websocket/service/:service/servers/:server', name: 'websocketServer' },
  { path: '/websocket/service/:service/channels/:channel', name: 'websocketChannel' },
  { path: '/websocket/messages/:id', name: 'websocketMessage' },
  { path: '/websocket/service/:service/clients/:id', name: 'websocketClient' },
  { path: '/websocket/service/:service/events/:id', name: 'websocketEvent' },
  { path: '/config/:id', name: 'config' },
])

export function mountAt(component: Component, props: Record<string, unknown>, location: RouteLocationRaw) {
  return mountWithRoutes(routes, component, props, location)
}
