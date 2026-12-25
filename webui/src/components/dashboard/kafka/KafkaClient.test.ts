import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the logs of the client have their own tests
vi.mock('./KafkaMessages.vue', () => ({ default: { render: () => null } }))
vi.mock('./KafkaRequests.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/kafka-dashboard-api')

// the view sets its part of the breadcrumb, so it needs the host of a service view
async function hosted(view: Parameters<typeof import('@/test-support/breadcrumb-host').withBreadcrumb>[0]) {
  return (await import('@/test-support/breadcrumb-host')).withBreadcrumb(view)
}
let KafkaClient: typeof import('./KafkaClient.vue').default

async function mountClient(clientId: string) {
  const { wrapper } = await api.mountAt(await hosted(KafkaClient), {}, { name: 'kafkaClient', params: { service: 'Kafka World', clientId } })
  return wrapper
}

describe('KafkaClient', () => {
  beforeEach(async () => {
    api = await loadKafkaDashboard()
    KafkaClient = (await import('./KafkaClient.vue')).default
  })

  afterEach(resetDashboard)

  it('has no card', async () => {
    const wrapper = await mountClient('consumer-1')

    expect(wrapper.find('.card').exists()).toBe(false)
  })

  it('names the client and shows its address and software', async () => {
    const info = region((await mountClient('consumer-1')).element, 'Info')

    expect(text(labelled(info, 'ClientId'))).toBe('consumer-1')
    expect(text(labelled(info, 'Type of API'))).toBe('Kafka')
    expect(text(labelled(info, 'Address'))).toBe('127.0.0.1:15001')
    expect(text(labelled(info, 'Client Software'))).toBe('mokapi 1.0')
  })

  it('lists the groups of the client with a link to member and group', async () => {
    const wrapper = await mountClient('consumer-1')
    const groups = labelled(wrapper.element, 'Groups')!

    expect(tableRows(groups)).toEqual([['julie', 'foo']])
    expect(groups.querySelector('a[href$="/groups/foo/julie"]')).not.toBeNull()
    expect(groups.querySelector('a[href$="/groups/foo"]')).not.toBeNull()
  })

  it('says that the client is not there instead of an empty page', async () => {
    const wrapper = await mountClient('nobody')

    expect(wrapper.find('h3').text()).toBe('Kafka client "nobody" not found')
  })
})
