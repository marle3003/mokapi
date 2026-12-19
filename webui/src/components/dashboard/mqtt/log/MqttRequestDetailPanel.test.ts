import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { formatDateTime } from '../../../../../e2e/tests/helpers/format'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { content, field, hasElementWithText, openTab, selectedTab, tabNames, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/mqtt-dashboard-api')
let MqttRequestDetailPanel: typeof import('./MqttRequestDetailPanel.vue').default

// The request events of the MQTT mock (e2e/mocks/mqtt.ts)
const time = '2026-02-14T09:49:25.482366+01:00'
const connect = '93834ead-6c61-47eb-8068-c269fb3f606b'
const disconnect = '469a585e-9254-4c05-bbb6-3369fde147a9'
// of mqtt-client-1: a refused CONNECT and a DISCONNECT of the server
const rejectedConnect = '5d2c8f0e-7a41-4c36-b1d4-2e9a6f3c0b11'
const tooLarge = '5d2c8f0e-7a41-4c36-b1d4-2e9a6f3c0b12'

async function mountPanel(requestId: string, clientId = 'mqtt-client-2') {
  const service = api.clusters[0].name
  const { wrapper } = await api.mountAt(
    MqttRequestDetailPanel,
    { service, requestId },
    { name: 'mqttClient', params: { service, clientId } },
  )
  return wrapper
}

describe('MqttRequestDetailPanel', () => {
  beforeEach(async () => {
    api = await loadMqttDashboard()
    MqttRequestDetailPanel = (await import('./MqttRequestDetailPanel.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the type and time in the head', async () => {
    const panel = await mountPanel(connect)

    expect(text(field(panel.element, 'Type'))).toBe('Connect')
    expect(text(field(panel.element, 'Time'))).toBe(formatDateTime(time))
  })

  it('has the sub tabs Request and Response, Request is selected', async () => {
    const panel = await mountPanel(connect)

    expect(tabNames(panel)).toEqual(['Request', 'Response'])
    expect(selectedTab(panel)).toEqual(['Request'])
    expect(text(field(content(panel), 'Clean Session'))).toBe('true')
    expect(text(field(content(panel), 'Keep Alive'))).toBe('60')

    await openTab(panel, 'Response')

    expect(selectedTab(panel)).toEqual(['Response'])
    expect(text(field(content(panel), 'Reason'))).toBe('Success')
    expect(text(field(content(panel), 'Session Present'))).toBe('false')
  })

  it('has only the Request tab for a request without a response', async () => {
    const panel = await mountPanel(disconnect)

    expect(text(field(panel.element, 'Type'))).toBe('Disconnect')
    expect(tabNames(panel)).toEqual(['Request'])
    expect(text(field(content(panel), 'Reason'))).toBe('0 (Normal disconnection)')
  })

  it('shows the reason code and the error of a refused Connect in the Response tab', async () => {
    const panel = await mountPanel(rejectedConnect, 'mqtt-client-1')

    await openTab(panel, 'Response')

    expect(text(field(content(panel), 'Reason Code'))).toBe('144')
    expect(text(field(content(panel), 'Error'))).toBe("will topic 'home/other' does not match lastWill topic 'sensors/status' of server Broker")
  })

  it('shows the reason and the error of a Disconnect of the server', async () => {
    const panel = await mountPanel(tooLarge, 'mqtt-client-1')

    expect(text(field(content(panel), 'Reason'))).toBe('149 (Packet too large)')
    expect(text(field(content(panel), 'Error'))).toBe('packet size 2048 exceeds maximumPacketSize 1200 of server Broker')
  })

  it('has no Error field for a request without an error', async () => {
    const panel = await mountPanel(disconnect)

    expect(text(field(content(panel), 'Reason'))).toBe('0 (Normal disconnection)')
    expect(hasElementWithText(content(panel), 'Error')).toBe(false)
  })
})
