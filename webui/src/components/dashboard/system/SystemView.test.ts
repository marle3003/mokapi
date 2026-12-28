import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { answerBefore, requestCount } from '@/test-support/dashboard-api'
import { loadSystemDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { click, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

let api: typeof import('@/test-support/system-dashboard-api')
let SystemView: typeof import('./SystemView.vue').default

// The room of the frame is the body of the dashboard. jsdom has no layout, so the test says how wide it is.
let room = 1200

const mounted: VueWrapper[] = []

async function mountView(location = '/system') {
  const { wrapper, router } = await api.mountAt(SystemView, {}, location, true)
  mounted.push(wrapper)
  await flushPromises()
  const entry = (key: string) => wrapper.find<HTMLAnchorElement>(`a.entry-link[data-entry="${key}"]`)
  const marked = () => wrapper.findAll('a.entry-link[aria-current]').map(l => l.attributes('data-entry'))
  const tabs = () => wrapper.findAll('[role="tab"]')
  const selectedTab = () => text(tabs().find(tab => tab.attributes('aria-selected') === 'true')?.element)
  const right = () => wrapper.find('.detail-side')
  // the left side is hidden, or not mounted at all
  const leftShown = () => wrapper.find('.sides-left').exists() && wrapper.get<HTMLElement>('.sides-left').element.style.display !== 'none'
  return { wrapper, router, entry, marked, tabs, selectedTab, right, leftShown }
}

const focus = (element: Element) => (element as HTMLElement).focus()

describe('SystemView', () => {
  beforeEach(async () => {
    room = 1200
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => room)
    api = await loadSystemDashboard()
    SystemView = (await import('./SystemView.vue')).default
  })

  afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    vi.restoreAllMocks()
    resetDashboard()
  })

  describe('the list on the left', () => {
    it('has Overview as the first entry, marked while nothing is selected', async () => {
      const { entry, marked, wrapper } = await mountView()

      expect(wrapper.findAll('a.entry-link')[0].attributes('data-entry')).toBe('overview')
      expect(marked()).toEqual(['overview'])
      expect(wrapper.get('.sides-left').attributes('aria-label')).toBe('System')
      expect(text(entry('overview').element)).toBe('Overview 1 warning')
    })

    it('says no warning if the event stores fit into the limit', async () => {
      api.stubDashboardFetch({ memory: 'fits' })
      const { entry } = await mountView()

      expect(text(entry('overview').element)).toBe('Overview total and search index')
    })

    it('has no warning without a limit', async () => {
      api.stubDashboardFetch({ memory: 'noLimit' })
      const { entry } = await mountView()

      expect(text(entry('overview').element)).toBe('Overview total and search index')
    })

    it('marks the API of the address, and shows it on the right', async () => {
      const { marked, right } = await mountView('/system/stores/kafka/Orders')

      expect(marked()).toEqual(['kafka/Orders'])
      expect(right().attributes('aria-label')).toBe('Event store')
    })

    it('shows the overview on the right while no API is selected', async () => {
      const { right } = await mountView()

      expect(right().attributes('aria-label')).toBe('Overview')
    })

    it('marks the default size', async () => {
      const { marked } = await mountView('/system/stores/default')

      expect(marked()).toEqual(['default'])
    })

    it('stays mounted from one entry to the next, so that it keeps its scroll position and focus', async () => {
      const { wrapper, entry, router, marked } = await mountView()
      const list = wrapper.get('.store-list').element

      await click(entry('http/CRM API').element)
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/system/stores/http/CRM%20API')
      expect(marked()).toEqual(['http/CRM API'])
      expect(wrapper.get('.store-list').element).toBe(list)
    })

    it('stays on the entry and its right side while the data is loaded again', async () => {
      const { wrapper, marked, right } = await mountView('/system/stores/mqtt/Temperature%20Sensors')
      expect(requestCount('/api/system/memory')).toBe(1)

      await wrapper.get('.system-header button').trigger('click')
      await flushPromises()

      expect(requestCount('/api/system/memory')).toBe(2)
      expect(marked()).toEqual(['mqtt/Temperature Sensors'])
      expect(right().attributes('aria-label')).toBe('Event store')
    })
  })

  describe('header and tabs', () => {
    it('has the title, the uptime and the time of the load above the tabs Memory and Startup', async () => {
      const { wrapper, tabs, selectedTab } = await mountView()

      expect(text(wrapper.get('.system-title').element)).toBe('System')
      expect(text(wrapper.get('.system-uptime').element)).toBe('Up 3 days')
      expect(text(wrapper.get('.system-loaded').element)).toMatch(/^Loaded \d\d:\d\d:\d\d$/)
      expect(tabs().map(tab => tab.text())).toEqual(['Memory', 'Startup'])
      expect(selectedTab()).toBe('Memory')
    })

    it('keeps the tab Memory open on an API', async () => {
      const { selectedTab } = await mountView('/system/stores/http/CRM%20API')

      expect(selectedTab()).toBe('Memory')
    })

    it('shows Startup under its own address, without the list and a right side, and asks for no memory', async () => {
      const { wrapper, selectedTab, right } = await mountView('/system/startup')

      expect(selectedTab()).toBe('Startup')
      expect(wrapper.findAll('a.entry-link')).toHaveLength(0)
      expect(right().exists()).toBe(false)
      expect(wrapper.get('.two-sides').classes()).not.toContain('is-split')
      expect(requestCount('/api/system/memory')).toBe(0)
    })

    it('loads the memory only for the tab Memory, and once', async () => {
      await mountView('/system')

      expect(requestCount('/api/system/memory')).toBe(1)
      expect(requestCount('/api/system/config')).toBe(0)
    })

    it('loads the memory when the user comes from Startup', async () => {
      const { tabs, router, entry } = await mountView('/system/startup')

      await tabs()[0].trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/system')
      expect(requestCount('/api/system/memory')).toBe(1)
      expect(entry('overview').exists()).toBe(true)
    })

    it('has the same header and tabs on both tabs, and the tab Startup is reached with the arrow keys', async () => {
      const { wrapper, tabs, router } = await mountView('/system')
      focus(tabs()[0].element)

      await tabs()[0].trigger('keydown', { key: 'ArrowRight' })
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/system/startup')
      expect(document.activeElement).toBe(tabs()[1].element)
      expect(wrapper.find('.system-title').exists()).toBe(true)
    })
  })

  describe('ways back to the overview', () => {
    it('leads there with the Overview entry', async () => {
      const { entry, router } = await mountView('/system/stores/kafka/Orders')

      await click(entry('overview').element)

      expect(router.currentRoute.value.fullPath).toBe('/system')
    })

    it('leads there with the title System, also from Startup', async () => {
      const { wrapper, router } = await mountView('/system/startup')

      await click(wrapper.get('.system-title a').element)

      expect(router.currentRoute.value.fullPath).toBe('/system')
    })

    it('leads there with the tab Memory, which is the open one', async () => {
      const { tabs, router } = await mountView('/system/stores/kafka/Orders')

      await tabs()[0].trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/system')
    })
  })

  describe('the right side', () => {
    it('shows the overview with its warning, and an API with its size to change', async () => {
      const overview = await mountView('/system')
      expect(overview.right().find('.system-warning').exists()).toBe(true)
      expect(overview.right().find('.system-change-size').exists()).toBe(false)

      const crm = await mountView('/system/stores/http/CRM%20API')

      expect(crm.right().get('h2').text()).toBe('CRM API')
      expect(crm.right().find('.system-change-size').exists()).toBe(true)
    })

    it('says that an address names no event store, with the list beside it', async () => {
      const { right, entry } = await mountView('/system/stores/unknown')

      expect(right().get('h3').text()).toBe('Event store not found')
      expect(entry('overview').attributes('aria-current')).toBeUndefined()
    })

    it('puts the button of the warning on the API that grows the most, with the focus in New size', async () => {
      const { right, wrapper, router, marked } = await mountView('/system')

      await right().get('.system-warning button').trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/system/stores/http/Swagger%20Petstore')
      expect(marked()).toEqual(['http/Swagger Petstore'])
      expect(document.activeElement).toBe(wrapper.get('.detail-side input').element)
    })

    it('leads to the default size with the focus in New size if only stores without an API can grow', async () => {
      const { MB, memory, unnamedStore, without } = api
      api.stubDashboardFetch({ memory: memory([without('log', [unnamedStore(MB, 10, 500)])], 200 * MB, { usage: 300 * MB, limit: 512 * MB }) })
      const { right, wrapper, router } = await mountView('/system')

      await right().get('.system-warning button').trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/system/stores/default')
      expect(document.activeElement).toBe(wrapper.get('.detail-side input').element)
    })

    it('keeps what was entered for an API while the user looks at another one, and while the data is loaded again', async () => {
      const { wrapper, entry, right } = await mountView('/system/stores/http/CRM%20API')
      const field = () => right().get<HTMLInputElement>('input')
      await field().setValue('33')

      await click(entry('kafka/Orders').element)
      expect(field().element.value).toBe('50')
      await click(entry('http/CRM API').element)
      expect(field().element.value).toBe('33')

      await wrapper.get('.system-header button').trigger('click')
      await flushPromises()
      expect(field().element.value).toBe('33')
    })

    it('keeps an entry of its own for each API, and for the default size', async () => {
      const { entry, right } = await mountView('/system/stores/default')
      await right().get<HTMLInputElement>('input').setValue('77')

      await click(entry('http/CRM API').element)
      expect(right().get<HTMLInputElement>('input').element.value).toBe('20')

      await click(entry('default').element)
      expect(right().get<HTMLInputElement>('input').element.value).toBe('77')
    })
  })

  describe('the tab Startup', () => {
    it('shows the values of how Mokapi was started in the full width, and loads only them', async () => {
      const { wrapper } = await mountView('/system/startup')

      expect(wrapper.findAll('h3').map(h => text(h.element))).toEqual(['CLI flags 3', 'Arguments 2', 'Environment variables 6', 'Config file 7'])
      expect(text(wrapper.get('.startup-file').element)).toContain('/etc/mokapi/mokapi.yaml')
      expect(requestCount('/api/system/config')).toBe(1)
      expect(requestCount('/api/system/memory')).toBe(0)
    })

    it('loads the values when the user comes from Memory, and the memory again when the user comes back', async () => {
      const { tabs, wrapper } = await mountView('/system')
      expect(requestCount('/api/system/config')).toBe(0)

      await tabs()[1].trigger('click')
      await flushPromises()
      expect(requestCount('/api/system/config')).toBe(1)
      expect(wrapper.find('.startup-file').exists()).toBe(true)

      await tabs()[0].trigger('click')
      await flushPromises()
      expect(requestCount('/api/system/memory')).toBe(2)
      expect(wrapper.find('.startup-file').exists()).toBe(false)
    })

    it('has Refresh and the time of the load for the tab that is open', async () => {
      const { wrapper, tabs } = await mountView('/system/startup')
      expect(text(wrapper.get('.system-loaded').element)).toMatch(/^Loaded \d\d:\d\d:\d\d$/)

      await wrapper.get('.system-header button').trigger('click')
      await flushPromises()

      expect(requestCount('/api/system/config')).toBe(2)
      expect(requestCount('/api/system/memory')).toBe(0)

      await tabs()[0].trigger('click')
      await flushPromises()
      await wrapper.get('.system-header button').trigger('click')
      await flushPromises()

      expect(requestCount('/api/system/memory')).toBe(2)
      expect(requestCount('/api/system/config')).toBe(2)
    })

    it('says that Mokapi found no config file and where it looked', async () => {
      api.stubDashboardFetch({ startup: 'noConfigFile' })
      const { wrapper } = await mountView('/system/startup')

      expect(text(wrapper.get('.startup-file').element)).toContain('No config file found.')
      expect(wrapper.findAll('h3').map(h => text(h.element))).not.toContain('Config file 7')
    })
  })

  describe('while the data loads and when it fails', () => {
    // a request that is not answered, as one that takes a moment
    function holdBack(path: string) {
      const stubbed = globalThis.fetch
      vi.stubGlobal('fetch', vi.fn((input: RequestInfo | URL, init?: RequestInit) =>
        new URL(String(input), 'http://localhost').pathname === path ? new Promise<Response>(() => undefined) : stubbed(input, init)))
    }

    // the answers of the path fail with a 500 while `failing.now` is true
    function failWhile(path: string) {
      const failing = { now: false }
      answerBefore(url => failing.now && url.pathname === path ? new Response('boom', { status: 500, statusText: 'Internal Server Error' }) : undefined)
      return failing
    }

    const alert = (wrapper: VueWrapper) => wrapper.find('[role="alert"]')
    const refresh = async (wrapper: VueWrapper) => {
      await wrapper.get('.system-header button').trigger('click')
      await flushPromises()
    }

    it.each([
      ['/system', '/api/system/memory', 'Loading memory...'],
      ['/system/startup', '/api/system/config', 'Loading startup values...'],
    ])('says that it loads below the header and the tabs at %s, without the list and a right side', async (location, path, sentence) => {
      holdBack(path)
      const { wrapper, tabs, right } = await mountView(location)

      expect(text(wrapper.get('[role="status"]').element)).toBe(sentence)
      expect(tabs()).toHaveLength(2)
      expect(wrapper.find('.system-header button').exists()).toBe(true)
      expect(wrapper.findAll('a.entry-link')).toHaveLength(0)
      expect(right().exists()).toBe(false)
      expect(wrapper.find('.system-loaded').exists()).toBe(false)
    })

    it.each([
      ['/system', '/api/system/memory', 'Memory could not be loaded'],
      ['/system/startup', '/api/system/config', 'Startup values could not be loaded'],
    ])('says why it failed and has Try again at %s, and loads again with it', async (location, path, title) => {
      const failing = failWhile(path)
      failing.now = true
      const { wrapper } = await mountView(location)

      expect(text(alert(wrapper).get('h3').element)).toBe(title)
      expect(text(alert(wrapper).element)).toContain('Internal Server Error: boom')
      expect(wrapper.findAll('a.entry-link')).toHaveLength(0)
      expect(alert(wrapper).text()).not.toContain('last successful load')

      failing.now = false
      await alert(wrapper).get('button').trigger('click')
      await flushPromises()

      expect(alert(wrapper).exists()).toBe(false)
      expect(requestCount(path)).toBe(2)
      expect(wrapper.find('.system-loaded').exists()).toBe(true)
    })

    it('keeps the old memory with a notice above it when a refresh fails, and takes the next answer', async () => {
      const failing = failWhile('/api/system/memory')
      const { wrapper, marked, right, entry } = await mountView('/system/stores/mqtt/Temperature%20Sensors')

      failing.now = true
      await refresh(wrapper)

      expect(text(alert(wrapper).get('h3').element)).toBe('Memory could not be loaded')
      expect(text(alert(wrapper).element)).toContain('What is shown below is the data of the last successful load.')
      expect(marked()).toEqual(['mqtt/Temperature Sensors'])
      expect(right().attributes('aria-label')).toBe('Event store')
      expect(entry('overview').exists()).toBe(true)
      // above both sides, so it is also seen with an API open and with room for one side only
      expect(alert(wrapper).element.closest('.sides-notice')).not.toBeNull()

      failing.now = false
      await alert(wrapper).get('button').trigger('click')
      await flushPromises()

      expect(alert(wrapper).exists()).toBe(false)
    })

    it('keeps the old startup values with a notice above them when a refresh fails', async () => {
      const failing = failWhile('/api/system/config')
      const { wrapper } = await mountView('/system/startup')
      const loaded = text(wrapper.get('.system-loaded').element)

      failing.now = true
      await refresh(wrapper)

      expect(text(alert(wrapper).get('h3').element)).toBe('Startup values could not be loaded')
      expect(wrapper.findAll('h3').map(h => text(h.element))).toContain('CLI flags 3')
      expect(text(wrapper.get('.system-loaded').element)).toBe(loaded)
    })

    it.each([
      ['/system', '/api/system/memory'],
      ['/system/startup', '/api/system/config'],
    ])('says nothing about a failed refresh while the connection is lost at %s, the banner of the dashboard does', async (location, path) => {
      const { useConnection } = await import('@/composables/connection')
      const connection = useConnection()
      connection.start()
      try {
        const { wrapper } = await mountView(location)
        const stubbed = globalThis.fetch
        vi.stubGlobal('fetch', vi.fn((input: RequestInfo | URL, init?: RequestInit) =>
          new URL(String(input), 'http://localhost').pathname === path ? Promise.reject(new TypeError('Failed to fetch')) : stubbed(input, init)))

        await refresh(wrapper)

        expect(alert(wrapper).exists()).toBe(false)
        expect(wrapper.find(location === '/system' ? 'a.entry-link' : '.startup-file').exists()).toBe(true)
      } finally {
        connection.stop()
      }
    })

    it('keeps the list, its focus and the selection while the data is loaded again', async () => {
      const { wrapper, entry, marked } = await mountView('/system/stores/http/CRM%20API')
      const list = wrapper.get('.store-list').element
      focus(entry('kafka/Orders').element)

      await refresh(wrapper)

      expect(wrapper.get('.store-list').element).toBe(list)
      expect(document.activeElement).toBe(entry('kafka/Orders').element)
      expect(marked()).toEqual(['http/CRM API'])
    })

    it('loads the data once and again only with Refresh', async () => {
      vi.useFakeTimers({ shouldAdvanceTime: true })
      try {
        const { wrapper } = await mountView('/system')

        await vi.advanceTimersByTimeAsync(60_000)
        expect(requestCount('/api/system/memory')).toBe(1)

        await refresh(wrapper)
        expect(requestCount('/api/system/memory')).toBe(2)
      } finally {
        vi.useRealTimers()
      }
    })
  })

  describe('with room for one side only', () => {
    beforeEach(() => { room = 700 })

    it('starts with the list, where Overview is the first entry', async () => {
      const { entry, right, leftShown } = await mountView('/system')

      expect(leftShown()).toBe(true)
      expect(right().exists()).toBe(false)
      expect(entry('overview').attributes('aria-current')).toBe('page')
    })

    it('shows the overview on the right when Overview is clicked, and the list again with the button back', async () => {
      const { entry, right, leftShown, router } = await mountView('/system')

      await click(entry('overview').element)

      expect(leftShown()).toBe(false)
      expect(right().attributes('aria-label')).toBe('Overview')
      expect(text(right().get('.detail-back').element)).toBe('Event stores')
      expect(router.currentRoute.value.fullPath).toBe('/system')

      await right().get('.detail-back').trigger('click')
      await flushPromises()

      expect(leftShown()).toBe(true)
      expect(right().exists()).toBe(false)
    })

    it('shows an API alone with the button back, which leads to the list at the overview', async () => {
      const { right, leftShown, router } = await mountView('/system/stores/kafka/Orders')

      expect(leftShown()).toBe(false)
      expect(text(right().get('.detail-back').element)).toBe('Event stores')

      await right().get('.detail-back').trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/system')
      expect(leftShown()).toBe(true)
    })

    it('shows the list with the tabs for Startup, which has no right side', async () => {
      const { leftShown, right, selectedTab } = await mountView('/system/startup')

      expect(leftShown()).toBe(true)
      expect(selectedTab()).toBe('Startup')
      expect(right().exists()).toBe(false)
    })

    it('leads from the warning to the API with the focus in New size, and the button back leads to the list', async () => {
      const { right, wrapper, leftShown } = await mountView('/system')
      await click(wrapper.get('a.entry-link[data-entry="overview"]').element)

      await right().get('.system-warning button').trigger('click')
      await flushPromises()

      expect(leftShown()).toBe(false)
      expect(right().get('h2').text()).toBe('Swagger Petstore')
      expect(document.activeElement).toBe(right().get('input').element)

      await right().get('.detail-back').trigger('click')
      await flushPromises()
      expect(leftShown()).toBe(true)
    })

    it('shows both sides from 760 px', async () => {
      room = 760
      const { leftShown, right } = await mountView('/system/stores/kafka/Orders')

      expect(leftShown()).toBe(true)
      expect(right().exists()).toBe(true)
      expect(right().find('.detail-back').exists()).toBe(false)
    })
  })
})
