import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { computed, shallowRef, type Component } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { getRouteName } from '@/composables/dashboard'
import { viewlessRoutes } from '@/test-support/dashboard-api'
import { tabNames } from '@/test-support/dom-queries'
import HttpService from './http/HttpService.vue'
import KafkaService from './kafka/KafkaService.vue'
import LdapService from './ldap/Service.vue'
import DetailSide from './service/DetailSide.vue'
import MailService from './mail/Service.vue'
import MqttService from './mqtt/MqttService.vue'
import WebsocketService from './websocket/WebsocketService.vue'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

// The API leaves a list out of the JSON when it is empty (`omitempty`), so a specification with
// only webhooks or without channels arrives without `paths`, `topics`, `channels` or `mailboxes`.
const service = vi.hoisted(() => ({ name: 'shop' } as { name: string, paths?: unknown[] }))

vi.mock('@/composables/service.ts', () => ({
  useService: () => ({
    service: shallowRef(service),
    serviceName: computed(() => service.name),
    loadState: computed(() => ({ status: 'ready' })),
    retry: () => {},
    onServicePage: computed(() => true),
  }),
}))

const views: { view: string, component: Component, route: string, firstTab: string }[] = [
  { view: 'HTTP service', component: HttpService, route: 'httpService', firstTab: 'Paths 0' },
  { view: 'Kafka service', component: KafkaService, route: 'kafkaService', firstTab: 'Topics 0' },
  { view: 'MQTT service', component: MqttService, route: 'mqttService', firstTab: 'Topics 0' },
  { view: 'WebSocket service', component: WebsocketService, route: 'websocketService', firstTab: 'Channels 0' },
  { view: 'mail service', component: MailService, route: 'mailService', firstTab: 'Mailboxes 0' },
  { view: 'LDAP service', component: LdapService, route: 'ldapService', firstTab: 'Requests' },
]

async function mountView(component: Component, route: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: viewlessRoutes([{ path: '/services/:service', name: getRouteName(route).value }]),
  })
  await router.push({ name: getRouteName(route).value, params: { service: service.name } })

  const wrapper = mount(component, { shallow: true, global: { plugins: [router], stubs: { ServiceTabs: false, ServiceSides: false, TwoSides: false } } })
  await flushPromises()
  return wrapper
}

describe('service views of a specification without the list of its first tab', () => {
  it.each(views)('$view: shows its tabs, the first one counts 0', async ({ component, route, firstTab }) => {
    const wrapper = await mountView(component, route)

    expect(tabNames(wrapper)[0]).toBe(firstTab)
  })

  // LDAP has no list of entries: its first tab is the log, which is the list of the frame, and the overview is the right side
  it('LDAP service: has its log as the list of the frame and the overview as the right side', async () => {
    const wrapper = await mountView(LdapService, 'ldapService')

    expect(tabNames(wrapper)).toEqual(['Requests', 'Servers', 'Configs'])
    // jsdom has no room for two sides: the link above the list leads to the right side
    await wrapper.get('button.overview-link').trigger('click')
    expect(wrapper.findComponent(DetailSide).props('label')).toBe('Overview')
  })

  it('HTTP service: a path without operations counts as a path', async () => {
    service.paths = [{ path: '/empty', status: 'valid' }]
    try {
      const wrapper = await mountView(HttpService, 'httpService')

      expect(tabNames(wrapper)[0]).toBe('Paths 1')
    } finally {
      delete service.paths
    }
  })
})
