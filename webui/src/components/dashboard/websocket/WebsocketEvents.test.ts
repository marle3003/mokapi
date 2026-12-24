import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of a selected row needs source view and ace for its Event Handlers
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/websocket-dashboard-api')
let WebsocketEvents: typeof import('./WebsocketEvents.vue').default

// The connection events of client b4788220 in the WebSocket mock (e2e/mocks/websocket.ts): a connect
// and a close event.
const connect = '9ab700fa-0002-4c32-9c53-8cd3926dacc4'
const close = '9ab700fa-0003-4c32-9c53-8cd3926dacc4'
const client1 = 'b4788220-b169-483c-8406-498fbeb482fd'

async function mountEvents(query = '') {
  const service = api.services[0] as unknown as WebsocketService
  const { wrapper: events, router } = await api.mountAt(
    WebsocketEvents,
    { service, clientId: client1 },
    `/websocket/service/${encodeURIComponent(service.name)}/clients/${client1}${query}`,
  )

  const rows = () => [...events.element.querySelectorAll('tbody tr')]
  const row = (id: string) => {
    const link = `a[href="${router.resolve({ name: 'websocketEvent', params: { service: service.name, id } }).href}"]`
    return single(rows().filter(r => r.querySelector(link)), id)
  }
  return { events, router, rows, row }
}

describe('WebsocketEvents', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    WebsocketEvents = (await import('./WebsocketEvents.vue')).default
  })

  afterEach(resetDashboard)

  it('keeps the address of the full event view in the link of a row', async () => {
    const { row, router } = await mountEvents()

    const links = row(connect).querySelectorAll('a')
    expect(links).toHaveLength(1)
    expect(links[0].getAttribute('href')).toBe(router.resolve({ name: 'websocketEvent', params: { service: 'WebSocket Chat API', id: connect } }).href)
  })

  it('shows the not found state in the panel for an event that is gone', async () => {
    const { events, rows } = await mountEvents('?request=00000000-0000-4000-8000-000000000000')

    const panelText = text(events.get('[aria-label="Request details"]').element)
    expect(panelText).toContain('WebSocket event not found')
    expect(rows()).toHaveLength(2)
  })

  // the close event of the mock, ended by the server or with a failed handler
  function closeEvent(data: { reason?: string, closedBy?: string }, failure?: EventFailure) {
    const event = structuredClone(api.events.find(e => e.id === close)!)
    Object.assign(event.data, data)
    return { ...event, failure }
  }

  it('shows type and channel, and for a close event the reason and who closed', async () => {
    const { events, row } = await mountEvents()

    expect(events.findAll('th').map(x => x.text())).toEqual(['Time', 'Event'])
    expect(text(row(connect).querySelector('.log-entry .badge')!)).toBe('Connect')
    expect(text(row(connect).querySelector('.log-name')!)).toBe('/chats/1234')
    expect(text(row(connect).querySelector('.log-detail')!)).toBe('')
    expect(text(row(close).querySelector('.log-detail')!)).toBe('connection closed, closed by client')
  })

  it('shows a connection that the server closed as no failure', async () => {
    api.stubDashboardFetch([closeEvent({ reason: 'invalid message', closedBy: 'server' })])

    const { row } = await mountEvents()

    expect(text(row(close).querySelector('.log-detail')!)).toBe('invalid message, closed by server')
    expect(row(close).querySelector('.log-reason')).toBeNull()
  })

  it('says who closed a connection that has no reason', async () => {
    api.stubDashboardFetch([closeEvent({ reason: '', closedBy: 'client' })])

    const { row } = await mountEvents()

    expect(text(row(close).querySelector('.log-detail')!)).toBe('closed by client')
  })

  it('shows the script error of a close handler in the second line and the panel', async () => {
    api.stubDashboardFetch([closeEvent({}, { status: 'Script error', reason: 'x is not defined' })])

    const { events, row } = await mountEvents(`?request=${close}`)

    expect(text(row(close).querySelector('.log-reason')!)).toBe('Script error: x is not defined')
    expect(events.get('[aria-label="Request details"] .problem-why strong').text()).toBe('Script error')
  })

  it('has a visible heading and offers no Only failed', async () => {
    const { events } = await mountEvents()

    const heading = events.get('h2')
    expect(heading.text()).toBe('Connection events')
    expect(heading.classes()).not.toContain('visually-hidden')
    expect(events.text()).not.toContain('Only failed')
  })

  it('says that there are no events yet', async () => {
    api.stubDashboardFetch([])

    const { events } = await mountEvents()

    expect(events.text()).toContain('No events yet')
  })
})
