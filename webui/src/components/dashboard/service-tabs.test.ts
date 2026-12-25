import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { computed, shallowRef, type Component } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { ServiceTab } from '@/composables/service-tabs'
import { getRouteName } from '@/composables/dashboard'
import { viewlessRoutes } from '@/test-support/dashboard-api'
import { openTab, selectedTab, tabNames } from '@/test-support/dom-queries'
import HttpService from './http/HttpService.vue'
import ServiceTabs from './ServiceTabs.vue'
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
  channels: [],
  mailboxes: [],
}))

vi.mock('@/composables/service.ts', () => ({
  useService: () => ({
    service: shallowRef(service),
    serviceName: computed(() => service.name),
    loadState: computed(() => ({ status: 'ready' })),
    retry: () => {},
    onServicePage: computed(() => true),
  }),
}))
vi.mock('@/composables/kafka.ts', () => ({
  useChannel: () => ({ channel: shallowRef({ name: 'orders' }), topic: shallowRef({ name: 'orders' }), instance: undefined }),
}))

const views: { view: string, component: Component, route: string, props?: Record<string, unknown>, tabs: string[] }[] = [
  { view: 'HTTP service', component: HttpService, route: 'httpService', tabs: ['Paths 1', 'Webhooks', 'Requests', 'Streaming', 'Servers', 'Configs'] },
  { view: 'Kafka service', component: KafkaService, route: 'kafkaService', tabs: ['Topics 0', 'Messages', 'Groups', 'Servers', 'Clients', 'Configs'] },
  { view: 'Kafka topic', component: KafkaTopic, route: 'kafkaTopic', props: { service }, tabs: ['Messages', 'Partitions', 'Groups', 'Configs'] },
  { view: 'MQTT service', component: MqttService, route: 'mqttService', tabs: ['Topics 0', 'Messages', 'Servers', 'Clients', 'Configs'] },
  { view: 'WebSocket service', component: WebsocketService, route: 'websocketService', tabs: ['Channels 0', 'Messages', 'Servers', 'Clients', 'Configs'] },
  { view: 'mail service', component: MailService, route: 'mailService', tabs: ['Mailboxes 0', 'Mails', 'Servers', 'Rules', 'Settings', 'Configs'] },
  { view: 'LDAP service', component: LdapService, route: 'ldapService', tabs: ['Requests', 'Servers', 'Configs'] },
]

// The first tab of a service lists its entries and shows how many there are. The tabs of the topic
// have none.
describe('tabs of the service views', () => {
  it.each(views)('$view: exactly the clicked tab is selected', async ({ component, route, props, tabs }) => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: viewlessRoutes([{ path: '/services/:service', name: getRouteName(route).value }]),
    })
    await router.push({ name: getRouteName(route).value, params: { service: service.name } })
    // shallow: only the tabs of the view matter, not the content of the panes
    const wrapper = mount(component, { props, shallow: true, global: { plugins: [router], stubs: { ServiceTabs: false } } })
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

const sampleTabs: ServiceTab[] = [
  { id: 'paths', label: 'Paths', count: 12 },
  { id: 'requests', label: 'Requests' },
  { id: 'servers', label: 'Servers' },
]

async function mountServiceTabs(location = '/service') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: viewlessRoutes([{ path: '/service', name: 'service' }]),
  })
  await router.push(location)
  const wrapper = mount(ServiceTabs, {
    props: { tabs: sampleTabs, selectionKey: 'request' },
    slots: {
      paths: '<p>the paths</p>',
      requests: '<p>the requests</p>',
      servers: '<p>the servers</p>',
    },
    attachTo: document.body,
    global: { plugins: [router] },
  })
  return { wrapper, router }
}

const tabButtons = (wrapper: Awaited<ReturnType<typeof mountServiceTabs>>['wrapper']) => wrapper.findAll('[role="tab"]')

describe('ServiceTabs component', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })


  it('shows the tabs, the count of the first one is part of its name', async () => {
    const { wrapper } = await mountServiceTabs()

    expect(tabButtons(wrapper).map(t => t.text())).toEqual(['Paths 12', 'Requests', 'Servers'])
    expect(wrapper.find('[role="tablist"]').exists()).toBe(true)
  })

  it('selects the first tab for an address without a hash and shows only its content', async () => {
    const { wrapper } = await mountServiceTabs()

    const [paths, requests] = tabButtons(wrapper)
    expect(paths.attributes('aria-selected')).toBe('true')
    expect(paths.classes()).toContain('active')
    expect(requests.attributes('aria-selected')).toBe('false')
    expect(wrapper.text()).toContain('the paths')
    expect(wrapper.text()).not.toContain('the requests')
  })

  it('selects the tab of the hash', async () => {
    const { wrapper } = await mountServiceTabs('/service#tab-servers')

    expect(tabButtons(wrapper).filter(t => t.attributes('aria-selected') === 'true').map(t => t.text())).toEqual(['Servers'])
    expect(wrapper.text()).toContain('the servers')
  })

  it('names the panel by its tab, and the tab points to the panel', async () => {
    const { wrapper } = await mountServiceTabs('/service#tab-requests')

    const tab = tabButtons(wrapper)[1]
    const panel = wrapper.get('[role="tabpanel"]')
    expect(tab.attributes('aria-controls')).toBe(panel.attributes('id'))
    expect(panel.attributes('aria-labelledby')).toBe(tab.attributes('id'))
  })

  it('is the region Service Data, or the one the view names', async () => {
    const { wrapper } = await mountServiceTabs()
    expect(wrapper.get('section').attributes('aria-label')).toBe('Service Data')

    await wrapper.setProps({ label: 'Topic Data' })
    expect(wrapper.get('section').attributes('aria-label')).toBe('Topic Data')
  })

  it('leaves the id of a tab free of the hash, so selecting it doesn\'t scroll to it', async () => {
    const { wrapper } = await mountServiceTabs()

    expect(tabButtons(wrapper).map(t => t.attributes('id'))).toEqual(['paths-tab', 'requests-tab', 'servers-tab'])
  })

  it('selects a tab by click', async () => {
    const { wrapper, router } = await mountServiceTabs()

    await tabButtons(wrapper)[2].trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.hash).toBe('#tab-servers')
    expect(wrapper.text()).toContain('the servers')
  })

  it('has one tab stop: the selected tab, the arrows move between the others', async () => {
    const { wrapper } = await mountServiceTabs('/service#tab-requests')

    expect(tabButtons(wrapper).map(t => t.attributes('tabindex'))).toEqual(['-1', '0', '-1'])
  })

  it.each([
    ['ArrowRight', 'Servers'],
    ['ArrowLeft', 'Paths 12'],
    ['Home', 'Paths 12'],
    ['End', 'Servers'],
  ])('moves the selection and the focus with %s', async (key, expected) => {
    const { wrapper } = await mountServiceTabs('/service#tab-requests')

    await tabButtons(wrapper)[1].trigger('keydown', { key })
    await flushPromises()

    const selected = tabButtons(wrapper).filter(t => t.attributes('aria-selected') === 'true')
    expect(selected.map(t => t.text())).toEqual([expected])
    expect(document.activeElement).toBe(selected[0].element)
  })

  it('leaves other keys to the browser', async () => {
    const { wrapper, router } = await mountServiceTabs()
    const event = new KeyboardEvent('keydown', { key: 'ArrowDown', cancelable: true, bubbles: true })

    tabButtons(wrapper)[0].element.dispatchEvent(event)
    await flushPromises()

    expect(event.defaultPrevented).toBe(false)
    expect(router.currentRoute.value.hash).toBe('')
  })
})
