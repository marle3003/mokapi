import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, selectedTab, tableRows, tabNames, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the log of the messages and the schemas of the configuration have their own tests
vi.mock('./WebsocketMessages.vue', () => ({ default: { render: () => null } }))
vi.mock('./WebsocketChannelConfig.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/websocket-dashboard-api')
let WebsocketChannel: typeof import('./WebsocketChannel.vue').default

// The channels of the WebSocket mock (e2e/mocks/websocket.ts): /chat, and the template /chats/{chatId}.
// The view gets the name of the channel and doesn't read it from the route, so the search can show a channel beside its results:
// the route here is the log of the service.
async function mountChannel(channel: string) {
  const service = { name: api.services[0].name, channels: api.services[0].channels }
  const { wrapper } = await api.mountAt(WebsocketChannel, { service, name: channel }, { name: 'websocketServiceLog', params: { service: service.name } })
  return wrapper
}

describe('WebsocketChannel', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    WebsocketChannel = (await import('./WebsocketChannel.vue')).default
  })

  afterEach(resetDashboard)

  it('has no card', async () => {
    const wrapper = await mountChannel('/chat')

    expect(wrapper.find('.card').exists()).toBe(false)
  })

  it('names the path with the badge of the protocol, and has the tabs Messages and Config', async () => {
    const wrapper = await mountChannel('/chat')
    const info = region(wrapper.element, 'Info')

    expect(text(labelled(info, 'Path'))).toBe('/chat')
    expect(text(labelled(info, 'Type of API'))).toBe('WebSocket')
    expect(tabNames(wrapper)).toEqual(['Messages', 'Config'])
    expect(selectedTab(wrapper)).toEqual(['Messages'])
  })

  it('has the star that pins the channel, the instance of a template pins its own page', async () => {
    const star = (await mountChannel('/chat')).get('button[aria-label="Pin /chat"]')
    expect(star.attributes('aria-pressed')).toBe('false')

    await star.trigger('click')

    expect(star.attributes('aria-pressed')).toBe('true')
    expect((await mountChannel('/chats/1234')).find('button[aria-label="Pin /chats/1234"]').exists()).toBe(true)
  })

  it('names a template as a path template and lists its instances', async () => {
    const wrapper = await mountChannel('/chats/{chatId}')

    expect(text(labelled(wrapper.element, 'Path Template'))).toBe('/chats/{chatId}')
    expect(tableRows(labelled(wrapper.element, 'Paths')!).map(row => row[0])).toEqual(['/chats/1234', '/chats/5678'])
  })

  it('says that the channel is not in the service', async () => {
    const wrapper = await mountChannel('/nope')

    expect(wrapper.find('h3').text()).toBe('WebSocket channel "/nope" not found')
  })
})
