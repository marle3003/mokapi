import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/mqtt-dashboard-api')
let Server: typeof import('./Server.vue').default

// The server Broker of the MQTT mock (e2e/mocks/mqtt.ts) has an mqtt server binding.
async function mountServer(server: string) {
  const { withBreadcrumb } = await import('@/test-support/breadcrumb-host')
  const { wrapper } = await api.mountAt(withBreadcrumb(Server), {}, { name: 'mqttServer', params: { service: api.clusters[0].name, server } })
  return wrapper
}

describe('MQTT Server', () => {
  beforeEach(async () => {
    api = await loadMqttDashboard()
    Server = (await import('./Server.vue')).default
  })

  afterEach(resetDashboard)

  it('names the server and links its cluster', async () => {
    const info = region((await mountServer('Broker')).element, 'Info')

    expect(text(labelled(info, 'Server Name'))).toBe('Broker')
    expect(text(labelled(info, 'Type of API'))).toBe('MQTT')
    expect(text(labelled(info, 'Cluster'))).toBe('MQTT Temperature Sensor API')
    expect(text(labelled(info, 'Host'))).toBe('localhost:1883')
  })

  it('lists the bindings by name, objects as compact JSON', async () => {
    const rows = tableRows(labelled((await mountServer('Broker')).element, 'Bindings')!)

    expect(rows.map(row => row[0])).toEqual(['bindingVersion', 'cleanSession', 'clientId', 'keepAlive', 'lastWill', 'maximumPacketSize', 'sessionExpiryInterval'])
    expect(rows.find(row => row[0] === 'lastWill')![1]).toBe('{"message":"offline","qos":1,"retain":true,"topic":"sensors/status"}')
  })

  it('says that the server is not there', async () => {
    const wrapper = await mountServer('Nope')

    expect(wrapper.find('h3').text()).toBe('MQTT server not found')
  })
})
