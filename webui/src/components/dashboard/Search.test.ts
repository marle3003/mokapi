import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

vi.mock('@/router', () => ({ default: { replace: vi.fn() } }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ query: { q: 'chat' } }),
  useRouter: () => ({ resolve: () => ({ fullPath: '/dashboard/result' }) }),
}))

const item = (type: string, params: { [name: string]: string }): SearchItem =>
  ({ type, title: params.service, fragments: [], params: { type: type.toLowerCase(), ...params } })

const results = [
  item('MQTT', { service: 'Smart Home MQTT API', topics: '1' }),
  item('Websocket', { service: 'WebSocket Chat API', channels: '1' }),
]

describe('Search', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ results, total: results.length, facets: {} }),
    }))
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('shows a card for MQTT and Websocket results', async () => {
    const { default: Search } = await import('./Search.vue')
    const wrapper = mount(Search, { global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })
    await flushPromises()

    expect(wrapper.text()).not.toContain('Search Result Item not defined')
    expect(wrapper.text()).toContain('Smart Home MQTT API')
    expect(wrapper.text()).toContain('WebSocket Chat API')
  })
})
