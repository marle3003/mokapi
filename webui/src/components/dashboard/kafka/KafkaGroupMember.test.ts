import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/kafka-dashboard-api')

// the view sets its part of the breadcrumb, so it needs the host of a service view
async function hosted(view: Parameters<typeof import('@/test-support/breadcrumb-host').withBreadcrumb>[0]) {
  return (await import('@/test-support/breadcrumb-host')).withBreadcrumb(view)
}
let KafkaGroupMember: typeof import('./KafkaGroupMember.vue').default

// The members of the groups foo (julie is the leader, hermann) and bar (george, ursula without a client)
// in the Kafka mock (e2e/mocks/kafka.ts).
async function mountMember(group: string, member: string) {
  const { wrapper } = await api.mountAt(await hosted(KafkaGroupMember), {}, { name: 'kafkaGroupMember', params: { service: 'Kafka World', group, member } })
  return wrapper
}

describe('KafkaGroupMember', () => {
  beforeEach(async () => {
    api = await loadKafkaDashboard()
    KafkaGroupMember = (await import('./KafkaGroupMember.vue')).default
  })

  afterEach(resetDashboard)

  it('has no card', async () => {
    const wrapper = await mountMember('foo', 'julie')

    expect(wrapper.find('.card').exists()).toBe(false)
  })

  it('names the member with a star for the leader, and links its group and its client', async () => {
    const info = region((await mountMember('foo', 'julie')).element, 'Info')

    expect(text(labelled(info, 'Member Name'))).toBe('julie')
    expect(labelled(info, 'Member Name')!.querySelector('.bi-star-fill')).not.toBeNull()
    expect(info.querySelector('a[href$="/groups/foo"]')?.textContent?.trim()).toBe('foo')
    expect(info.querySelector('a[href$="/clients/consumer-1"]')?.textContent?.trim()).toBe('consumer-1')
  })

  it('shows a dash for a member without a client, and no star for a member that is no leader', async () => {
    const info = region((await mountMember('bar', 'ursula')).element, 'Info')

    expect(text(labelled(info, 'Client'))).toBe('-')
    expect(info.querySelector('a[href*="/clients/"]')).toBeNull()
    expect(labelled(info, 'Member Name')!.querySelector('.bi-star-fill')).toBeNull()
  })

  it('lists the partitions of the member by topic, the numbers right-aligned', async () => {
    const wrapper = await mountMember('foo', 'julie')
    const partitions = labelled(wrapper.element, 'Partitions')!

    expect(tableRows(partitions).map(row => row.slice(0, 2))).toEqual([
      ['mokapi.shop.products', '0'], ['mokapi.shop.products', '1'], ['mokapi.shop.userSignedUp', '0'],
    ])
    expect([...partitions.querySelectorAll('thead th')].map(th => th.classList.contains('num'))).toEqual([false, true, true, true])
  })

  it('does not mute partition 0, it is an id and no empty count', async () => {
    const wrapper = await mountMember('foo', 'julie')
    const partition = labelled(wrapper.element, 'Partitions')!.querySelector('tbody td:nth-child(2)')!

    expect(partition.textContent).toBe('0')
    expect(partition.classList).not.toContain('num-muted')
  })

  it('shows a dash where the group has committed nothing for the partition', async () => {
    const wrapper = await mountMember('foo', 'julie')
    const rows = tableRows(labelled(wrapper.element, 'Partitions')!)
    const lastRow = rows[rows.length - 1]

    expect(lastRow.slice(2)).toEqual(['-', '-'])
  })

  it('says that the member is not in the group', async () => {
    const wrapper = await mountMember('foo', 'nobody')

    expect(wrapper.find('h3').text()).toBe('Kafka group member "nobody" not found')
  })

  it('says that the group is not there', async () => {
    const wrapper = await mountMember('nope', 'julie')

    expect(wrapper.find('h3').text()).toBe('Kafka group "nope" not found')
  })
})
