import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/kafka-dashboard-api')

// the view sets its part of the breadcrumb, so it needs the host of a service view
async function hosted(view: Parameters<typeof import('@/test-support/breadcrumb-host').withBreadcrumb>[0]) {
  return (await import('@/test-support/breadcrumb-host')).withBreadcrumb(view)
}
let KafkaGroup: typeof import('./KafkaGroup.vue').default

// The group foo of the Kafka mock (e2e/mocks/kafka.ts): members julie (leader) and hermann.
async function mountGroup(group: string) {
  const { wrapper } = await api.mountAt(await hosted(KafkaGroup), {}, { name: 'kafkaGroup', params: { service: 'Kafka World', group } })
  return wrapper
}

describe('KafkaGroup', () => {
  beforeEach(async () => {
    api = await loadKafkaDashboard()
    KafkaGroup = (await import('./KafkaGroup.vue')).default
  })

  afterEach(resetDashboard)

  it('has no card: header, members and offsets lie on the background', async () => {
    const wrapper = await mountGroup('foo')

    expect(wrapper.find('.card').exists()).toBe(false)
  })

  it('names the group and says to which cluster, state and protocol it belongs', async () => {
    const view = (await mountGroup('foo')).element
    const info = region(view, 'Info')

    expect(text(labelled(info, 'Group Name'))).toBe('foo')
    expect(text(labelled(info, 'Type of API'))).toBe('Kafka')
    expect(text(labelled(info, 'Cluster'))).toBe('Kafka World')
    expect(text(labelled(info, 'State'))).toBe('Stable')
    expect(text(labelled(info, 'Protocol'))).toBe('Range')
  })

  it('lists the members with the leader marked, the heartbeat right-aligned', async () => {
    const wrapper = await mountGroup('foo')
    const members = labelled(wrapper.element, 'Members')!

    expect(tableRows(members).map(row => row[1])).toEqual(['julie', 'hermann'])
    expect(members.querySelector('tbody tr:first-child [aria-label="Group leader"]')).not.toBeNull()
    expect(members.querySelector('tbody tr:nth-child(2) [aria-label="Group leader"]')).toBeNull()
    expect([...members.querySelectorAll('th')].map(th => th.classList.contains('num'))).toEqual([false, false, false, false, true])
  })

  it('lists the committed offsets with the numbers right-aligned', async () => {
    const wrapper = await mountGroup('foo')
    const offsets = labelled(wrapper.element, 'Committed Offsets')!

    expect(tableRows(offsets)).toEqual([['mokapi.shop.products', '0', '1', '10']])
    expect([...offsets.querySelectorAll('thead th')].map(th => th.classList.contains('num'))).toEqual([false, true, true, true])
  })

  it('does not mute partition 0, it is an id and no empty count', async () => {
    const wrapper = await mountGroup('foo')
    const partition = labelled(wrapper.element, 'Committed Offsets')!.querySelector('tbody td:nth-child(2)')!

    expect(partition.textContent).toBe('0')
    expect(partition.classList).toContain('num')
    expect(partition.classList).not.toContain('num-muted')
  })

  it('says that the group is not there instead of an empty page', async () => {
    const wrapper = await mountGroup('nope')

    expect(wrapper.find('h3').text()).toBe('Kafka group "nope" not found')
    expect(wrapper.find('table').exists()).toBe(false)
  })

  it('says why a table is empty instead of showing only its header', async () => {
    const wrapper = await mountGroup('bar')

    expect(wrapper.text()).toContain('This group has committed no offsets yet.')
    expect(labelled(wrapper.element, 'Committed Offsets')?.tagName).not.toBe('TABLE')
    expect(wrapper.find('table[aria-label="Committed Offsets"]').exists()).toBe(false)
    expect(wrapper.find('table[aria-label="Members"]').exists()).toBe(true)
  })
})
