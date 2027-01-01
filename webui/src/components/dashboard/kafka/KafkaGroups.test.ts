import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/kafka-dashboard-api')
let KafkaGroups: typeof import('./KafkaGroups.vue').default

function group(name: string, extra: Partial<KafkaGroupInfo> = {}): KafkaGroupInfo {
  return { name, generation: 1, state: 'Stable', protocol: 'Range', members: 2, metrics: { rebalance_timestamp: 0, topics: {} }, ...extra }
}

const service = { name: 'Orders', groups: [group('foo'), group('bar', { members: 0 })] } as unknown as KafkaService

describe('KafkaGroups', () => {
  beforeEach(async () => {
    api = await loadKafkaDashboard()
    KafkaGroups = (await import('./KafkaGroups.vue')).default
  })

  afterEach(resetDashboard)

  it('right-aligns Generation and Members, the time of the last rebalancing stays text', async () => {
    const { wrapper } = await api.mountAt(KafkaGroups, { service }, '/kafka/service/Orders')

    const headers = wrapper.findAll('th')
    expect(headers.map(th => [th.text(), th.classes().includes('num')])).toEqual([
      ['Name', false], ['State', false], ['Protocol', false], ['Generation', true], ['Last Rebalancing', false], ['Members', true],
    ])
  })

  it('leaves out Protocol, Generation and Last Rebalancing of a narrow view, Name, State and Members stay', async () => {
    const { wrapper } = await api.mountAt(KafkaGroups, { service }, '/kafka/service/Orders')

    const goesFirst = (cell: { classes(): string[] }) => cell.classes().some(c => c === 'col-detail' || c === 'col-last')
    expect(wrapper.findAll('th').filter(goesFirst).map(th => th.text())).toEqual(['Protocol', 'Generation', 'Last Rebalancing'])
    expect(wrapper.findAll('tbody tr')[0].findAll('td').map(goesFirst)).toEqual([false, false, true, true, true, false])
  })

  it('mutes a group without members', async () => {
    const { wrapper } = await api.mountAt(KafkaGroups, { service }, '/kafka/service/Orders')

    const members = wrapper.findAll('tbody tr').map(row => row.findAll('td')[5])
    expect(members.map(td => td.classes().includes('num-muted'))).toEqual([false, true])
  })

  const protocolCell = async (protocol: string) => {
    const { wrapper } = await api.mountAt(KafkaGroups, { service: { ...service, groups: [group('foo', { protocol })] } }, '/kafka/service/Orders')
    return wrapper.findAll('tbody td')[2]
  }

  it('shows markup in the protocol name of a client as text', async () => {
    const cell = await protocolCell('<img src=x onerror=alert(1)>')

    expect(cell.find('img').exists()).toBe(false)
    expect(cell.text()).toBe('<img src=x onerror=alert(1)>')
  })

  it('lets a protocol name wrap between its camel case words', async () => {
    const cell = await protocolCell('RangeAssignor')

    expect(cell.text()).toBe('RangeAssignor')
    expect(cell.findAll('wbr').map(wbr => wbr.element.previousSibling?.textContent)).toEqual(['Range'])
  })
})
