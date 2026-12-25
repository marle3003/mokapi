import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
// the validation errors card of the view pulls in ace and the connection
vi.mock('@/components/dashboard/SchemaExpand.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SchemaValidate.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/websocket-dashboard-api')
let Message: typeof import('./Message.vue').default

// The message events of the WebSocket mock (e2e/mocks/websocket.ts), see message-log.spec.ts.
const m = (n: number) => `a1b2c3d4-${n.toString().padStart(4, '0')}-4d2d-a1b4-f022aeddeaf8`
const scriptConfig = '6f5cab53-9f51-4bbe-bb32-fe41ee71d542'
const client0Address = '127.0.0.1:53211'

async function mountMeta(id: string) {
  const { wrapper, router } = await api.mountAt(Message, {}, { name: 'websocketMessage', params: { id } })
  // Message has more than one root node: the wrapper's element is their parent
  return { meta: region(wrapper.element, 'Meta'), router }
}

describe('Message', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    Message = (await import('./Message.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the Script link of a message sent by a script', async () => {
    const { meta, router } = await mountMeta(m(9))

    expect(text(labelled(meta, 'Path'))).toBe('/chats/1234')
    expect(labelled(meta, 'Script')!.querySelector('a')!.getAttribute('href')).toBe(
      router.resolve({ name: 'config', params: { id: scriptConfig } }).href)
  })

  it('names the view after the path and shows the type badge of the other full views', async () => {
    const { meta } = await mountMeta(m(5))

    expect(labelled(meta, 'Path')!.closest('.header')).not.toBeNull()
    const badge = labelled(meta, 'Type of API')!
    expect(text(badge)).toBe('WebSocket')
    expect(badge.classList).toContain('api')
  })

  it('has no Script field for a message without a script', async () => {
    const { meta } = await mountMeta(m(5))

    expect(text(labelled(meta, 'Path'))).toBe('/chat')
    expect(labelled(meta, 'Script')).toBeUndefined()
  })

  it('shows no source and destination, the log and the panel do', async () => {
    const { meta } = await mountMeta(m(5))

    expect(text(labelled(meta, 'Client'))).toBe(client0Address)
    expect(labelled(meta, 'Source')).toBeUndefined()
    expect(labelled(meta, 'Destination')).toBeUndefined()
  })
})
