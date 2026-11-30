import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { MockEvent } from '@/test-support/dashboard-api'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let host: typeof import('@/test-support/breadcrumb-host')

const message: MockEvent = {
  id: 'm1',
  traits: { namespace: 'mqtt', name: 'MQTT Temperature Sensor API', type: 'message', topic: 'home/livingroom/temperature' },
  time: '2026-02-13T09:49:25.482366+01:00',
  data: { topic: 'home/livingroom/temperature', messageId: 'TemperatureMeasurement', message: { value: '{}' }, clientId: 'c1' },
} as MockEvent

const request: MockEvent = {
  id: 'r1',
  traits: { namespace: 'mqtt', name: 'MQTT Temperature Sensor API', type: 'request', clientId: 'c1' },
  time: '2026-02-14T09:49:25.482366+01:00',
  data: { type: 14, request: { reason: 0 } },
} as MockEvent

describe('MQTT breadcrumb tail', () => {
  beforeEach(async () => {
    vi.resetModules()
    host = await import('@/test-support/breadcrumb-host')
  })

  afterEach(() => vi.unstubAllGlobals())

  it('a message shows the service, the topic and Message', async () => {
    const Message = (await import('./Message.vue')).default
    const view = await host.mountForTail(Message, { name: 'mqttMessage', params: { id: 'm1' } }, [message])

    expect(host.tailTexts(view)).toEqual(['MQTT Temperature Sensor API', 'home/livingroom/temperature', 'Message'])
    expect(host.tailOf(view)[1].to).toEqual({ name: 'mqttTopic', params: { service: 'MQTT Temperature Sensor API', topic: 'home/livingroom/temperature' } })
  })

  it('a request shows only Request, the service is in the base of the service view', async () => {
    const MqttRequest = (await import('./MqttRequest.vue')).default
    const view = await host.mountForTail(MqttRequest, { name: 'mqttRequest', params: { service: 'MQTT Temperature Sensor API', id: 'r1' } }, [request])

    expect(host.tailTexts(view)).toEqual(['Request'])
  })

  it('has no tail for an unknown message', async () => {
    const Message = (await import('./Message.vue')).default
    const view = await host.mountForTail(Message, { name: 'mqttMessage', params: { id: 'unknown' } })

    expect(host.tailTexts(view)).toEqual([])
  })
})
