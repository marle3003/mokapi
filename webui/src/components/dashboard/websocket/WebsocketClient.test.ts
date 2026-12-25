import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the logs of the client have their own tests
vi.mock('./WebsocketMessages.vue', () => ({ default: { render: () => null } }))
vi.mock('./WebsocketEvents.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/websocket-dashboard-api')
let WebsocketClient: typeof import('./WebsocketClient.vue').default

// The clients of the WebSocket mock (e2e/mocks/websocket.ts).
async function mountClient(id: string) {
  const { withBreadcrumb } = await import('@/test-support/breadcrumb-host')
  const { wrapper } = await api.mountAt(withBreadcrumb(WebsocketClient), {}, { name: 'websocketClient', params: { service: api.services[0].name, id } })
  return wrapper
}

describe('WebsocketClient', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    WebsocketClient = (await import('./WebsocketClient.vue')).default
  })

  afterEach(resetDashboard)

  it('has no card', async () => {
    const wrapper = await mountClient('67bab4de-e477-4afe-8696-df3102f7a8d8')

    expect(wrapper.find('.card').exists()).toBe(false)
  })

  it('is named by the address of the client, links its service and shows the server', async () => {
    const info = region((await mountClient('67bab4de-e477-4afe-8696-df3102f7a8d8')).element, 'Info')

    expect(text(labelled(info, 'Client Address'))).toBe('127.0.0.1:53211')
    expect(text(labelled(info, 'Type of API'))).toBe('WebSocket')
    expect(text(labelled(info, 'Service'))).toBe('WebSocket Chat API')
    expect(text(labelled(info, 'Server'))).toBe('localhost:8080')
  })

  it('says that the client is not there instead of an empty page', async () => {
    const wrapper = await mountClient('nobody')

    expect(wrapper.find('h3').text()).toBe('Websocket client "nobody" not found')
  })
})
