import { flushPromises } from '@vue/test-utils'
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
const template = '/chats/{chatId}'

// The message log of the service, of all services, of a channel, of a template path or of one of its instances.
async function mountMessages(addressName?: string, instanceName?: string, query = '', allServices = false) {
  const service = api.services[0] as unknown as WebsocketService
  const serviceName = encodeURIComponent(service.name)
  const location = addressName
    ? `/websocket/service/${serviceName}/channels/${encodeURIComponent(instanceName ?? addressName)}${query}`
    : `/websocket/log/${serviceName}${query}`
  const props = allServices ? {} : { service, addressName, instanceName }
  const { wrapper: messages, router } = await api.mountAt(WebsocketMessages, props, location)

  const rows = () => [...messages.element.querySelectorAll('tbody tr')]
  const row = (id: string) => single(rows().filter(r => r.getAttribute('data-event-id') === id), id)
  const headers = () => [...messages.element.querySelectorAll('thead th')].map(th => text(th))
  // label, path and address of the first line
  const firstLine = (id: string) => [...row(id).querySelector('a')!.children].map(x => text(x))
  return { messages, router, rows, row, headers, firstLine }
}

describe('WebsocketMessages', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    WebsocketMessages = (await import('./WebsocketMessages.vue')).default
  })

  afterEach(resetDashboard)

  it('has the columns Time and Message, and Service in the log of all services', async () => {
    expect((await mountMessages()).headers()).toEqual(['Time', 'Message'])

    const all = await mountMessages(undefined, undefined, '', true)
    expect(all.headers()).toEqual(['Time', 'Message', 'Service'])
    expect(text(all.row(first).querySelector('.log-service'))).toBe('WebSocket Chat API')
  })

  // send: from the client to the server, receive: from the server to the client
  it('shows direction, path and the address of the client, the value below them', async () => {
    const { row, firstLine } = await mountMessages()

    expect(firstLine(first)).toEqual(['send', '/chat', client0Address])
    expect(firstLine(m(5))).toEqual(['receive', '/chat', client0Address])
    expect(row(first).querySelector('.log-label')!.getAttribute('title')).toBe('sent by the client')
    expect(row(m(5)).querySelector('.log-label')!.getAttribute('title')).toBe('sent to the client')
    expect(text(row(first).querySelector('.log-detail'))).toMatch(/^{"userId":"alice",/)
  })

  it.each([
    ['channel', '/chat', undefined, first],
    ['template path', template, undefined, carol],
    ['path instance', template, '/chats/1234', carol],
  ])('has one link per row in a %s view', async (_, addressName, instanceName, id) => {
    const { row, firstLine } = await mountMessages(addressName, instanceName)

    expect(row(id).querySelectorAll('a')).toHaveLength(1)
    expect(firstLine(id)[1]).toBe(addressName === template ? '/chats/1234' : '/chat')
  })

  it('shows the reason of an invalid message instead of its value, and no icon', async () => {
    const { rows, row } = await mountMessages()

    const reason = row(invalid).querySelector('.log-reason')!
    expect(text(reason)).toMatch(/^Invalid message: Validation error count 1:/)
    expect(row(invalid).querySelector('.log-detail')).toBeNull()
    expect(rows().flatMap(r => [...r.querySelectorAll('[role="img"], .badge')])).toEqual([])
  })

  it('names a script error of a valid message', async () => {
    const valid = api.events.find(e => e.id === first)!
    api.stubDashboardFetch([{ ...valid, failure: { status: 'Script error', reason: 'audit is not defined' } }])

    const { row } = await mountMessages()

    expect(text(row(first).querySelector('.log-reason'))).toBe('Script error: audit is not defined')
  })

  it('leaves only the failed messages with Only failed', async () => {
    const { messages, rows } = await mountMessages()
    const onlyFailed = messages.get('button.only-failed')
    expect(text(onlyFailed.element)).toBe('Only failed 1')

    await onlyFailed.trigger('click')
    await flushPromises()

    expect(rows().map(r => r.getAttribute('data-event-id'))).toEqual([invalid])
  })

  it('says what fills a log without messages', async () => {
    api.stubDashboardFetch([])

    const { messages } = await mountMessages()

    expect(text(messages.element.querySelector('.state-message h3'))).toBe('No messages yet')
    expect(text(messages.element)).toContain('A message shows up here as soon as a client or Mokapi sends one.')
  })

  it('keeps the address of the full message view in the link of a row', async () => {
    const { row, router } = await mountMessages()

    const link = row(m(5)).querySelector('a')!
    expect(link.getAttribute('href')).toBe(router.resolve({ name: 'websocketMessage', params: { id: m(5) } }).href)
  })

  it('has Newer, Older and the way back to the log in the panel', async () => {
    const { messages, row } = await mountMessages()

    row(first).querySelector<HTMLElement>('a')!.click()
    await flushPromises()

    const panel = messages.get('[aria-label="Message details"]')
    expect(panel.findAll('.log-detail-actions button').map(b => b.text())).toEqual(['Messages', 'Newer', 'Older', ''])
  })

  it('shows the not found state in the panel for a message that is gone', async () => {
    const { messages, rows } = await mountMessages(undefined, undefined, '?message=00000000-0000-4000-8000-000000000000')

    const panel = messages.get('[aria-label="Message details"]').element
    expect(text(panel.querySelector('h2'))).toBe('WebSocket message not found')
    expect(rows()).toHaveLength(12)
  })

  it('has the visible heading "Messages" in the view of a client', async () => {
    const service = api.services[0] as unknown as WebsocketService
    const clientId = 'b4788220-b169-483c-8406-498fbeb482fd'
    const { wrapper } = await api.mountAt(WebsocketMessages, { service, clientId, hideWhenEmpty: true },
      `/websocket/service/${encodeURIComponent(service.name)}/clients/${clientId}`)

    const heading = wrapper.get('h2')
    expect(heading.text()).toBe('Messages')
    expect(heading.classes()).not.toContain('visually-hidden')
  })
})
