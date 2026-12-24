import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { shallowRef, type Component } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { getRouteName } from '@/composables/dashboard'
import { viewlessRoutes } from '@/test-support/dashboard-api'
import { openTab, selectedTab, tabNames } from '@/test-support/dom-queries'
import HttpService from './http/HttpService.vue'
import KafkaService from './kafka/KafkaService.vue'
import KafkaTopic from './kafka/KafkaTopic.vue'
import LdapService from './ldap/Service.vue'
import MailService from './mail/Service.vue'
import MqttService from './mqtt/MqttService.vue'
import WebsocketService from './websocket/WebsocketService.vue'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

// The data each optional tab needs, so that every tab of a view is rendered.
const service = vi.hoisted(() => ({
  name: 'shop',
  paths: [{ path: '/events', status: 'valid', operations: [{ method: 'get', status: 'valid', streaming: true }] }],
  webhooks: [{ name: 'order', operations: [] }],
  rules: [{ name: 'reject' }],
  topics: [],
}))

vi.mock('@/composables/service.ts', () => ({ useService: () => ({ service: shallowRef(service) }) }))
vi.mock('@/composables/kafka.ts', () => ({
  useChannel: () => ({ channel: shallowRef({ name: 'orders' }), topic: shallowRef({ name: 'orders' }), instance: undefined }),
}))

const views: { view: string, component: Component, route: string, props?: Record<string, unknown>, tabs: string[] }[] = [
  { view: 'HTTP service', component: HttpService, route: 'httpService', tabs: ['Paths', 'Webhooks', 'Requests', 'Streaming', 'Servers', 'Configs'] },
  { view: 'Kafka service', component: KafkaService, route: 'kafkaService', tabs: ['Topics', 'Messages', 'Groups', 'Servers', 'Clients', 'Configs'] },
  { view: 'Kafka topic', component: KafkaTopic, route: 'kafkaTopic', props: { service }, tabs: ['Messages', 'Partitions', 'Groups', 'Configs'] },
  { view: 'MQTT service', component: MqttService, route: 'mqttService', tabs: ['Topics', 'Messages', 'Servers', 'Clients', 'Configs'] },
  { view: 'WebSocket service', component: WebsocketService, route: 'websocketService', tabs: ['Channels', 'Messages', 'Servers', 'Clients', 'Configs'] },
  { view: 'mail service', component: MailService, route: 'mailService', tabs: ['Mailboxes', 'Mails', 'Servers', 'Rules', 'Settings', 'Configs'] },
  { view: 'LDAP service', component: LdapService, route: 'ldapService', tabs: ['Requests', 'Servers', 'Configs'] },
]

describe('tabs of the service views', () => {
  it.each(views)('$view: exactly the clicked tab is selected', async ({ component, route, props, tabs }) => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: viewlessRoutes([{ path: '/services/:service', name: getRouteName(route).value }]),
    })
    await router.push({ name: getRouteName(route).value, params: { service: service.name } })
    // shallow: only the tabs of the view matter, not the content of the panes
    const wrapper = mount(component, { props, shallow: true, global: { plugins: [router] } })
    await flushPromises()

    expect(tabNames(wrapper)).toEqual(tabs)
    expect(selectedTab(wrapper)).toEqual([tabs[0]])

    // the first tab comes last, to see the selection return to it
    for (const tab of [...tabs.slice(1), tabs[0]]) {
      await openTab(wrapper, tab)
      expect(selectedTab(wrapper)).toEqual([tab])
    }
  })
})
