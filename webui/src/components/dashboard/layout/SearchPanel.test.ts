import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

vi.mock('@/router', () => ({ default: { replace: vi.fn() } }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ fullPath: '/dashboard' }),
  useRouter: () => ({ resolve: () => ({ fullPath: '/dashboard/result' }) }),
}))

const item = (type: string, params: { [name: string]: string }): SearchItem =>
  ({ type, title: params.service, fragments: [], params: { type: type.toLowerCase(), ...params } })

const results = [
  item('HTTP', { service: 'Petstore' }),
  item('MQTT', { service: 'Smart Home MQTT API', topics: '1' }),
  item('Websocket', { service: 'WebSocket Chat API', channels: '1' }),
]

describe('SearchPanel', () => {
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('dashboard-search-query', JSON.stringify('chat'))
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ results, total: results.length, facets: {} }),
    }))
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('shows a row for every result of the count', async () => {
    const { default: SearchPanel } = await import('./SearchPanel.vue')
    const wrapper = mount(SearchPanel, { global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })
    await flushPromises()

    expect(wrapper.find('[data-testid="search-count"]').text()).toContain('3')
    expect(wrapper.findAll('.search-results > li')).toHaveLength(3)
  })
})
