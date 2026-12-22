import type { VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

// The panels of the protocols have tests of their own: here they only show which one the Timeline
// picks and what it gives them.
const stubPanel = vi.hoisted(() => async (name: string) => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      inheritAttrs: false,
      emits: ['close'],
      setup: (_, { attrs }) => () => h('div', { class: 'panel', 'data-panel': name, 'data-props': JSON.stringify(attrs) }),
    }),
  }
})
vi.mock('../http/log/RequestDetailPanel.vue', () => stubPanel('http'))
vi.mock('../kafka/log/KafkaMessageDetailPanel.vue', () => stubPanel('kafka-message'))
vi.mock('../kafka/log/KafkaRequestDetailPanel.vue', () => stubPanel('kafka-request'))
vi.mock('../mqtt/log/MqttMessageDetailPanel.vue', () => stubPanel('mqtt-message'))
vi.mock('../mqtt/log/MqttRequestDetailPanel.vue', () => stubPanel('mqtt-request'))
vi.mock('../websocket/log/WebsocketMessageDetailPanel.vue', () => stubPanel('websocket-message'))
vi.mock('../websocket/log/WebsocketEventDetailPanel.vue', () => stubPanel('websocket-event'))
vi.mock('../ldap/log/LdapRequestDetailPanel.vue', () => stubPanel('ldap'))
vi.mock('../mail/log/MailDetailPanel.vue', () => stubPanel('mail'))
vi.mock('../job/log/JobDetailPanel.vue', () => stubPanel('job'))

let api: typeof import('@/test-support/websocket-dashboard-api')
let TimelineDetailPanel: typeof import('./TimelineDetailPanel.vue').default

const service = 'WebSocket Chat API'

function event(traits: Traits): ServiceEvent {
  return { id: 'e1', time: '2026-02-14T10:00:00Z', traits: { name: service, ...traits }, data: {} as ServiceEvent['data'] }
}

async function mountPanel(props: { event?: ServiceEvent }) {
  const { wrapper } = await api.mountAt(TimelineDetailPanel, props, { name: 'websocketChannel', params: { service, channel: '/chat' } })
  return wrapper
}

const panelOf = (wrapper: Awaited<ReturnType<typeof mountPanel>>) => wrapper.find<HTMLElement>('.panel')

describe('TimelineDetailPanel', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    TimelineDetailPanel = (await import('./TimelineDetailPanel.vue')).default
  })

  afterEach(resetDashboard)

  it.each([
    [{ namespace: 'http', type: 'request' }, 'http', { 'request-id': 'e1' }],
    [{ namespace: 'http', type: 'client' }, 'http', { 'request-id': 'e1' }],
    [{ namespace: 'kafka', type: 'message' }, 'kafka-message', { 'message-id': 'e1' }],
    [{ namespace: 'kafka', type: 'request' }, 'kafka-request', { service, 'request-id': 'e1' }],
    [{ namespace: 'mqtt', type: 'message' }, 'mqtt-message', { 'message-id': 'e1' }],
    [{ namespace: 'mqtt', type: 'request' }, 'mqtt-request', { service, 'request-id': 'e1' }],
    [{ namespace: 'websocket', type: 'message' }, 'websocket-message', { 'message-id': 'e1' }],
    [{ namespace: 'ldap', operation: 'search' }, 'ldap', { 'request-id': 'e1' }],
    [{ namespace: 'mail' }, 'mail', { 'event-id': 'e1' }],
    [{ namespace: 'job' }, 'job', { 'event-id': 'e1' }],
  ])('shows the panel of %j with the id of the event', async (traits, panel, props) => {
    const wrapper = await mountPanel({ event: event(traits as Traits) })

    const shown = panelOf(wrapper).element
    expect(shown.dataset.panel).toBe(panel)
    expect(JSON.parse(shown.dataset.props!)).toEqual(props)
  })

  it('gives the panel of a WebSocket connection the service of the event', async () => {
    const wrapper = await mountPanel({ event: event({ namespace: 'websocket', type: 'connection' }) })

    const shown = panelOf(wrapper).element
    expect(shown.dataset.panel).toBe('websocket-event')
    const props = JSON.parse(shown.dataset.props!)
    expect(props['event-id']).toBe('e1')
    expect(props.service.name).toBe(service)
  })

  it('shows no panel for a WebSocket connection while its service is not loaded', async () => {
    const wrapper = await mountPanel({ event: event({ namespace: 'websocket', type: 'connection', name: 'Unknown API' }) })

    expect(panelOf(wrapper).exists()).toBe(false)
  })

  it('says that the event is not found when the row is not among the loaded events', async () => {
    const wrapper = await mountPanel({})

    expect(text(wrapper.get('h2').element)).toBe('Event not found')
  })

  it('passes the close of the panel on', async () => {
    const wrapper = await mountPanel({ event: event({ namespace: 'job' }) })

    const panel = wrapper.findComponent('.panel') as VueWrapper
    panel.vm.$emit('close')

    expect(wrapper.emitted('close')).toHaveLength(1)
  })
})
