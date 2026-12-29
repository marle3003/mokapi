import { defineComponent, h, type Component } from 'vue'
import type { VueWrapper } from '@vue/test-utils'
import type { RouteLocationRaw } from 'vue-router'
import { provideBreadcrumb } from '@/composables/breadcrumb'
import { mountWithRoutes, stubFetch, viewlessRoutes, type MockEvent } from './dashboard-api'

// Hosts a view the way a service view does (`provideBreadcrumb`), so a test can read the tail the
// view sets with `useBreadcrumb`. Import this file after `vi.resetModules()`, like the protocol
// adapters: the view and the host must share the module that holds the injection key.
export function withBreadcrumb(view: Component) {
  return defineComponent({
    setup(_, { attrs, expose }) {
      const tail = provideBreadcrumb()
      expose({ tail })
      return () => h(view, attrs)
    },
  })
}

export function tailOf(wrapper: VueWrapper) {
  return (wrapper.vm as unknown as { tail: BreadcrumbItem[] }).tail
}

export function tailTexts(wrapper: VueWrapper) {
  return tailOf(wrapper).map(item => item.text)
}

// The routes of src/router/index.ts that the breadcrumb builders link to and the views are mounted at.
const routes = viewlessRoutes([
  { path: '/http', name: 'http' },
  { path: '/http/services/:service', name: 'httpService' },
  { path: '/http/services/:service/paths/:endpoint(.*)*', name: 'httpEndpoint' },
  { path: '/http/services/:service/webhooks/:webhook/:method?', name: 'httpWebhook' },
  { path: '/http/requests/:id', name: 'httpRequest' },
  { path: '/kafka', name: 'kafka' },
  { path: '/kafka/service/:service', name: 'kafkaService' },
  { path: '/kafka/service/:service/servers/:server', name: 'kafkaServer' },
  { path: '/kafka/service/:service/topics/:topic', name: 'kafkaTopic' },
  { path: '/kafka/service/:service/groups/:group', name: 'kafkaGroup' },
  { path: '/kafka/service/:service/groups/:group/:member', name: 'kafkaGroupMember' },
  { path: '/mqtt', name: 'mqtt' },
  { path: '/mqtt/service/:service', name: 'mqttService' },
  { path: '/mqtt/service/:service/servers/:server', name: 'mqttServer' },
  { path: '/mqtt/service/:service/topics/:topic', name: 'mqttTopic' },
  { path: '/mqtt/messages/:id', name: 'mqttMessage' },
  { path: '/mqtt/service/:service/requests/:id', name: 'mqttRequest' },
  { path: '/mqtt/service/:service/clients/:clientId', name: 'mqttClient' },
  { path: '/websocket', name: 'websocket' },
  { path: '/websocket/service/:service', name: 'websocketService' },
  { path: '/websocket/service/:service/servers/:server', name: 'websocketServer' },
  { path: '/websocket/service/:service/channels/:channel', name: 'websocketChannel' },
  { path: '/websocket/messages/:id', name: 'websocketMessage' },
  { path: '/websocket/service/:service/clients/:id', name: 'websocketClient' },
  { path: '/websocket/service/:service/events/:id', name: 'websocketEvent' },
])

// Mounts a view inside a breadcrumb host at `location`; the dashboard API answers with `events` only.
export async function mountForTail(view: Component, location: RouteLocationRaw, events: MockEvent[] = [], props: Record<string, unknown> = {}) {
  stubFetch(events)
  const { wrapper } = await mountWithRoutes(routes, withBreadcrumb(view), props, location)
  return wrapper
}
