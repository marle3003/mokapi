import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { formatDateTime } from '../../../../../e2e/tests/helpers/format'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { hasElementWithText, labelled, tabNames, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the Event Handlers of a Close event need source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/websocket-dashboard-api')
let WebsocketEventDetailPanel: typeof import('./WebsocketEventDetailPanel.vue').default

// The connection events of the WebSocket mock (e2e/mocks/websocket.ts): client b4788220 connects to
// /chats/1234 and closes the connection, with Event Handlers. Client 67bab4de has one connect event
// on /chats/general, a path that is not configured.
const connect = '9ab700fa-0002-4c32-9c53-8cd3926dacc4'
const connectTime = '2026-02-13T09:52:20.000000+01:00'
const close = '9ab700fa-0003-4c32-9c53-8cd3926dacc4'
const closeTime = '2026-02-13T09:52:30.000000+01:00'
const connectOfClient0 = '9ab700fa-55b6-4c32-9c53-8cd3926dacc4'
const client1 = 'b4788220-b169-483c-8406-498fbeb482fd'
const client1Address = '127.0.0.1:53298'

async function mountPanel(eventId: string) {
  const service = api.services[0] as unknown as WebsocketService
  const { wrapper, router } = await api.mountAt(
    WebsocketEventDetailPanel,
    { service, eventId },
    { name: 'websocketClient', params: { service: service.name, id: client1 } },
  )
  return { panel: wrapper, router, service }
}

describe('WebsocketEventDetailPanel', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    WebsocketEventDetailPanel = (await import('./WebsocketEventDetailPanel.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the path as a link to the channel and the client as a link to the client', async () => {
    const { panel, router, service } = await mountPanel(connect)

    const path = labelled(panel.element, 'Channel')!
    expect(text(path)).toBe('/chats/1234')
    expect(path.querySelector('a')!.getAttribute('href'))
      .toBe(router.resolve({ name: 'websocketChannel', params: { service: service.name, channel: '/chats/{chatId}' } }).href)
    const client = labelled(panel.element, 'Client')!
    expect(text(client)).toBe(client1Address)
    expect(client.querySelector('a')!.getAttribute('href'))
      .toBe(router.resolve({ name: 'websocketClient', params: { service: service.name, id: client1 } }).href)
  })

  it('shows a path that is not configured without a link', async () => {
    const { panel } = await mountPanel(connectOfClient0)

    const path = labelled(panel.element, 'Channel')!
    expect(text(path)).toBe('/chats/general')
    expect(path.querySelector('a')).toBeNull()
  })

  it('has no Reason, Closed By and Event Handlers for a Connect event', async () => {
    const { panel } = await mountPanel(connect)

    expect(text(labelled(panel.element, 'Type'))).toBe('Connect')
    expect(labelled(panel.element, 'Reason')).toBeUndefined()
    expect(labelled(panel.element, 'Closed By')).toBeUndefined()
    expect(hasElementWithText(panel.element, 'Event Handlers')).toBe(false)
  })

  it('shows Reason, Closed By and the Event Handlers for a Close event', async () => {
    const { panel } = await mountPanel(close)

    const type = labelled(panel.element, 'Type')!
    expect(text(type)).toBe('Close')
    expect(type.classList).toContain('close')
    expect(text(labelled(panel.element, 'Time'))).toBe(formatDateTime(closeTime))
    expect(text(labelled(panel.element, 'Reason'))).toBe('connection closed')
    expect(text(labelled(panel.element, 'Closed By'))).toBe('client')
    expect(hasElementWithText(panel.element, 'Event Handlers')).toBe(true)
  })

  it('has the type and time of a Connect event in the head and no sub tabs', async () => {
    const { panel } = await mountPanel(connect)

    const type = labelled(panel.element, 'Type')!
    expect(text(type)).toBe('Connect')
    expect(type.classList).toContain('connect')
    expect(text(labelled(panel.element, 'Time'))).toBe(formatDateTime(connectTime))
    expect(tabNames(panel)).toEqual([])
  })
})
