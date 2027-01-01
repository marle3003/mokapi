import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, type mount } from '@vue/test-utils'
import { formatDateTime } from '../../../../../e2e/tests/helpers/format'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { content, hasElementWithText, labelled, openTab, selectedTab, tableRows, tabNames, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the Event Handlers label is part of the panel, the list below it needs source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
// validating a schema pulls in ace and the connection, the stub keeps its button
vi.mock('@/components/dashboard/SchemaValidate.vue', () => import('@/test-support/schema-validate-stub'))

let api: typeof import('@/test-support/websocket-dashboard-api')
let WebsocketMessageDetailPanel: typeof import('./WebsocketMessageDetailPanel.vue').default

// The message events of the WebSocket mock (e2e/mocks/websocket.ts), see message-log.spec.ts:
//   m(1)    /chat               client 0 sends     Alice
//   carol   /chats/1234         client 1 sends     Event Handlers
//   invalid /chats/1234         client 1 sends     no message id, validation errors, Event Handlers
//   m(5)    /chat               client 0 receives  Event Handlers
//   m(9)    /chats/1234         client 0 receives  sent by a script (cron.js)
const m = (n: number) => `a1b2c3d4-${n.toString().padStart(4, '0')}-4d2d-a1b4-f022aeddeaf8`
const first = m(1)
const carol = '5cc3940e-8b3f-4c65-9f85-9fd6f7e51e5e'
const invalid = '0ea1241e-2468-4f58-9da0-4d0c08bdf6fb'
const scriptConfig = '6f5cab53-9f51-4bbe-bb32-fe41ee71d542'
const client0 = '67bab4de-e477-4afe-8696-df3102f7a8d8'
const client0Address = '127.0.0.1:53211'
const serverAddress = 'localhost:8080'

const mounted: ReturnType<typeof mount>[] = []

async function mountPanel(messageId: string) {
  const service = api.services[0].name
  const { wrapper, router } = await api.mountAt(
    WebsocketMessageDetailPanel,
    { messageId },
    { name: 'websocketServiceLog', params: { service } },
  )
  mounted.push(wrapper)
  return { panel: wrapper, router, service }
}

async function openDetails(messageId: string) {
  const opened = await mountPanel(messageId)
  await openTab(opened.panel, 'Details')
  return opened
}

describe('WebsocketMessageDetailPanel', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    WebsocketMessageDetailPanel = (await import('./WebsocketMessageDetailPanel.vue')).default
  })

  afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    resetDashboard()
  })

  it('shows the path as a link to the channel and the time in the head', async () => {
    const { panel, router, service } = await mountPanel(m(5))

    const head = panel.element
    const path = labelled(head, 'Path')!
    expect(text(path)).toBe('/chat')
    expect(path.getAttribute('href')).toBe(router.resolve({ name: 'websocketChannel', params: { service, channel: '/chat' } }).href)
    expect(text(labelled(head, 'Time'))).toBe(formatDateTime('2026-02-13T09:51:00.000000+01:00'))
  })

  it('keeps the path a small fact, only the full view names itself after it', async () => {
    const { panel } = await mountPanel(m(5))

    expect(labelled(panel.element, 'Path')!.closest('.header')).toBeNull()
  })

  it('links the path of a message of a template instance to the template', async () => {
    const { panel, router, service } = await mountPanel(carol)

    const path = labelled(panel.element, 'Path')!
    expect(text(path)).toBe('/chats/1234')
    expect(path.getAttribute('href')).toBe(router.resolve({ name: 'websocketChannel', params: { service, channel: '/chats/{chatId}' } }).href)
  })

  it('has a direction badge that tells who sent the message', async () => {
    const sent = labelled((await mountPanel(first)).panel.element, 'Direction')!
    const received = labelled((await mountPanel(m(5))).panel.element, 'Direction')!

    expect(text(sent)).toBe('send')
    expect(sent.getAttribute('title')).toBe('sent by the client')
    expect(text(received)).toBe('receive')
    expect(received.getAttribute('title')).toBe('sent to the client')
  })

  it('starts with status and reason of an invalid message, without the Invalid badge', async () => {
    const { panel } = await mountPanel(invalid)

    const why = panel.element.querySelector('.problem-why')!
    expect(text(why.querySelector('strong'))).toBe('Invalid message')
    expect(text(why.querySelector('p'))).toBe('Matches none of the 2 messages of /chats/{chatId}')
    expect(why.nextElementSibling!.querySelector('#message-channel')).not.toBeNull()
    expect(labelled(panel.element, 'Invalid')).toBeUndefined()
  })

  it('shows the box of a script error above a valid message', async () => {
    const valid = api.events.find(e => e.id === first)!
    api.stubDashboardFetch([{ ...valid, failure: { status: 'Script error', reason: 'audit is not defined' } }])

    const { panel } = await mountPanel(first)

    expect(text(panel.element.querySelector('.problem-why'))).toContain('audit is not defined')
    expect(text(labelled(panel.element, 'Path'))).toBe('/chat')
  })

  it('shows no box for a valid message', async () => {
    const { panel } = await mountPanel(first)

    expect(panel.find('.problem-why').exists()).toBe(false)
  })

  it('has the sub tabs Value and Details for a valid message, Value is selected', async () => {
    const { panel } = await mountPanel(first)

    expect(tabNames(panel)).toEqual(['Value', 'Details'])
    expect(selectedTab(panel)).toEqual(['Value'])
    expect(text(content(panel))).toContain('"username": "Alice"')

    await openTab(panel, 'Details')

    expect(selectedTab(panel)).toEqual(['Details'])
    expect(text(labelled(content(panel), 'Content Type'))).toBe('application/json')
  })

  it('shows the client with its link, the source, the destination and the Event Handlers in Details', async () => {
    const { panel, router, service } = await openDetails(m(5))

    const client = labelled(content(panel), 'Client')!
    expect(text(client)).toBe(client0Address)
    expect(client.querySelector('a')!.getAttribute('href')).toBe(
      router.resolve({ name: 'websocketClient', params: { service, id: client0 } }).href)
    expect(text(labelled(content(panel), 'Source'))).toBe(serverAddress)
    expect(text(labelled(content(panel), 'Destination'))).toBe(client0Address)
    expect(hasElementWithText(content(panel), 'Event Handlers')).toBe(true)
  })

  it('has the client as source of a message the client sent', async () => {
    const { panel } = await openDetails(first)

    expect(text(labelled(content(panel), 'Source'))).toBe(client0Address)
    expect(text(labelled(content(panel), 'Destination'))).toBe(serverAddress)
  })

  it('shows no Event Handlers in Details for a message without', async () => {
    const { panel } = await openDetails(first)

    expect(hasElementWithText(content(panel), 'Event Handlers')).toBe(false)
  })

  it('links the Script of a message sent by a script to the script, the client stays the client', async () => {
    const { panel, router } = await openDetails(m(9))

    const script = labelled(content(panel), 'Script')!
    expect(script.querySelector('a')!.getAttribute('href')).toBe(
      router.resolve({ name: 'config', params: { id: scriptConfig } }).href)
    expect(text(labelled(content(panel), 'Client'))).toBe(client0Address)
  })

  it('has no Script field in Details for a message without a script', async () => {
    const { panel } = await openDetails(m(5))

    expect(labelled(content(panel), 'Script')).toBeUndefined()
  })

  const messageTables = (panel: Awaited<ReturnType<typeof mountPanel>>['panel']) =>
    [...content(panel).querySelectorAll('table')].map(table => ({ name: table.getAttribute('aria-label'), rows: tableRows(table) }))

  const withErrors = (validationErrors: Record<string, ValidationError[]>, validationErrorCount?: Record<string, number>) => {
    const message = api.events.find(e => e.id === invalid)!
    api.stubDashboardFetch([{ ...message, data: { ...message.data, validationErrors, validationErrorCount } }])
  }

  it('has no Errors tab for a valid message', async () => {
    const { panel } = await mountPanel(carol)

    expect(tabNames(panel)).toEqual(['Value', 'Details'])
  })

  it('opens an invalid message on the Errors tab, which has no number', async () => {
    const { panel } = await mountPanel(invalid)

    expect(tabNames(panel)).toEqual(['Value', 'Details', 'Errors'])
    expect(selectedTab(panel)).toEqual(['Errors'])
  })

  it('shows all message ids open, each with its table and the buttons Schema and Validate', async () => {
    const { panel } = await mountPanel(invalid)

    expect(messageTables(panel).map(t => [t.name, t.rows.map(cells => cells[0])])).toEqual([
      ['Validation errors, ChatMessage', ['/ whole document']],
      ['Validation errors, Foo', ['/bar', '/ whole document']],
    ])
    const headings = [...content(panel).querySelectorAll('.validation-heading')]
    expect(headings.map(h => [text(h.querySelector('strong')), text(h.querySelector('.validation-count'))]))
      .toEqual([['ChatMessage', '1 validation error'], ['Foo', '2 validation errors']])
    for (const heading of headings) {
      expect([...heading.querySelectorAll('button')].map(b => text(b))).toEqual(['Schema', 'Validate'])
    }
  })

  it('has the expected schema only in its dialog', async () => {
    const { panel } = await mountPanel(invalid)

    expect(content(panel).querySelector('pre')).toBeNull()
  })

  it('says that malformed JSON is no position in the data, for every message id', async () => {
    const json = [{ message: 'invalid json format: unexpected p' }]
    withErrors({ ChatMessage: json, Foo: json })

    const { panel } = await mountPanel(invalid)

    expect(text(panel.element.querySelector('.problem-why p'))).toBe('invalid json format: unexpected p')
    expect(messageTables(panel).map(t => t.rows)).toEqual([
      [['none', 'invalid json format: unexpected p', '']],
      [['none', 'invalid json format: unexpected p', '']],
    ])
  })

  it('says per message id how many errors of a cut list are missing', async () => {
    const violation = { path: '/a', keyword: 'type', message: 'invalid type' }
    withErrors({ ChatMessage: [violation], Foo: [violation] }, { Foo: 4981 })

    const { panel } = await mountPanel(invalid)

    expect([...content(panel).querySelectorAll('.validation-count')].map(c => text(c))).toEqual(['1 validation error', '4981 validation errors'])
    expect([...content(panel).querySelectorAll('.validation-cut')].map(c => text(c)))
      .toEqual(['4980 more are not recorded. An event keeps the first 1.'])
  })

  it('keeps the tab the user picked for the next message', async () => {
    const { panel } = await mountPanel(invalid)
    await openTab(panel, 'Details')

    await panel.setProps({ messageId: first })
    await flushPromises()
    await panel.setProps({ messageId: invalid })
    await flushPromises()

    expect(selectedTab(panel)).toEqual(['Details'])
  })

  it('shows the raw value of an invalid message and has no content type in Details', async () => {
    const { panel } = await mountPanel(invalid)
    await openTab(panel, 'Value')

    expect(text(content(panel))).toContain('{"bar": "not a number"}')

    await openTab(panel, 'Details')

    expect(text(labelled(content(panel), 'Content Type'))).toBe('-')
    expect(hasElementWithText(content(panel), 'Event Handlers')).toBe(true)
  })
})
