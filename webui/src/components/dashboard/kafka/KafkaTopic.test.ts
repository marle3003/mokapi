import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, tableRows, tabNames, selectedTab, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the log of the messages and the schemas of the configuration have their own tests
vi.mock('./KafkaMessages.vue', () => ({ default: { render: () => null } }))
vi.mock('./TopicConfig.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/kafka-dashboard-api')

let KafkaTopic: typeof import('./KafkaTopic.vue').default

// The topics of the Kafka mock (e2e/mocks/kafka.ts): mokapi.shop.products has three partitions and a group,
// orders.{region}.{eventType} is a template with the instance orders.us.created.
// The view gets the name of the topic and doesn't read it from the route, so the search can show a topic beside its results:
// the route here is the log of the service.
async function mountTopic(topic: string, hash = '') {
  const { wrapper } = await api.mountAt(KafkaTopic, { service: { name: 'Kafka World', topics: api.clusters[0].topics }, name: topic }, { name: 'kafkaServiceLog', params: { service: 'Kafka World' }, hash })
  return wrapper
}

describe('KafkaTopic', () => {
  beforeEach(async () => {
    api = await loadKafkaDashboard()
    KafkaTopic = (await import('./KafkaTopic.vue')).default
  })

  afterEach(resetDashboard)

  it('has no card', async () => {
    const wrapper = await mountTopic('mokapi.shop.products')

    expect(wrapper.find('.card').exists()).toBe(false)
  })

  it('names the topic, with its summary and the badge of the protocol', async () => {
    const info = region((await mountTopic('mokapi.shop.products')).element, 'Info')

    expect(text(labelled(info, 'Topic'))).toBe('mokapi.shop.products')
    expect(text(labelled(info, 'Type of API'))).toBe('Kafka')
    expect(text(labelled(info, 'Summary'))).toBe('Though literature second anywhere fortnightly am this either so me.')
  })

  it('has the star that pins the topic, the list has none', async () => {
    const wrapper = await mountTopic('mokapi.shop.products')
    const star = wrapper.get('button[aria-label="Pin mokapi.shop.products"]')
    expect(star.attributes('aria-pressed')).toBe('false')

    await star.trigger('click')

    expect(star.attributes('aria-pressed')).toBe('true')
  })

  it('names a template with its parameters marked', async () => {
    const wrapper = await mountTopic('orders.{region}.{eventType}')
    const name = labelled(wrapper.element, 'Topic Template')!

    expect(text(name)).toBe('orders.{region}.{eventType}')
    expect([...name.querySelectorAll('.param')].map(p => p.textContent)).toEqual(['{region}', '{eventType}'])
  })

  it('has the tabs Messages, Partitions, Groups and Configs, a template has Messages and Configs', async () => {
    const topic = await mountTopic('mokapi.shop.products')
    expect(tabNames(topic)).toEqual(['Messages', 'Partitions', 'Groups', 'Configs'])
    expect(selectedTab(topic)).toEqual(['Messages'])

    const template = await mountTopic('orders.{region}.{eventType}')
    expect(tabNames(template)).toEqual(['Messages', 'Configs'])
  })

  it('lists the partitions in their tab, the offsets right-aligned', async () => {
    const wrapper = await mountTopic('mokapi.shop.products', '#tab-partitions')
    const partitions = labelled(wrapper.element, 'Topic Partitions') ?? wrapper.get('table').element

    expect(tableRows(partitions)).toEqual([['0', '0', '4', '1'], ['1', '0', '3', '1'], ['2', '0', '3', '1']])
    expect([...partitions.querySelectorAll('thead th')].map(th => th.classList.contains('num'))).toEqual([false, true, true, true])
  })

  it('lists the instances of a template, the counts right-aligned', async () => {
    const wrapper = await mountTopic('orders.{region}.{eventType}')
    const instances = labelled(wrapper.element, 'Topics')!

    expect(tableRows(instances).map(row => row[0])).toEqual(['orders.us.created'])
    expect([...instances.querySelectorAll('thead th')].map(th => th.classList.contains('num'))).toEqual([false, true, true])
  })

  it('says that the topic is not in the cluster', async () => {
    const wrapper = await mountTopic('nope')

    expect(wrapper.find('h3').text()).toBe('Kafka topic "nope" not found')
    expect(wrapper.find('[role="tablist"]').exists()).toBe(false)
  })
})
