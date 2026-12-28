import type { VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { loadSystemDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

let api: typeof import('@/test-support/system-dashboard-api')
let MemoryOverview: typeof import('./MemoryOverview.vue').default

const mounted: VueWrapper[] = []

async function mountOverview(memory: SystemMemory, location = '/system') {
  const { wrapper } = await api.mountAt(MemoryOverview, { memory }, location)
  mounted.push(wrapper)
  return wrapper
}

// the facts as term and value, the way a screen reader reads them
const facts = (overview: VueWrapper) => overview.findAll('.system-facts > div').map(fact => [text(fact.get('dt').element), text(fact.get('dd').element)])

// Orders can grow from 10 MB to 500 MB, the container uses 300 MB of 512 MB: it needs 790 MB
function doesNotFit(extra: EventStoreGroup[] = []) {
  const { MB, api: group, memory, store } = api
  return memory([group('http', 'Orders', [store(MB, 10, 500)]), ...extra], 200 * MB, { usage: 300 * MB, limit: 512 * MB })
}

describe('MemoryOverview', () => {
  beforeEach(async () => {
    api = await loadSystemDashboard()
    MemoryOverview = (await import('./MemoryOverview.vue')).default
  })

  afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    resetDashboard()
  })

  it('has the sections in the order of the questions: warning, what uses the memory, event stores, search index', async () => {
    const overview = await mountOverview(doesNotFit())

    expect(overview.findAll('.system-warning, h3').map(el => el.element.tagName === 'H3' ? text(el.element) : 'warning')).toEqual([
      'warning', 'What uses the memory', 'Event stores', 'Search index',
    ])
  })

  describe('what uses the memory', () => {
    it('has the container with its limit, the memory from the operating system, the Go heap and GOMEMLIMIT', async () => {
      const { MB, memory } = api
      const answer = memory([], 200 * MB, { usage: 300 * MB, limit: 512 * MB })
      answer.go.memoryLimit = 450 * MB

      const overview = await mountOverview(answer)

      expect(facts(overview)).toEqual([
        ['Container', '300 MB of 512 MB'],
        ['From the operating system', '250 MB'],
        ['Go heap', '200 MB'],
        ['GOMEMLIMIT', '450 MB'],
      ])
    })

    it('says that the container has no limit', async () => {
      const { MB, memory } = api

      const overview = await mountOverview(memory([], 200 * MB, { usage: 300 * MB }))

      expect(facts(overview)[0]).toEqual(['Container', '300 MB no limit'])
    })

    it('leaves out what is not available: no container (macOS, Windows) and no GOMEMLIMIT', async () => {
      const { MB, memory } = api

      const overview = await mountOverview(memory([], 200 * MB))

      expect(overview.findAll('.system-facts dt').map(dt => dt.text())).toEqual(['From the operating system', 'Go heap'])
    })

    it('has the bar below the numbers', async () => {
      const overview = await mountOverview(doesNotFit())

      expect(overview.find('.system-facts + .system-memory-bar [role="img"]').exists()).toBe(true)
    })

    it('uses the sizes with 1024 that a limit of 512Mi has', async () => {
      const { MB, memory } = api

      const overview = await mountOverview(memory([], 200 * MB, { usage: 100 * MB, limit: 512 * MB }))

      expect(text(overview.get('.system-facts').element)).toContain('of 512 MB')
    })
  })

  describe('the warning', () => {
    it('says what Mokapi needs in total, the usage plus the growth, and the limit', async () => {
      const overview = await mountOverview(doesNotFit())

      const warning = overview.get('.system-warning')
      expect(warning.attributes('role')).toBe('status')
      expect(text(warning.element)).toContain('Event stores can outgrow the container')
      expect(text(warning.element)).toContain('With full event stores Mokapi needs at least ≈ 790 MB, the container limit is 512 MB.')
    })

    it('names the API that grows the most, how far it grows, and offers its size', async () => {
      const { MB, api: group, store } = api
      const overview = await mountOverview(doesNotFit([group('kafka', 'Billing', [store(MB, 10, 200, 'topic')])]))

      expect(text(overview.get('.system-warning').element)).toContain('Orders grows the most, to at least ≈ 500 MB. A smaller size or a higher limit solves it.')
      expect(overview.get('.system-warning button').text()).toBe('Change size of Orders')
    })

    it('asks for the size of that API with its type and name, so that two APIs of the same name are told apart', async () => {
      const { MB, api: group, store } = api
      const answer = doesNotFit([group('kafka', 'Orders', [store(MB, 10, 20, 'topic')])])

      const overview = await mountOverview(answer)
      await overview.get('.system-warning button').trigger('click')

      expect(overview.emitted('changeSize')).toEqual([[{ kind: 'api', type: 'http', name: 'Orders' }]])
    })

    it('names no API if only stores without an API can grow, and the button leads to the default size', async () => {
      const { MB, memory, unnamedStore, without } = api
      const answer = memory([without('log', [unnamedStore(MB, 10, 500)])], 200 * MB, { usage: 300 * MB, limit: 512 * MB })

      const overview = await mountOverview(answer)

      const warning = overview.get('.system-warning')
      expect(text(warning.element)).toContain('Only stores without an API can grow.')
      expect(text(warning.element)).not.toContain('grows the most')
      expect(warning.get('button').text()).toBe('Change default size')
      await warning.get('button').trigger('click')
      expect(overview.emitted('changeSize')).toEqual([[{ kind: 'store', store: 'default' }]])
    })

    it('is not there if the event stores fit into the limit', async () => {
      const { MB, memory } = api

      const overview = await mountOverview(memory([], 200 * MB, { usage: 300 * MB, limit: 512 * MB }))

      expect(overview.find('.system-warning').exists()).toBe(false)
    })

    it('is not there without a limit, however far the stores can grow', async () => {
      const answer = doesNotFit()
      delete answer.container!.limit

      const overview = await mountOverview(answer)

      expect(overview.find('.system-warning').exists()).toBe(false)
    })

    it('comes from the mock of the dashboard API in `warning`, and not in `fits`', async () => {
      const warning = await mountOverview(api.systemMemory('warning'))
      const fits = await mountOverview(api.systemMemory('fits'))

      expect(text(warning.get('.system-warning').element)).toContain('Swagger Petstore grows the most')
      expect(fits.find('.system-warning').exists()).toBe(false)
    })
  })

  describe('event stores', () => {
    it('says what they use now and at least when full, and counts the stores without events that are left out', async () => {
      const { MB, api: group, memory, store } = api
      const answer = memory([group('http', 'Orders', [store(MB, 10, 100), store(0, 0, 100, 'path', '/empty'), store(0, 0, 100, 'path', '/empty2')])], 200 * MB)

      const overview = await mountOverview(answer)

      expect(text(overview.get('.system-headline').element)).toBe('≈ 10 MB now, at least ≈ 100 MB when full. 2 stores without events are not counted.')
    })

    it('says a store in the singular', async () => {
      const { MB, api: group, memory, store } = api

      const overview = await mountOverview(memory([group('http', 'Orders', [store(MB, 10, 100), store(0, 0, 100, 'path', '/empty')])], 200 * MB))

      expect(text(overview.get('.system-headline').element)).toContain('1 store without events is not counted.')
    })

    it('leaves out the stores that are not counted if there is none', async () => {
      const { MB, api: group, memory, store } = api

      const overview = await mountOverview(memory([group('http', 'Orders', [store(MB, 10, 100)])], 200 * MB))

      expect(text(overview.get('.system-headline').element)).toBe('≈ 10 MB now, at least ≈ 100 MB when full.')
    })

    it('says what fills the stores while no API has an event, and that Mokapi estimates the size as soon as one arrives', async () => {
      const overview = await mountOverview(api.systemMemory('noEvents'))

      expect(text(overview.get('.system-empty-note').element)).toBe('No events yet. Mokapi can estimate the size of an API as soon as it receives a request or a message.')
    })

    it('says that no API is loaded, and that each API gets its event stores when Mokapi reads its file', async () => {
      const overview = await mountOverview(api.systemMemory('noApi'))

      expect(text(overview.get('.system-empty-note').element)).toBe('No API loaded. Each API gets its own event stores as soon as Mokapi reads its file.')
    })

    it('has no such note once an API has an event', async () => {
      const overview = await mountOverview(api.systemMemory('warning'))

      expect(overview.find('.system-empty-note').exists()).toBe(false)
    })

    it('says that the sizes are estimates, a little below the real usage, with or without events', async () => {
      const { memory } = api

      const withEvents = await mountOverview(doesNotFit())
      const without = await mountOverview(memory([]))

      for (const overview of [withEvents, without]) {
        expect(text(overview.get('.system-overview > .system-note').element)).toBe('Sizes are estimates of the recorded data and a little below the real usage.')
      }
      expect(without.find('.system-headline').exists()).toBe(false)
    })

    it('leads to the default size with its address, and keeps the refresh interval', async () => {
      const overview = await mountOverview(doesNotFit(), '/system?refresh=20')

      const link = overview.get('a.btn')
      expect(link.text()).toBe('Change default size')
      expect(link.attributes('href')).toBe('/system/stores/default?refresh=20')
    })

    it('has no link to the default size without an API, the stores without one still use it', async () => {
      const { memory, unnamedStore, without } = api

      const overview = await mountOverview(memory([without('log', [unnamedStore(1, 1, 100)])]))

      expect(overview.find('a.btn').exists()).toBe(false)
    })
  })

  it('has the search index at the end', async () => {
    const overview = await mountOverview(api.systemMemory('warning', 'building'))

    expect(text(overview.get('.system-search-index .system-index-line').element)).toContain('Building')
    const sections = overview.findAll('section')
    expect(sections[sections.length - 1]!.classes()).toContain('system-search-index')
  })
})
