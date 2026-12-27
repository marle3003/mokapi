import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { refreshAll } from '@/test-support/dashboard-api'
import { loadSearchDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

// The whole search over the mock of the search API: the two sides, the switch below 760 px and what the views on the right
// leave alone. The sides themselves are tested in search/SearchList.test.ts and search/SearchDetail.test.ts.

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/connection', async () => {
  const { ref } = await import('vue')
  return {
    useConnection: () => ({
      isConnected: ref(true),
      isMonitoring: () => false,
      onReconnect: () => undefined,
      monitoredFetch: (...args: Parameters<typeof fetch>) => globalThis.fetch(...args),
    }),
  }
})
vi.mock('@/composables/use-tabs', async () => {
  const { ref } = await import('vue')
  return { useTabs: () => ({ activeId: ref(1), tabs: ref([{ id: 1 }]), searchFocus: ref(0), openInNewTab: vi.fn() }) }
})
vi.mock('./log/EventPanel.vue', async () => (await import('@/test-support/view-stub')).viewStub('event-panel'))
vi.mock('./SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/search-dashboard-api')
let Search: typeof import('./Search.vue').default
let host: typeof import('@/test-support/breadcrumb-host')
let wrapper: VueWrapper | undefined

// The room of the frame is the body of the dashboard. jsdom has no layout, so the test says how wide it is.
let room = 1200

async function mountSearch(query = '') {
  const mounted = await api.mountAt(host.withBreadcrumb(Search), {}, `/search${query}`)
  wrapper = mounted.wrapper
  const el = wrapper.element.parentElement as HTMLElement
  const left = () => el.querySelector<HTMLElement>('.sides-left')!
  const right = () => el.querySelector<HTMLElement>('.detail-side')
  const rows = () => [...el.querySelectorAll<HTMLAnchorElement>('a.search-item')]
  const click = async (element: Element) => {
    element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }))
    await flushPromises()
  }
  return { el, router: mounted.router, left, right, rows, click, wrapper }
}

describe('Search', () => {
  beforeEach(async () => {
    room = 1200
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => room)
    Element.prototype.scrollIntoView = vi.fn()
    api = await loadSearchDashboard()
    api.stubDashboardFetch()
    host = await import('@/test-support/breadcrumb-host')
    Search = (await import('./Search.vue')).default
  })

  afterEach(() => {
    wrapper?.unmount()
    wrapper = undefined
    document.body.innerHTML = ''
    delete (Element.prototype as Partial<Element>).scrollIntoView
    vi.restoreAllMocks()
    resetDashboard()
  })

  it('has the list and the right side from the start, the right side asks for a result once there are some', async () => {
    const { left, right } = await mountSearch('?q=pet')

    expect(left().getAttribute('aria-label')).toBe('Search')
    expect(text(right()!.querySelector('.state-message h3'))).toBe('Select a result')
  })

  it('shows a result on the right and keeps the list, which marks it', async () => {
    const { left, right, rows, click, el } = await mountSearch('?q=quarterly')

    await click(rows()[0]!)

    expect(left().style.display).toBe('')
    expect(rows()[0]!.getAttribute('aria-current')).toBe('true')
    expect(el.querySelector('.stub-event-panel')).not.toBeNull()
    expect(right()!.querySelector('.detail-back')).toBeNull()
  })

  describe('with little room', () => {
    it.each([[760, true], [759, false]])('at %i px the sides are %s side by side', async (width, sideBySide) => {
      room = width

      const { left, right, rows, click } = await mountSearch('?q=quarterly')
      await click(rows()[0]!)

      expect(!!right()).toBe(true)
      expect(left().style.display === '').toBe(sideBySide)
    })

    it('shows the list first, the result in the full width after a click, with the button back to the results', async () => {
      room = 700
      const { left, right, rows, click, router } = await mountSearch('?q=quarterly')
      expect(right()).toBeNull()

      await click(rows()[0]!)
      expect(left().style.display).toBe('none')
      const back = right()!.querySelector<HTMLButtonElement>('.detail-back')!
      expect(text(back)).toBe('Results')

      await click(back)
      expect(router.currentRoute.value.query.selected).toBeUndefined()
      expect(left().style.display).toBe('')
      expect(right()).toBeNull()
    })

    it('shows the new results in the list after the button back to the results', async () => {
      room = 700
      const { el, rows, left, click, router } = await mountSearch('?q=pet&refresh=20')
      // the guard of the real router keeps ?refresh with every step (router/index.test.ts)
      router.beforeEach((to, from) => from.query.refresh && !to.query.refresh ? { ...to, query: { ...to.query, refresh: from.query.refresh } } : undefined)
      await click(rows()[0]!)
      expect(left().style.display).toBe('none')

      api.newEventsArrive(1)
      await refreshAll()
      await click(el.querySelector<HTMLButtonElement>('.detail-back')!)

      expect(left().style.display).toBe('')
      expect(text(el.querySelector('.search-notice'))).toContain('1 new result')
      expect(el.querySelector('button[aria-label="Show new results"]')).not.toBeNull()
    })

    it('keeps the list mounted behind the result, so it keeps its text and results', async () => {
      room = 700
      const { el, rows, click } = await mountSearch('?q=quarterly')
      const input = el.querySelector<HTMLInputElement>('input[aria-label="Search"]')!

      await click(rows()[0]!)

      expect(el.querySelector('input[aria-label="Search"]')).toBe(input)
      expect(input.value).toBe('quarterly')
      expect(rows().length).toBe(1)
    })
  })

  describe('a file on the right', () => {
    // the view of a file adds its name to the breadcrumb of its page, the search has none
    it('adds nothing to the breadcrumb of the page around the search', async () => {
      const file = (api.search({ q: 'chat', group: 'files' }).body as unknown as { results: { params: { id: string } }[] }).results[0]!
      const { el, wrapper } = await mountSearch(`?q=chat&selected=${encodeURIComponent(`config:${file.params.id}`)}`)

      expect(text(el.querySelector('.detail-side'))).toContain('file://chat.json')
      expect(host.tailTexts(wrapper!)).toEqual([])
    })
  })
})
