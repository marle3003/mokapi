import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { MockEvent } from '@/test-support/dashboard-api'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let host: typeof import('@/test-support/breadcrumb-host')

const service = 'WebSocket Chat API'

const message: MockEvent = {
  id: 'm1',
  traits: { namespace: 'websocket', name: service, channel: '/chat', type: 'message', clientId: 'c1' },
  time: '2026-02-13T09:49:25.482366+01:00',
  data: {
    channel: '/chat', message: { value: '{}' }, messageId: 'ChatMessage', api: service, direction: 'send',
    client: { id: 'c1', address: '127.0.0.1:53211', server: 'localhost:8080' },
  },
} as MockEvent

const connection: MockEvent = {
  id: 'e1',
  traits: { namespace: 'websocket', name: service, channel: '/chats/general', type: 'connection', clientId: 'c1' },
  time: '2026-02-13T09:50:26.100000+01:00',
  data: { type: 'connect', channel: '/chats/general', client: { id: 'c1', address: '127.0.0.1:53211', server: 'localhost:8080' } },
} as MockEvent

describe('Websocket breadcrumb tail', () => {
  beforeEach(async () => {
    vi.resetModules()
    host = await import('@/test-support/breadcrumb-host')
  })

  afterEach(() => vi.unstubAllGlobals())

  it('a message shows the service, the channel and Message', async () => {
    const Message = (await import('./Message.vue')).default
    const view = await host.mountForTail(Message, { name: 'websocketMessage', params: { id: 'm1' } }, [message])

    expect(host.tailTexts(view)).toEqual([service, '/chat', 'Message'])
    expect(host.tailOf(view)[1].to).toEqual({ name: 'websocketChannel', params: { service, channel: '/chat' } })
  })

  it('an event shows the channel from the traits and Event, the service is in the base of the service view', async () => {
    const WebsocketEvent = (await import('./WebsocketEvent.vue')).default
    const view = await host.mountForTail(WebsocketEvent, { name: 'websocketEvent', params: { service, id: 'e1' } }, [connection], { service: { name: service, channels: [], clients: [] } })

    expect(host.tailTexts(view)).toEqual(['/chats/general', 'Event'])
  })

  it('has no tail for an unknown message', async () => {
    const Message = (await import('./Message.vue')).default
    const view = await host.mountForTail(Message, { name: 'websocketMessage', params: { id: 'unknown' } })

    expect(host.tailTexts(view)).toEqual([])
  })
})
