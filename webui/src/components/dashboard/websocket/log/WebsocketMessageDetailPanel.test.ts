import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { mount } from '@vue/test-utils'
import { formatDateTime } from '../../../../../e2e/tests/helpers/format'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { content, hasElementWithText, labelled, openTab, selectedTab, tabNames, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the Event Handlers label is part of the panel, the list below it needs source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
// the Validation tab: expanding and validating a schema pull in ace and the connection
vi.mock('@/components/dashboard/SchemaExpand.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SchemaValidate.vue', () => ({ default: { render: () => null } }))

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

// ValidationErrorsTable adds a click listener to the window: a panel that stays mounted keeps it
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
    expect(text(why.querySelector('p'))).toContain('required properties are missing: foo')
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

  it('has no Validation tab for a valid message', async () => {
    const { panel } = await mountPanel(carol)

    expect(tabNames(panel)).toEqual(['Value', 'Details'])
  })

  it('has the Validation tab with the errors of an invalid message', async () => {
    const { panel } = await mountPanel(invalid)

    expect(tabNames(panel)).toEqual(['Value', 'Details', 'Validation'])
    await openTab(panel, 'Validation')

    expect(selectedTab(panel)).toEqual(['Validation'])
    const table = content(panel).querySelector('[role="table"][aria-label="Validation Errors"]')!
    const errors = [...table.querySelectorAll('[role="rowgroup"]')]
      .map(group => [...group.querySelectorAll('[role="cell"]')].slice(0, 2).map(cell => text(cell)))
    expect(errors).toEqual([
      ['ChatMessage', 'Validation error count 1'],
      ['Foo', 'Validation error count 2'],
    ])
    const headings = [...content(panel).querySelectorAll('h1, h2, h3, h4, h5, h6')].map(h => text(h))
    expect(headings).not.toContain('Validation Errors')
  })

  it('shows the raw value of an invalid message and has no content type in Details', async () => {
    const { panel } = await mountPanel(invalid)

    expect(text(content(panel))).toContain('{"bar": "not a number"}')

    await openTab(panel, 'Details')

    expect(text(labelled(content(panel), 'Content Type'))).toBe('-')
    expect(hasElementWithText(content(panel), 'Event Handlers')).toBe(true)
  })
})
