import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { hasElementWithText, labelled, region, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the Event Handlers of a Close event need source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/websocket-dashboard-api')
let WebsocketEvent: typeof import('./WebsocketEvent.vue').default

// The connection events of client b4788220 in the WebSocket mock (e2e/mocks/websocket.ts).
const connect = '9ab700fa-0002-4c32-9c53-8cd3926dacc4'
const close = '9ab700fa-0003-4c32-9c53-8cd3926dacc4'
const client1Address = '127.0.0.1:53298'

async function mountEvent(id: string) {
  const service = api.services[0] as unknown as WebsocketService
  const { wrapper } = await api.mountAt(
    WebsocketEvent,
    { service },
    { name: 'websocketEvent', params: { service: service.name, id } },
  )
  // WebsocketEvent has more than one root node: the wrapper's element is their parent
  return wrapper.element
}

describe('WebsocketEvent', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    WebsocketEvent = (await import('./WebsocketEvent.vue')).default
  })

  afterEach(resetDashboard)

  it('shows Reason, Closed By and the Event Handlers of a Close event', async () => {
    const view = await mountEvent(close)

    expect(text(labelled(view, 'Reason'))).toBe('connection closed')
    expect(text(labelled(view, 'Closed By'))).toBe('client')
    expect(text(labelled(view, 'Channel'))).toBe('/chats/1234')
    expect(text(labelled(view, 'Client'))).toBe(client1Address)
    expect(region(view, 'Event Handlers')).toBeDefined()
  })

  it('has no empty Event Handlers card for a Connect event', async () => {
    const view = await mountEvent(connect)

    expect(text(labelled(view, 'Type'))).toBe('Connect')
    expect(labelled(view, 'Reason')).toBeUndefined()
    expect(labelled(view, 'Closed By')).toBeUndefined()
    expect(hasElementWithText(view, 'Event Handlers')).toBe(false)
    expect(labelled(view, 'Event Handlers')).toBeUndefined()
  })
})
