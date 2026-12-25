import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { formatDateTime } from '../../../../e2e/tests/helpers/format'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { field, labelled, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/mqtt-dashboard-api')
let MqttRequest: typeof import('./MqttRequest.vue').default

// The request events of the MQTT mock (e2e/mocks/mqtt.ts), all of client 'mqtt-client-2' and one time.
const time = '2026-02-14T09:49:25.482366+01:00'
const requests = {
  connect: '93834ead-6c61-47eb-8068-c269fb3f606b',
  subscribe: '8897df7c-c3bb-4e57-8bbe-ef5a1f71d978',
  disconnect: '469a585e-9254-4c05-bbb6-3369fde147a9',
}

async function mountRequest(id: string) {
  const { wrapper } = await api.mountAt(MqttRequest, {}, { name: 'mqttRequest', params: { service: api.clusters[0].name, id } })
  // MqttRequest has more than one root node: the wrapper's element is their parent
  const view = wrapper.element
  return {
    view,
    head: view.querySelector('.detail-header')!,
    request: labelled(view, 'Request')!,
    response: labelled(view, 'Response'),
  }
}

describe('MqttRequest', () => {
  beforeEach(async () => {
    api = await loadMqttDashboard()
    MqttRequest = (await import('./MqttRequest.vue')).default
  })

  afterEach(resetDashboard)

  it('shows a Connect', async () => {
    const { head, request, response } = await mountRequest(requests.connect)

    expect(text(field(head, 'Type'))).toBe('Connect')
    expect(text(field(head, 'Time'))).toBe(formatDateTime(time))
    expect(text(field(request, 'Version'))).toBe('5 (v5)')
    expect(text(field(request, 'Clean Session'))).toBe('true')
    expect(text(field(request, 'Keep Alive'))).toBe('60')
    expect(text(field(request, 'Topic'))).toBe('sensors/123/data')
    expect(text(field(request, 'QoS'))).toBe('1')
    expect(text(field(request, 'Retain'))).toBe('true')
    expect(text(field(response!, 'Reason Code'))).toBe('0')
    expect(text(field(response!, 'Reason'))).toBe('Success')
    expect(text(field(response!, 'Session Present'))).toBe('false')
  })

  it('shows a Subscribe', async () => {
    const { head, request, response } = await mountRequest(requests.subscribe)

    expect(text(field(head, 'Type'))).toBe('Subscribe')
    expect(text(field(head, 'Time'))).toBe(formatDateTime(time))
    expect(tableRows(labelled(request, 'Topics')!)).toEqual([['sensors/123/data', '1 (at least once)']])
    expect(tableRows(labelled(response!, 'Topics')!)).toEqual([['1']])
  })

  it('shows a Disconnect without a response', async () => {
    const { head, request, response } = await mountRequest(requests.disconnect)

    expect(text(field(head, 'Type'))).toBe('Disconnect')
    expect(text(field(head, 'Time'))).toBe(formatDateTime(time))
    expect(text(field(request, 'Reason'))).toBe('0 (Normal disconnection)')
    expect(response).toBeUndefined()
  })

  it('shows the error of the response of a refused Connect', async () => {
    const { response } = await mountRequest('5d2c8f0e-7a41-4c36-b1d4-2e9a6f3c0b11')

    expect(text(field(response!, 'Reason Code'))).toBe('144')
    expect(text(field(response!, 'Error'))).toBe("will topic 'home/other' does not match lastWill topic 'sensors/status' of server Broker")
  })

  it('shows the error of a Disconnect of the server', async () => {
    const { request } = await mountRequest('5d2c8f0e-7a41-4c36-b1d4-2e9a6f3c0b12')

    expect(text(field(request, 'Reason'))).toBe('149 (Packet too large)')
    expect(text(field(request, 'Error'))).toBe('packet size 2048 exceeds maximumPacketSize 1200 of server Broker')
  })

  it('shows a message for an unknown request', async () => {
    const { view } = await mountRequest('unknown')

    expect(text(view)).toContain('MQTT Request not found')
  })
})
