import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of a selected row needs source view and ace for its Event Handlers
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/mqtt-dashboard-api')
let MqttRequests: typeof import('./MqttRequests.vue').default

// The request events of the MQTT mock (e2e/mocks/mqtt.ts): three of 'mqtt-client-2', two of
// 'mqtt-client-1' that Mokapi refused (CONNECT with a wrong will) or ended (a packet above
// maximumPacketSize, DISCONNECT with reason 149).
const connect = '93834ead-6c61-47eb-8068-c269fb3f606b'
const rejectedConnect = '5d2c8f0e-7a41-4c36-b1d4-2e9a6f3c0b11'
const tooLarge = '5d2c8f0e-7a41-4c36-b1d4-2e9a6f3c0b12'

async function mountRequests(clientId = 'mqtt-client-2', query = '') {
  const service = api.clusters[0] as unknown as MqttService
  const { wrapper: requests, router } = await api.mountAt(
    MqttRequests,
    { service, clientId },
    `/mqtt/service/${encodeURIComponent(service.name)}/clients/${clientId}${query}`,
  )

  const rows = () => [...requests.element.querySelectorAll('tbody tr')]
  const row = (id: string) => {
    const link = `a[href="${router.resolve({ name: 'mqttRequest', params: { service: service.name, id } }).href}"]`
    return single(rows().filter(r => r.querySelector(link)), id)
  }
  return { requests, router, rows, row }
}

describe('MqttRequests', () => {
  beforeEach(async () => {
    api = await loadMqttDashboard()
    MqttRequests = (await import('./MqttRequests.vue')).default
  })

  afterEach(resetDashboard)

  it('links the type of a row to the full request view', async () => {
    const { row, router } = await mountRequests()

    const link = row(connect).querySelector('a')!
    expect(text(link.querySelector('.badge')!)).toBe('Connect')
    expect(link.getAttribute('href')).toBe(router.resolve({ name: 'mqttRequest', params: { service: 'MQTT Temperature Sensor API', id: connect } }).href)
  })

  it('shows the not found state in the panel for a request that is gone', async () => {
    const { requests, rows } = await mountRequests('mqtt-client-2', '?request=00000000-0000-4000-8000-000000000000')

    const panelText = text(requests.get('[aria-label="Request details"]').element)
    expect(panelText).toContain('MQTT request not found')
    expect(panelText).toContain('Event store size')
    expect(panelText).not.toContain('Full details')
    expect(rows()).toHaveLength(3)
  })

  it('shows type and summary of a request in one line', async () => {
    const { requests, row } = await mountRequests()

    expect(requests.findAll('th').map(x => x.text())).toEqual(['Time', 'Request'])
    expect(text(row(connect).querySelector('.log-entry')!)).toContain('will=sensors/123/data')
    expect(text(row(connect).querySelector('.log-detail')!)).toBe('')
  })

  it('shows why the connection was refused or ended in the second line', async () => {
    const { rows, row } = await mountRequests('mqtt-client-1')

    expect(rows()).toHaveLength(2)
    expect(text(row(rejectedConnect).querySelector('.log-reason')!))
      .toBe("Rejected: will topic 'home/other' does not match lastWill topic 'sensors/status' of server Broker")
    expect(text(row(tooLarge).querySelector('.log-entry')!)).toContain('149 (Packet too large)')
    expect(text(row(tooLarge).querySelector('.log-entry')!)).not.toContain('maximumPacketSize')
    expect(text(row(tooLarge).querySelector('.log-reason')!))
      .toBe('Rejected: packet size 2048 exceeds maximumPacketSize 1200 of server Broker')
  })

  it('has a visible heading and offers no Only failed', async () => {
    const { requests } = await mountRequests('mqtt-client-1')

    const heading = requests.get('h2')
    expect(heading.text()).toBe('Connection and subscription requests')
    expect(heading.classes()).not.toContain('visually-hidden')
    expect(requests.text()).not.toContain('Only failed')
  })

  it('starts the panel of a refused request with status and reason', async () => {
    const { requests } = await mountRequests('mqtt-client-1', `?request=${rejectedConnect}`)

    const panel = requests.get('[aria-label="Request details"]')
    const why = panel.get('.problem-why')
    expect(why.get('strong').text()).toBe('Rejected')
    expect(why.get('p').text()).toContain('does not match lastWill topic')
    expect(panel.findAll('button').map(b => b.text())).toContain('Older')
  })

  it('says that there are no requests yet', async () => {
    const { requests } = await mountRequests('nobody')

    expect(requests.text()).toContain('No requests yet')
  })
})
