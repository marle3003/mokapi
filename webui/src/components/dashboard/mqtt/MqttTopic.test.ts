import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, selectedTab, tableRows, tabNames, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the log of the messages and the schemas of the configuration have their own tests
vi.mock('./MqttMessages.vue', () => ({ default: { render: () => null } }))
vi.mock('./MqttTopicConfig.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/mqtt-dashboard-api')
let MqttTopic: typeof import('./MqttTopic.vue').default

// The topics of the MQTT mock (e2e/mocks/mqtt.ts): home/livingroom/temperature has two operations,
// sensors/{sensorId}/data is a template.
// The view gets the name of the topic and doesn't read it from the route, so the search can show a topic beside its results:
// the route here is the log of the service.
async function mountTopic(topic: string, hash = '') {
  const service = { name: api.clusters[0].name, topics: api.clusters[0].topics }
  const { wrapper } = await api.mountAt(MqttTopic, { service, name: topic }, { name: 'mqttServiceLog', params: { service: service.name }, hash })
  return wrapper
}

describe('MqttTopic', () => {
  beforeEach(async () => {
    api = await loadMqttDashboard()
    MqttTopic = (await import('./MqttTopic.vue')).default
  })

  afterEach(resetDashboard)

  it('has no card', async () => {
    const wrapper = await mountTopic('home/livingroom/temperature')

    expect(wrapper.find('.card').exists()).toBe(false)
  })

  it('has the star that pins the topic, the instance of a template pins its own page', async () => {
    const star = (await mountTopic('home/livingroom/temperature')).get('button[aria-label="Pin home/livingroom/temperature"]')
    expect(star.attributes('aria-pressed')).toBe('false')

    await star.trigger('click')

    expect(star.attributes('aria-pressed')).toBe('true')
    expect((await mountTopic('sensors/123/data')).find('button[aria-label="Pin sensors/123/data"]').exists()).toBe(true)
  })

  it('names the topic with the badge of the protocol, and has the tabs Messages and Config', async () => {
    const wrapper = await mountTopic('home/livingroom/temperature')
    const info = region(wrapper.element, 'Info')

    expect(text(labelled(info, 'Topic'))).toBe('home/livingroom/temperature')
    expect(text(labelled(info, 'Type of API'))).toBe('MQTT')
    expect(tabNames(wrapper)).toEqual(['Messages', 'Config'])
    expect(selectedTab(wrapper)).toEqual(['Messages'])
    expect(region(wrapper.element, 'Channel Data')).toBeDefined()
  })

  it('names a template with its parameters marked', async () => {
    const wrapper = await mountTopic('sensors/{sensorId}/data')
    const name = labelled(wrapper.element, 'Topic Template')!

    expect(text(name)).toBe('sensors/{sensorId}/data')
    expect([...name.querySelectorAll('.param')].map(p => p.textContent)).toEqual(['{sensorId}'])
  })

  it('names an instance of a template as a topic', async () => {
    const wrapper = await mountTopic('sensors/123/data')

    expect(text(labelled(wrapper.element, 'Topic'))).toBe('sensors/123/data')
  })

  it('lists the instances of a template in the Messages tab, the counts right-aligned', async () => {
    const wrapper = await mountTopic('sensors/{sensorId}/data')
    const instances = labelled(wrapper.element, 'Topics')!

    expect(tableRows(instances).map(row => row[0])).toEqual(['sensors/123/data', 'sensors/456/data'])
    expect([...instances.querySelectorAll('thead th')].map(th => th.classList.contains('num'))).toEqual([false, true, true])
  })

  it('says that the topic is not in the cluster', async () => {
    const wrapper = await mountTopic('nope')

    expect(wrapper.find('h3').text()).toBe('MQTT topic "nope" not found')
    expect(wrapper.find('[role="tablist"]').exists()).toBe(false)
  })
})
