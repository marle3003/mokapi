import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { answerBefore } from '@/test-support/dashboard-api'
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
let EventPanel: typeof import('./EventPanel.vue').default

const service = 'WebSocket Chat API'

function event(traits: Traits): ServiceEvent {
  return { id: 'e1', time: '2026-02-14T10:00:00Z', traits: { name: service, ...traits }, data: {} as ServiceEvent['data'] }
}

// The Timeline shows the panel embedded: the attribute falls through to the panel of the protocol
async function mountPanel(props: { event?: ServiceEvent }) {
  const { wrapper } = await api.mountAt(EventPanel, { ...props, embedded: true }, { name: 'websocketChannel', params: { service, channel: '/chat' } })
  return wrapper
}

const panelOf = (wrapper: Awaited<ReturnType<typeof mountPanel>>) => wrapper.find<HTMLElement>('.panel')

describe('EventPanel', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    EventPanel = (await import('./EventPanel.vue')).default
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
    [{ namespace: 'websocket', type: 'connection' }, 'websocket-event', { 'event-id': 'e1' }],
  ])('shows the panel of %j with the id of the event, embedded', async (traits, panel, props) => {
    const wrapper = await mountPanel({ event: event(traits as Traits) })

    const shown = panelOf(wrapper).element
    expect(shown.dataset.panel).toBe(panel)
    expect(JSON.parse(shown.dataset.props!)).toMatchObject({ ...props, embedded: true })
  })

  it('gives the panel every other attribute it got, e.g. to hide Full details', async () => {
    const { wrapper } = await api.mountAt(EventPanel, { event: event({ namespace: 'mail' }), embedded: true, hideFullDetails: true },
      { name: 'websocketChannel', params: { service, channel: '/chat' } })

    expect(JSON.parse(panelOf(wrapper).element.dataset.props!)).toMatchObject({ embedded: true, hideFullDetails: true })
  })

  it('gives the panel of a WebSocket connection the service of the event', async () => {
    const wrapper = await mountPanel({ event: event({ namespace: 'websocket', type: 'connection' }) })

    const shown = panelOf(wrapper).element
    expect(shown.dataset.panel).toBe('websocket-event')
    const props = JSON.parse(shown.dataset.props!)
    expect(props['event-id']).toBe('e1')
    expect(props.service.name).toBe(service)
  })

  describe('the service of a WebSocket connection', () => {
    const connection = (name = service) => event({ namespace: 'websocket', type: 'connection', name })
    const alert = (wrapper: Awaited<ReturnType<typeof mountPanel>>) => wrapper.find('[role="alert"]')

    it('is loading while it has not arrived', async () => {
      vi.stubGlobal('fetch', () => new Promise(() => {}))

      const wrapper = await mountPanel({ event: connection() })

      expect(panelOf(wrapper).exists()).toBe(false)
      expect(text(wrapper.get('[role="status"]').element)).toBe('Loading service...')
    })

    it('says that it could not be loaded, with Try again, which asks again', async () => {
      answerBefore(url => url.pathname.startsWith('/api/services/websocket/') ? new Response('boom', { status: 500, statusText: 'Internal Server Error' }) : undefined)

      const wrapper = await mountPanel({ event: connection() })

      expect(panelOf(wrapper).exists()).toBe(false)
      expect(text(alert(wrapper).element)).toContain(`Service "${service}" could not be loaded`)
      expect(text(alert(wrapper).element)).toContain('Internal Server Error: boom')

      api.stubDashboardFetch()
      await alert(wrapper).get('button').trigger('click')
      await flushPromises()

      expect(alert(wrapper).exists()).toBe(false)
      expect(panelOf(wrapper).element.dataset.panel).toBe('websocket-event')
    })

    it('says that it is not found, without Try again', async () => {
      const wrapper = await mountPanel({ event: connection('Unknown API') })

      expect(panelOf(wrapper).exists()).toBe(false)
      expect(text(wrapper.get('h3').element)).toBe('Service "Unknown API" not found')
      expect(wrapper.find('button').exists()).toBe(false)
    })
  })

  it('says that the event is not found when the row is not among the loaded events', async () => {
    const wrapper = await mountPanel({})

    expect(text(wrapper.get('h2').element)).toBe('Event not found')
  })
})
