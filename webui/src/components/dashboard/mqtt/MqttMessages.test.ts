import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of a selected row needs source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/mqtt-dashboard-api')
let MqttMessages: typeof import('./MqttMessages.vue').default

// The message events of the MQTT mock (e2e/mocks/mqtt.ts), see message-log.spec.ts.
const newId = (n: number) => `3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a${n.toString(16).padStart(2, '0')}`
const homeFirst = '9f8bd24d-1480-4d2d-a1b4-f022aeddeaf8'
const instance123First = '0d39cc83-2eda-4b36-9645-107186ae401d'

// The message log of the cluster (with the Topic column), of a topic or of a template topic.
async function mountMessages(addressName?: string, query = '') {
  const service = api.clusters[0] as unknown as MqttService
  const serviceName = encodeURIComponent(service.name)
  const location = addressName
    ? `/mqtt/service/${serviceName}/topics/${encodeURIComponent(addressName)}${query}`
    : `/mqtt/log/${serviceName}${query}`
  const { wrapper: messages, router } = await api.mountAt(MqttMessages, { service, addressName }, location)

  const table = messages.get('table[aria-label="Recent Messages"]').element
  const rows = () => [...messages.element.querySelectorAll('tbody tr')]
  const row = (id: string) => {
    const link = `a[href="${router.resolve({ name: 'mqttMessage', params: { id } }).href}"]`
    return single(rows().filter(r => r.querySelector(link)), id)
  }
  const columns = () => [...table.querySelectorAll('thead th')].map(th => text(th))
  return { messages, router, rows, row, columns }
}

describe('MqttMessages', () => {
  beforeEach(async () => {
    api = await loadMqttDashboard()
    MqttMessages = (await import('./MqttMessages.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the value as the link of a row in a topic view without template', async () => {
    const { row, columns } = await mountMessages('home/livingroom/temperature')

    expect(row(homeFirst).querySelector('a')!.textContent).toMatch(/^{"sensorId":"12345","temperature":30,/)
    expect(columns()).toEqual(['Value', 'Time'])
  })

  it('shows the instance of each message in a template topic view', async () => {
    const { row, columns } = await mountMessages('sensors/{sensorId}/data')

    expect(columns()).toEqual(['Topic', 'Value', 'Time'])
    expect(text(row(instance123First).querySelector('a'))).toBe('sensors/123/data')
  })

  it('keeps the address of the full message view in the link of a row', async () => {
    const { row, router } = await mountMessages()

    const link = row(newId(2)).querySelector('a')!
    expect(link.getAttribute('href')).toBe(router.resolve({ name: 'mqttMessage', params: { id: newId(2) } }).href)
  })

  it('shows the not found state in the panel for a message that is gone', async () => {
    const { messages, rows } = await mountMessages(undefined, '?message=00000000-0000-4000-8000-000000000000')

    const panel = messages.get('[aria-label="Message details"]').element
    expect(text(panel.querySelector('h2'))).toBe('MQTT message not found')
    expect(rows()).toHaveLength(12)
  })

  it('marks a rejected message in the list, an accepted one is not', async () => {
    api.stubDashboardFetch([api.rejected, api.rejectedWithoutMessage, ...api.events])

    const { rows, row } = await mountMessages()

    const badge = (el: Element) => [...el.querySelectorAll('.badge')].filter(b => text(b) === 'Rejected')
    expect(rows()).toHaveLength(14)
    expect(badge(row(api.rejected.id))).toHaveLength(1)
    expect(badge(row(homeFirst))).toHaveLength(0)
    expect(rows().flatMap(badge)).toHaveLength(2)
  })
})
