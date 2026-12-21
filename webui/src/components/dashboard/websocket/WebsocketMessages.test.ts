import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of a selected row needs source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
vi.mock('@/components/dashboard/SchemaExpand.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SchemaValidate.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/websocket-dashboard-api')
let WebsocketMessages: typeof import('./WebsocketMessages.vue').default

// The message events of the WebSocket mock (e2e/mocks/websocket.ts), see message-log.spec.ts.
const m = (n: number) => `a1b2c3d4-${n.toString().padStart(4, '0')}-4d2d-a1b4-f022aeddeaf8`
const first = m(1)
const carol = '5cc3940e-8b3f-4c65-9f85-9fd6f7e51e5e'
const invalid = '0ea1241e-2468-4f58-9da0-4d0c08bdf6fb'
const client0Address = '127.0.0.1:53211'
const serverAddress = 'localhost:8080'
const template = '/chats/{chatId}'
const invalidIcon = '[role="img"][aria-label="Message data is invalid"]'

// The message log of the service, of a channel, of a template path or of one of its instances.
async function mountMessages(addressName?: string, instanceName?: string, query = '') {
  const service = api.services[0] as unknown as WebsocketService
  const serviceName = encodeURIComponent(service.name)
  const location = addressName
    ? `/websocket/service/${serviceName}/channels/${encodeURIComponent(instanceName ?? addressName)}${query}`
    : `/websocket/log/${serviceName}${query}`
  const { wrapper: messages, router } = await api.mountAt(WebsocketMessages, { service, addressName, instanceName }, location)

  const table = messages.get('table[aria-label="Recent Messages"]').element
  const rows = () => [...messages.element.querySelectorAll('tbody tr')]
  const row = (id: string) => {
    const link = `a[href="${router.resolve({ name: 'websocketMessage', params: { id } }).href}"]`
    return single(rows().filter(r => r.querySelector(link)), id)
  }
  const columns = () => [...table.querySelectorAll('thead th')].map(th => text(th))
  const cells = (id: string) => [...row(id).querySelectorAll('td')]
  return { messages, router, rows, row, cells, columns }
}

describe('WebsocketMessages', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    WebsocketMessages = (await import('./WebsocketMessages.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the path in no column of a channel view, the value is the link of the row', async () => {
    const { row, columns } = await mountMessages('/chat')

    expect(text(row(first).querySelector('a'))).toMatch(/^{"userId":"alice",/)
    expect(columns()).toEqual(['Source', 'Destination', 'Value', 'Time'])
  })

  it('shows the instance of each message in a template path view with one link per row', async () => {
    const { row, columns } = await mountMessages(template)

    expect(columns()).toEqual(['Path', 'Source', 'Destination', 'Value', 'Time'])
    const links = row(carol).querySelectorAll('a')
    expect(links).toHaveLength(1)
    expect(text(links[0])).toBe('/chats/1234')
  })

  it('marks an invalid message in the path cell of a template path view', async () => {
    const { cells, row } = await mountMessages(template)

    expect(row(invalid).querySelector(invalidIcon)).not.toBeNull()
    expect(cells(invalid)[0].querySelector(invalidIcon)).not.toBeNull()
    expect(row(carol).querySelectorAll('[role="img"]')).toHaveLength(0)
  })

  it('has no path column in a path instance view and marks an invalid message in the value cell', async () => {
    const { cells, row, columns } = await mountMessages(template, '/chats/1234')

    expect(columns()).toEqual(['Source', 'Destination', 'Value', 'Time'])
    expect(row(invalid).querySelector(invalidIcon)).not.toBeNull()
    expect(cells(invalid)[2].querySelector(invalidIcon)).not.toBeNull()
    expect(row(invalid).querySelectorAll('a')).toHaveLength(1)
  })

  it('follows the direction of the message in the source and the destination', async () => {
    const { cells } = await mountMessages()

    // send: from the client to the server
    expect(cells(first).slice(1, 3).map(c => text(c))).toEqual([client0Address, serverAddress])
    // receive: from the server to the client
    expect(cells(m(5)).slice(1, 3).map(c => text(c))).toEqual([serverAddress, client0Address])
  })

  it('keeps the address of the full message view in the link of a row', async () => {
    const { row, router } = await mountMessages()

    const link = row(m(5)).querySelector('a')!
    expect(link.getAttribute('href')).toBe(router.resolve({ name: 'websocketMessage', params: { id: m(5) } }).href)
  })

  it('shows the not found state in the panel for a message that is gone', async () => {
    const { messages, rows } = await mountMessages(undefined, undefined, '?message=00000000-0000-4000-8000-000000000000')

    const panel = messages.get('[aria-label="Message details"]').element
    expect(text(panel.querySelector('h2'))).toBe('WebSocket message not found')
    expect(rows()).toHaveLength(12)
  })
})
