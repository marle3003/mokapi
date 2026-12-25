import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/websocket-dashboard-api')
let Server: typeof import('./Server.vue').default

// The server Chat Server of the WebSocket mock (e2e/mocks/websocket.ts).
async function mountServer(server: string) {
  const { withBreadcrumb } = await import('@/test-support/breadcrumb-host')
  const { wrapper } = await api.mountAt(withBreadcrumb(Server), {}, { name: 'websocketServer', params: { service: api.services[0].name, server } })
  return wrapper
}

describe('WebSocket Server', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    Server = (await import('./Server.vue')).default
  })

  afterEach(resetDashboard)

  it('names the server and links its service', async () => {
    const info = region((await mountServer('Chat Server')).element, 'Info')

    expect(text(labelled(info, 'Server Name'))).toBe('Chat Server')
    expect(text(labelled(info, 'Type of API'))).toBe('WebSocket')
    expect(text(labelled(info, 'Service'))).toBe('WebSocket Chat API')
    expect(text(labelled(info, 'Host'))).toBe('localhost:8080')
  })

  it('has no bindings table where the server has no bindings', async () => {
    const wrapper = await mountServer('Chat Server')

    expect(labelled(wrapper.element, 'Bindings')).toBeUndefined()
  })

  it('says that the server is not there', async () => {
    const wrapper = await mountServer('Nope')

    expect(wrapper.find('h3').text()).toBe('WebSocket server not found')
  })
})
