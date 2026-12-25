import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the logs of the client have their own tests
vi.mock('./MqttMessages.vue', () => ({ default: { render: () => null } }))
vi.mock('./MqttRequests.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/mqtt-dashboard-api')
let MqttClient: typeof import('./MqttClient.vue').default

// The clients of the MQTT mock (e2e/mocks/mqtt.ts).
async function mountClient(clientId: string) {
  const { withBreadcrumb } = await import('@/test-support/breadcrumb-host')
  const { wrapper } = await api.mountAt(withBreadcrumb(MqttClient), {}, { name: 'mqttClient', params: { service: api.clusters[0].name, clientId } })
  return wrapper
}

describe('MqttClient', () => {
  beforeEach(async () => {
    api = await loadMqttDashboard()
    MqttClient = (await import('./MqttClient.vue')).default
  })

  afterEach(resetDashboard)

  it('has no card', async () => {
    const wrapper = await mountClient('mqtt-client-1')

    expect(wrapper.find('.card').exists()).toBe(false)
  })

  it('names the client, links its cluster and shows address, broker and protocol version', async () => {
    const info = region((await mountClient('mqtt-client-1')).element, 'Info')

    expect(text(labelled(info, 'Client Id'))).toBe('mqtt-client-1')
    expect(text(labelled(info, 'Type of API'))).toBe('MQTT')
    expect(text(labelled(info, 'Cluster'))).toBe('MQTT Temperature Sensor API')
    expect(info.querySelector('a')?.getAttribute('href')).toBe('/mqtt/service/MQTT%20Temperature%20Sensor%20API')
    expect(text(labelled(info, 'Address'))).toBe('127.0.0.1:83374')
    expect(text(labelled(info, 'Broker'))).toBe('localhost:1883')
    expect(text(labelled(info, 'Protocol Version'))).toBe('4 (v3.1.1)')
  })

  it('says that the client is not there instead of an empty page', async () => {
    const wrapper = await mountClient('nobody')

    expect(wrapper.find('h3').text()).toBe('MQTT client "nobody" not found')
  })
})
