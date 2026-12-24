import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/kafka-dashboard-api')
let KafkaRequests: typeof import('./KafkaRequests.vue').default

const joinGroup = 'b0000000-0000-4000-8000-000000000011'
const clientId = 'consumer'

async function mountRequests(query = '') {
  const service = api.clusters[0] as unknown as KafkaService
  const { wrapper: requests, router } = await api.mountAt(
    KafkaRequests,
    { service, clientId },
    `/kafka/service/${encodeURIComponent(service.name)}/clients/${clientId}${query}`,
  )

  const rows = () => [...requests.element.querySelectorAll('tbody tr')]
  const row = (id: string) => {
    const link = `a[href="${router.resolve({ name: 'kafkaRequest', params: { service: service.name, id } }).href}"]`
    return single(rows().filter(r => r.querySelector(link)), id)
  }
  return { requests, router, rows, row }
}

describe('KafkaRequests', () => {
  beforeEach(async () => {
    api = await loadKafkaDashboard()
    KafkaRequests = (await import('./KafkaRequests.vue')).default
  })

  afterEach(resetDashboard)

  it('links the API key of a row to the full request view', async () => {
    const { row, router } = await mountRequests()

    const link = row(joinGroup).querySelector('a')!
    expect(text(link.querySelector('.log-name')!)).toBe('JoinGroup')
    expect(link.getAttribute('href')).toBe(router.resolve({ name: 'kafkaRequest', params: { service: 'Kafka World', id: joinGroup } }).href)
  })

  it('shows the not found state in the panel for a request that is gone', async () => {
    const { requests, rows } = await mountRequests('?request=00000000-0000-4000-8000-000000000000')

    const panelText = text(requests.get('[aria-label="Request details"]').element)
    expect(panelText).toContain('Kafka request not found')
    expect(panelText).toContain('Event store size')
    expect(panelText).not.toContain('Full details')
    expect(rows()).toHaveLength(5)
  })

  it('shows API key, version, summary and error of a request', async () => {
    const { requests, row } = await mountRequests()

    expect(requests.findAll('th').map(x => x.text())).toEqual(['Time', 'Request', 'Error'])
    const cells = row(joinGroup)
    expect(text(cells.querySelector('.log-sub')!)).toMatch(/^v\d+$/)
    expect(text(cells.querySelector('.log-detail')!)).not.toBe('')
    expect(text(cells.querySelector('td.log-status')!)).toBe('None')
  })

  it('shows the error code of a response in the Error column', async () => {
    const failed = structuredClone(api.events.find(e => e.id === joinGroup)!)
    failed.data.response.errorCode = 'UNKNOWN_MEMBER_ID'
    api.stubDashboardFetch([failed])

    const { row } = await mountRequests()

    expect(text(row(joinGroup).querySelector('td.log-status')!)).toBe('UNKNOWN_MEMBER_ID')
  })

  it('has a visible heading, explains which requests it shows and offers no Only failed', async () => {
    const { requests } = await mountRequests()

    const heading = requests.get('h2')
    expect(heading.text()).toBe('Requests')
    expect(heading.classes()).not.toContain('visually-hidden')
    expect(requests.text()).toContain('producer initialization, group coordination, and offset resolution')
    expect(requests.text()).not.toContain('Only failed')
  })

  it('says that there are no requests yet', async () => {
    api.stubDashboardFetch([])

    const { requests } = await mountRequests()

    expect(requests.text()).toContain('No requests yet')
  })
})
