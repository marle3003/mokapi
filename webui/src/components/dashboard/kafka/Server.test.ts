import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/kafka-dashboard-api')
let Server: typeof import('./Server.vue').default

// The server Broker of the Kafka mock (e2e/mocks/kafka.ts) has the bindings log.retention.bytes 1024 and
// log.retention 5000 (milliseconds).
async function mountServer(server: string) {
  const { withBreadcrumb } = await import('@/test-support/breadcrumb-host')
  const { wrapper } = await api.mountAt(withBreadcrumb(Server), {}, { name: 'kafkaServer', params: { service: 'Kafka World', server } })
  return wrapper
}

describe('Kafka Server', () => {
  beforeEach(async () => {
    api = await loadKafkaDashboard()
    Server = (await import('./Server.vue')).default
  })

  afterEach(resetDashboard)

  it('names the server and links its cluster', async () => {
    const info = region((await mountServer('Broker')).element, 'Info')

    expect(text(labelled(info, 'Server Name'))).toBe('Broker')
    expect(text(labelled(info, 'Type of API'))).toBe('Kafka')
    expect(text(labelled(info, 'Cluster'))).toBe('Kafka World')
    expect(text(labelled(info, 'Host'))).toBe('localhost:9092')
  })

  it('shows sizes and durations of the bindings as people read them', async () => {
    const wrapper = await mountServer('Broker')

    expect(tableRows(labelled(wrapper.element, 'Bindings')!)).toEqual([['log.retention.bytes', '1.02 kB'], ['log.retention', '5 [sec]']])
  })

  it('says that the server is not there', async () => {
    const wrapper = await mountServer('Nope')

    expect(wrapper.find('h3').text()).toBe('Kafka server not found')
  })
})
