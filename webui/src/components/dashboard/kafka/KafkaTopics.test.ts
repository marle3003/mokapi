import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text, tableRows } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/kafka-dashboard-api')
let KafkaTopics: typeof import('./KafkaTopics.vue').default

function topic(name: string, extra: Partial<KafkaTopicInfo> = {}): KafkaTopicInfo {
  return { name, summary: '', messages: 0, tags: [], metrics: { messages_total: 0, message_timestamp: 0 }, ...extra }
}

function service(topics: KafkaTopicInfo[]): KafkaService {
  return { name: 'Orders', topics } as unknown as KafkaService
}

const orders = () => service([
  topic('shop.orders', { summary: 'New orders', tags: [{ name: 'orders' } as Tag], metrics: { messages_total: 12, message_timestamp: 1_700_000_000 } }),
  topic('shop.payments', { summary: 'Payments of the shop' }),
  topic('shipments.{region}', {
    parameters: ['region'],
    instances: [{ name: 'shipments.eu' }, { name: 'shipments.us' }] as ChannelInstance[],
    metrics: { messages_total: 3, message_timestamp: 1_700_000_100 },
  }),
])

async function mountTable(props: { service: KafkaService } = { service: orders() }) {
  return api.mountAt(KafkaTopics, props, '/kafka/service/Orders')
}

const bodyRows = (wrapper: VueWrapper) => [...wrapper.element.querySelectorAll('tbody tr')]
const names = (wrapper: VueWrapper) => bodyRows(wrapper).map(row => text(row.querySelector('td')))

async function filterBy(wrapper: VueWrapper, value: string) {
  await wrapper.get('input[type="search"]').setValue(value)
  await flushPromises()
}

describe('KafkaTopics', () => {
  beforeEach(async () => {
    api = await loadKafkaDashboard()
    KafkaTopics = (await import('./KafkaTopics.vue')).default
  })

  afterEach(resetDashboard)

  it('has the columns Name, Summary, Messages and Last, and no Failed, named Topics', async () => {
    const { wrapper } = await mountTable()

    const table = wrapper.get('table')
    expect(table.attributes('aria-label')).toBe('Topics')
    expect(table.findAll('th').map(th => th.text())).toEqual(['Name', 'Summary', 'Messages', 'Last'])
    expect(table.findAll('th').find(th => th.text() === 'Last')!.attributes('title')).toBe('Time of the last message')
  })

  it('marks Summary and Last, so that a narrow view can leave them out', async () => {
    const { wrapper } = await mountTable()

    expect(wrapper.findAll('th.col-summary').map(th => th.text())).toEqual(['Summary'])
    expect(wrapper.findAll('th.col-last').map(th => th.text())).toEqual(['Last'])
    expect(wrapper.findAll('td.col-summary')).toHaveLength(3)
    expect(wrapper.findAll('td.col-last')).toHaveLength(3)
  })

  it('has no title and no card: the tab names the table', async () => {
    const { wrapper } = await mountTable()

    expect(wrapper.find('h2').exists()).toBe(false)
    expect(wrapper.find('.card').exists()).toBe(false)
  })

  it('lists the topics with their summary, messages and the time of the last message', async () => {
    const { wrapper } = await mountTable()

    const rows = tableRows(wrapper.get('table').element)
    const time = expect.stringMatching(/\d{4}-\d{2}-\d{2}|\d{2}:\d{2}/)
    expect(rows.map(r => r.slice(1))).toEqual([
      ['', '3', time],
      ['New orders', '12', time],
      ['Payments of the shop', '0', 'never'],
    ])
    // a template names its topics
    expect(rows[0][0]).toContain('shipments.{region}')
    expect(rows[0][0]).toContain('2 topics')
  })

  it('mutes a zero and never, and right-aligns the numbers', async () => {
    const { wrapper } = await mountTable()

    const payments = bodyRows(wrapper).find(row => text(row.querySelector('td'))?.startsWith('shop.payments'))!
    expect(payments.children[2].classList.contains('num-muted')).toBe(true)
    expect(payments.children[3].classList.contains('num-muted')).toBe(true)
    expect(wrapper.findAll('th.num').map(th => th.text())).toEqual(['Messages', 'Last'])
    const orders = bodyRows(wrapper).find(row => text(row.querySelector('td')) === 'shop.orders')!
    expect(orders.children[2].classList.contains('num-muted')).toBe(false)
  })

  it('links the topic and pins it', async () => {
    const { wrapper, router } = await mountTable()

    const row = bodyRows(wrapper).find(r => text(r.querySelector('td')) === 'shop.orders')!
    expect(row.querySelector('a')!.getAttribute('href')).toBe(router.resolve({ name: 'kafkaTopic', params: { service: 'Orders', topic: 'shop.orders' } }).href)
    expect(row.querySelector('[aria-label="Pin shop.orders"]')).not.toBeNull()
  })

  it('says so when the service has no topics, and offers no filter', async () => {
    const { wrapper } = await mountTable({ service: service([]) })

    expect(wrapper.get('h3').text()).toBe('No topics')
    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.find('input[type="search"]').exists()).toBe(false)
  })

  // the API leaves an empty list out of the JSON
  it('says so when the API leaves out the topics', async () => {
    const { wrapper } = await mountTable({ service: { name: 'Orders' } as KafkaService })

    expect(wrapper.get('h3').text()).toBe('No topics')
    expect(wrapper.find('table').exists()).toBe(false)
  })

  describe('text filter', () => {
    it('is in the toolbar of the tag filter and keeps the topics with the text in name or summary, in any case', async () => {
      const { wrapper } = await mountTable()
      const filter = wrapper.get('input[type="search"]')
      expect(filter.attributes('aria-label')).toBe('Filter topics')
      expect(filter.element.parentElement!.querySelector('[aria-label="Group rows"]')).not.toBeNull()

      await filterBy(wrapper, 'PAYMENTS')
      expect(names(wrapper)).toEqual(['shop.payments'])

      await filterBy(wrapper, 'new orders')
      expect(names(wrapper)).toEqual(['shop.orders'])
    })

    it('says that nothing matches, and Clear filter brings the table back', async () => {
      const { wrapper } = await mountTable()

      await filterBy(wrapper, 'zzz')

      expect(wrapper.get('h3').text()).toBe('No match for "zzz"')
      expect(wrapper.find('table').exists()).toBe(false)

      await wrapper.findAll('button').find(b => b.text() === 'Clear filter')!.trigger('click')

      expect((wrapper.get('input[type="search"]').element as HTMLInputElement).value).toBe('')
      expect(bodyRows(wrapper)).toHaveLength(3)
    })
  })

  it('shows the headings of a table grouped by tag over all four columns', async () => {
    const subject = service([topic('a', { tags: [{ name: 'orders' } as Tag] }), topic('b')])
    const { wrapper } = await mountTable({ service: subject })

    await wrapper.findAll('[aria-label="Group rows"] button')[1].trigger('click')
    await flushPromises()

    const headings = wrapper.findAll('.tag-group-heading th')
    expect(headings.map(h => h.text())).toEqual(['orders', 'Untagged'])
    expect(headings.every(h => h.attributes('colspan') === '4')).toBe(true)
  })
})
