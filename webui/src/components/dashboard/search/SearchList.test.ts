import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { refreshAll } from '@/test-support/dashboard-api'
import { loadSearchDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

// The left side of the search over the mock of the search API (e2e/mocks/search.ts): every state of the table "States" of the spec,
// the chips, the groups and the keys. The right side is tested in SearchDetail.test.ts.

const state = vi.hoisted(() => ({ connected: { value: true } as { value: boolean } }))
vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/connection', async () => {
  const { ref } = await import('vue')
  state.connected = ref(true)
  return {
    useConnection: () => ({
      isConnected: state.connected,
      isMonitoring: () => false,
      onReconnect: () => undefined,
      monitoredFetch: (...args: Parameters<typeof fetch>) => globalThis.fetch(...args),
    }),
  }
})
const tabs = vi.hoisted(() => ({ searchFocus: { value: 0 } as { value: number } }))
vi.mock('@/composables/use-tabs', async () => {
  const { ref } = await import('vue')
  tabs.searchFocus = ref(0)
  return { useTabs: () => ({ activeId: ref(1), tabs: ref([{ id: 1 }]), searchFocus: tabs.searchFocus, openInNewTab: vi.fn() }) }
})

let api: typeof import('@/test-support/search-dashboard-api')
let SearchList: typeof import('./SearchList.vue').default
let useSearch: typeof import('@/composables/use-search').useSearch

let wrapper: VueWrapper | undefined

async function mountList(query = '') {
  let search!: ReturnType<typeof useSearch>
  const host = defineComponent({
    setup() {
      search = useSearch()
      return () => h('section', { class: 'sides-left' }, h(SearchList, { search }))
    },
  })
  const mounted = await api.mountAt(host, {}, `/search${query}`)
  const { router } = mounted
  wrapper = mounted.wrapper
  const el = wrapper.element as HTMLElement
  const input = () => el.querySelector<HTMLInputElement>('input[aria-label="Search"]')!
  const rows = () => [...el.querySelectorAll<HTMLAnchorElement>('a.search-item')]
  const titles = () => rows().map(r => text(r.querySelector('.search-item-title')))
  const group = (name: string) => el.querySelector(`section[aria-label="${name}"]`)!
  const chips = () => [...el.querySelectorAll<HTMLButtonElement>('.search-chips button')]
  const chip = (name: string) => chips().find(c => text(c)?.startsWith(name))!
  const button = (name: string | RegExp) => [...el.querySelectorAll('button')].find(b => typeof name === 'string' ? text(b) === name : name.test(text(b) ?? ''))!
  const click = async (element: Element, init: MouseEventInit = {}) => {
    element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0, ...init }))
    await flushPromises()
  }
  const type = async (value: string) => {
    input().value = value
    input().dispatchEvent(new Event('input'))
    await flushPromises()
  }
  const key = async (name: string, target: Element = input()) => {
    const event = new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true })
    target.dispatchEvent(event)
    await flushPromises()
    return event
  }
  return { el, router, search, input, rows, titles, group, chips, chip, button, click, type, key }
}

// the parts of a line, which are separated by the layout (flex, block) and not by a space
const parts = (element: Element | null | undefined) => [...element?.children ?? []].map(child => text(child))

const asked = () => vi.mocked(globalThis.fetch).mock.calls.map(([url]) => String(url)).filter(url => url.startsWith('/api/search'))

describe('SearchList', () => {
  beforeEach(async () => {
    Element.prototype.scrollIntoView = vi.fn()
    api = await loadSearchDashboard()
    SearchList = (await import('./SearchList.vue')).default
    ;({ useSearch } = await import('@/composables/use-search'))
    state.connected.value = true
  })

  afterEach(() => {
    wrapper?.unmount()
    wrapper = undefined
    document.body.innerHTML = ''
    delete (Element.prototype as Partial<Element>).scrollIntoView
    vi.useRealTimers()
    resetDashboard()
  })

  describe('nothing typed', () => {
    it('says what the search finds, offers three example queries and the search tips, and asks for nothing', async () => {
      const { el } = await mountList()

      expect(text(el)).toContain('Finds what you defined, what Mokapi recorded and your files.')
      const examples = [...el.querySelectorAll('.search-example')].map(e => [text(e.querySelector('code')), text(e.querySelector('span'))])
      expect(examples).toEqual([
        ['+statusCode:>=400 +type:event', 'Requests that were answered with an error'],
        ['method:GET', 'GET operations and the GET requests that were sent'],
        ['type:config', 'Your configuration files'],
      ])
      expect(el.querySelector('.search-chips')).toBeNull()
      expect(asked()).toEqual([])
    })

    it('searches for the example that is clicked, the text is in the input and in the address', async () => {
      const { el, input, router, click } = await mountList()

      await click(el.querySelectorAll('.search-example')[2]!)

      expect(input().value).toBe('type:config')
      expect(router.currentRoute.value.query.q).toBe('type:config')
      expect(asked().length).toBe(3)
    })

    it('has the focus in the input', async () => {
      const { input } = await mountList()

      expect(document.activeElement).toBe(input())
    })

    it('puts the focus in the input again when the Search icon or / ask for it', async () => {
      const { input, rows } = await mountList('?q=pet')
      rows()[0]!.focus()

      tabs.searchFocus.value++
      await flushPromises()

      expect(document.activeElement).toBe(input())
    })

    it('shows the search tips below the list, which open and close', async () => {
      const { el, button, click } = await mountList()
      expect(el.querySelector('.search-tips')).toBeNull()

      await click(button('Search tips'))
      expect(text(el.querySelector('.search-tips'))).toContain('Words are combined with OR.')
      expect(button('Hide search tips').getAttribute('aria-expanded')).toBe('true')

      await click(button('Hide search tips'))
      expect(el.querySelector('.search-tips')).toBeNull()
    })
  })

  describe('typing', () => {
    it('searches 1 s after the last key, or at once with Enter', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
      const { input, type, key, router } = await mountList()

      await type('pet')
      vi.advanceTimersByTime(900)
      await flushPromises()
      expect(asked()).toEqual([])

      await key('Enter', input())
      expect(router.currentRoute.value.query.q).toBe('pet')
      expect(asked().length).toBe(3)
    })

    it('clears the text with the button, which is there only while there is text', async () => {
      const { el, input, router, click } = await mountList('?q=pet')

      await click(el.querySelector('button[aria-label="Clear search"]')!)

      expect(input().value).toBe('')
      expect(router.currentRoute.value.query.q).toBeUndefined()
      expect(el.querySelector('button[aria-label="Clear search"]')).toBeNull()
      expect(text(el)).toContain('Finds what you defined')
    })

    it('clears the text with Escape in the input, and the selected result goes with it', async () => {
      const { input, router, key } = await mountList('?q=pet&selected=event%3Ahttp%3Ae1')

      await key('Escape')

      expect(input().value).toBe('')
      expect(router.currentRoute.value.query).toEqual({})
    })

    it('closes the selected result of a link with Escape in an empty input', async () => {
      const { router, key } = await mountList('?selected=event%3Ahttp%3Ae1')

      await key('Escape')

      expect(router.currentRoute.value.query).toEqual({})
    })
  })

  describe('the results', () => {
    it('lists the groups in the order Recorded, Defined, Files, each with its first 6 results', async () => {
      const { el, titles, group } = await mountList('?q=chat')

      expect([...el.querySelectorAll('.search-group-head')].map(h => text(h)?.replace(/ Show all.*/, ''))).toEqual(['Recorded', 'Defined', 'Files'])
      expect(titles().length).toBe(6 + 6 + 2)
      expect(['Recorded', 'Defined', 'Files'].map(name => group(name).querySelectorAll('a.search-item').length)).toEqual([6, 6, 2])
    })

    it('has the number of every group in its chip and All is their sum', async () => {
      const { chips } = await mountList('?q=chat')

      expect(chips().map(c => text(c))).toEqual(['All 28', 'Recorded 19', 'Defined 7', 'Files 2'])
    })

    it('offers Show all N for a group that has more, which selects its chip', async () => {
      const { el, group, button, click, router } = await mountList('?q=chat')
      expect(text(group('Files'))).not.toContain('Show all')

      await click(button('Show all 19'))

      expect(router.currentRoute.value.query.group).toBe('recorded')
      expect(el.querySelector('.search-group-head')).toBeNull()
      expect(button('Recorded 19')!.getAttribute('aria-pressed')).toBe('true')
    })

    it('lists the results of a chip in one list of 20 and loads the next page with Load more', async () => {
      const { el, rows, button, click } = await mountList('?q=api&group=recorded')
      expect(rows().length).toBe(20)
      expect(parts(el.querySelector('.search-more'))).toEqual(['20 of 49', 'Load more'])

      await click(button('Load more'))
      expect(rows().length).toBe(40)
      expect(parts(el.querySelector('.search-more'))).toEqual(['40 of 49', 'Load more'])

      await click(button('Load more'))
      expect(rows().length).toBe(49)
      expect(el.querySelector('.search-more')).toBeNull()
    })

    it('says why Load more failed and tries the page again', async () => {
      const { el, rows, button, click } = await mountList('?q=api&group=recorded')
      const failing = vi.mocked(globalThis.fetch).getMockImplementation()!
      vi.mocked(globalThis.fetch).mockImplementation((input, init) => String(input).includes('index=1')
        ? Promise.resolve(new Response(JSON.stringify({ message: 'index closed' }), { status: 500 }))
        : failing(input, init))

      await click(button('Load more'))

      expect(rows().length).toBe(20)
      expect(parts(el.querySelector('.search-more'))).toEqual(['20 of 49', 'index closed', 'Try again'])
      vi.mocked(globalThis.fetch).mockImplementation(failing)
      await click(button('Try again'))
      expect(rows().length).toBe(40)
    })

    it('disables a chip without results, but not the selected one', async () => {
      const { chip } = await mountList('?q=pet')

      expect(chip('Files').disabled).toBe(true)
      expect(chip('Recorded').disabled).toBe(false)
    })

    it('has the protocols with their numbers in the select, which changes the results and the numbers of the chips', async () => {
      const { el, chips, chip, router } = await mountList('?q=mokapi')
      const select = el.querySelector<HTMLSelectElement>('select[aria-label="Protocol"]')!
      expect([...select.options].map(o => text(o))).toEqual(['Protocol', 'HTTP (3)', 'Kafka (15)', 'MQTT (1)', 'LDAP (16)', 'Mail (8)'])

      select.value = 'kafka'
      select.dispatchEvent(new Event('change'))
      await flushPromises()

      expect(router.currentRoute.value.query.protocol).toBe('kafka')
      // files belong to no protocol, the select keeps its numbers: they follow the text and not the protocol
      expect(chips().map(c => text(c))).toEqual(['All 15', 'Recorded 12', 'Defined 3', 'Files 0'])
      expect(chip('Files').disabled).toBe(true)
      expect(select.value).toBe('kafka')
      expect([...select.options].map(o => text(o))).toEqual(['Protocol', 'HTTP (3)', 'Kafka (15)', 'MQTT (1)', 'LDAP (16)', 'Mail (8)'])

      // the first option removes the restriction
      select.value = ''
      select.dispatchEvent(new Event('change'))
      await flushPromises()

      expect(router.currentRoute.value.query.protocol).toBeUndefined()
      expect(chip('Files').disabled).toBe(false)
      expect(select.value).toBe('')
    })

    it('shows no select where no result has a protocol', async () => {
      const { el } = await mountList('?q=job&group=recorded')

      expect(el.querySelector('select')).toBeNull()
    })

    it('does not show an answer that a newer search has overtaken', async () => {
      const real = vi.mocked(globalThis.fetch).getMockImplementation()!
      let release!: () => void
      const slow = new Promise<void>(resolve => { release = resolve })
      vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
        if (String(input).includes('q=pet')) {
          await slow
        }
        return real(input, init)
      })
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
      const { type, key, input, titles } = await mountList()
      await type('pet')
      await key('Enter', input())
      await type('quarterly')
      await key('Enter', input())
      expect(titles()).toEqual(['Quarterly report'])

      release()
      await flushPromises()

      expect(titles()).toEqual(['Quarterly report'])
    })
  })

  describe('a row', () => {
    it('has the badge, the title, the status and below them the time, the service and the matched text', async () => {
      const { rows } = await mountList('?q=findByStatus&group=recorded')

      const row = rows().find(r => text(r.querySelector('.badge')) === 'GET' && !r.querySelector('.search-item-reason'))!
      expect(parts(row.querySelector('.search-item-head'))).toEqual(['GET', '/pet/findByStatus', '201'])
      expect(text(row.querySelector('.search-item-sub'))).toMatch(/^(\d\d-\d\d )?\d\d:\d\d:\d\d · Swagger Petstore · \/pet\/findByStatus \.\.\. http:\/\/127\.0\.0\.1:18080\/pet\/findByStatus$/)
      expect(row.querySelector('mark')!.textContent).toBe('findByStatus')
    })

    it('has the host of a request in its tooltip and shows only path and query', async () => {
      const { rows } = await mountList('?q=findByStatus&group=recorded')

      const title = rows().find(r => text(r.querySelector('.badge')) === 'GET')!.querySelector('.search-item-title')!
      expect(text(title)).toBe('/pet/findByStatus')
      expect(title.getAttribute('title')).toBe('http://127.0.0.1:18080/pet/findByStatus')
    })

    it('shows the reason of a failed request in place of the second line, in the color of the failure', async () => {
      const { rows } = await mountList('?q=findByStatus&group=recorded')

      const failed = rows().find(r => r.querySelector('.search-item-reason'))!
      expect(text(failed.querySelector('.search-item-reason'))).toBe('Script error: An example script error message')
      expect(failed.querySelector('.search-item-reason')!.classList.contains('error')).toBe(true)
      expect(failed.querySelector('.search-item-sub:not(.search-item-reason)')).toBeNull()
    })

    it('has no status for a definition, a path and its operations are one result each', async () => {
      const { group } = await mountList('?q=findByStatus&group=defined')

      const rows = [...group('Defined').querySelectorAll('a.search-item')]
      expect(rows.map(r => text(r.querySelector('.badge')))).toEqual(['HTTP', 'GET'])
      expect(rows.every(r => r.querySelector('.search-item-status') === null)).toBe(true)
    })

    it('has the method badge in the color of its method and a grey one for the rest', async () => {
      const { rows } = await mountList('?q=findByStatus')

      const get = rows().find(r => text(r.querySelector('.badge')) === 'GET')!.querySelector('.badge')!
      const path = rows().find(r => text(r.querySelector('.badge')) === 'HTTP')!.querySelector('.badge')!
      expect([...get.classList]).toContain('operation')
      expect([...get.classList]).toContain('get')
      expect([...path.classList]).toContain('bg-secondary')
    })

    it('renders the matched text with <mark> and never as HTML', async () => {
      const { rows } = await mountList('?q=quarterly')

      expect(rows()[0]!.querySelector('.search-item-sub')!.innerHTML).toContain('<mark>Quarterly</mark>')
      expect(rows()[0]!.innerHTML).not.toContain('&lt;mark')
    })

    it('links to the result in this search, so a Ctrl click or a middle click opens the address in a tab', async () => {
      const { rows, router } = await mountList('?q=quarterly')

      const href = rows()[0]!.getAttribute('href')!
      const resolved = router.resolve(href)
      expect(resolved.path).toBe('/search')
      expect(resolved.query.q).toBe('quarterly')
      expect(resolved.query.selected).toMatch(/^event%3Amail%3A|^event:mail:/)
    })

    it('selects a result with a click, without a navigation, and marks it', async () => {
      const { rows, click, router } = await mountList('?q=quarterly')

      await click(rows()[0]!)

      expect(router.currentRoute.value.query.selected).toBe(rows()[0]!.closest('li')!.dataset.searchKey)
      expect(rows()[0]!.getAttribute('aria-current')).toBe('true')
    })

    it('leaves a Ctrl click to the link', async () => {
      const { rows, click, router } = await mountList('?q=quarterly')

      await click(rows()[0]!, { ctrlKey: true })

      expect(router.currentRoute.value.query.selected).toBeUndefined()
    })
  })

  describe('searching', () => {
    it('says so while the first search runs', async () => {
      vi.mocked(globalThis.fetch).mockImplementation(() => new Promise(() => undefined))

      const { el } = await mountList('?q=pet')

      expect(el.querySelector('.search-note')!.textContent).toBe('Searching...')
    })

    it('keeps the last results and dims them while the next search runs, then lists the new ones', async () => {
      const { el, titles, type, key, input } = await mountList('?q=pet')
      const real = vi.mocked(globalThis.fetch).getMockImplementation()!
      const before = titles()
      const answers: (() => void)[] = []
      vi.mocked(globalThis.fetch).mockImplementation((...args) => new Promise(resolve => answers.push(() => resolve(real(...args)))))

      await type('quarterly')
      await key('Enter', input())

      expect(titles()).toEqual(before)
      expect(el.querySelector('.search-list')!.classList.contains('is-dimmed')).toBe(true)
      expect(text(el.querySelector('.search-note'))).toBe('Searching...')

      answers.forEach(answer => answer())
      await flushPromises()

      expect(titles()).toEqual(['Quarterly report'])
      expect(el.querySelector('.search-list')!.classList.contains('is-dimmed')).toBe(false)
      expect(el.querySelector('.search-note')).toBeNull()
    })
  })

  describe('no results', () => {
    it('says what nothing contains, tries the text with a wildcard and tells that older events are gone', async () => {
      const { el } = await mountList('?q=zzz')

      expect(text(el.querySelector('.search-state h3'))).toBe('Nothing contains "zzz"')
      expect(text(el.querySelector('.search-state'))).toContain('Try zzz* to find words that start with it.')
      expect(text(el.querySelector('.search-state'))).toContain('Older events are no longer kept.')
      expect(el.querySelector('.search-chips')).toBeNull()
    })
  })

  describe('a filter without a match', () => {
    it('says which filter has no result and clears it', async () => {
      const { el, button, click, router, rows } = await mountList('?q=pet&group=files')

      expect(text(el.querySelector('.search-state h3'))).toBe('No result in Files')

      await click(button('Clear filter'))

      expect(router.currentRoute.value.query.group).toBeUndefined()
      expect(rows().length).toBeGreaterThan(0)
    })

    it('names the protocol too', async () => {
      const { el } = await mountList('?q=quarterly&protocol=http&group=recorded')

      expect(text(el.querySelector('.search-state h3'))).toBe('No HTTP result in Recorded')
    })
  })

  describe('a text that cannot be read', () => {
    it('names an open quote at once, shows the tips and asks for nothing', async () => {
      const { el, type } = await mountList()

      await type('"open')

      expect(text(el.querySelector('.search-warning b'))).toBe('A quote is not closed')
      expect(text(el.querySelector('.search-warning'))).toContain('Close it with " or remove it. The search starts as soon as the query is complete.')
      expect(el.querySelector('.search-warning')!.getAttribute('role')).toBe('alert')
      expect(text(el.querySelector('.search-tips'))).toContain('Words are combined with OR.')
      expect(el.querySelector('.search-tips-toggle')).toBeNull()
      expect(asked()).toEqual([])
    })

    it('names a field without a value', async () => {
      const { el, type } = await mountList()

      await type('name:')

      expect(text(el.querySelector('.search-warning b'))).toBe('"name:" needs a value')
    })

    it('says that the query cannot be read after a 400 of the server, with the tips open', async () => {
      const { el } = await mountList('?q=%2B%2B%2B')

      expect(text(el.querySelector('.search-warning'))).toBe("The query can't be read")
      expect(el.querySelector('.search-tips')).not.toBeNull()
    })

    it('searches when the text is complete, and the tips close', async () => {
      const { el, type, search } = await mountList()
      await type('name:')

      await type('name:pet')
      await search.searchNow()

      expect(el.querySelector('.search-warning')).toBeNull()
      expect(el.querySelector('.search-tips')).toBeNull()
      expect(asked().length).toBe(3)
    })
  })

  describe('a failed search', () => {
    it('says Search failed with the reason, and searches again with Try again', async () => {
      const { el, button, click, titles, type, key, input } = await mountList('?q=crash')

      expect(parts(el.querySelector('.search-warning'))).toEqual(['Search failed', 'Try again'])
      expect(text(el.querySelector('.search-warning'))).toContain('index closed')
      expect(el.querySelector('.search-warning')!.getAttribute('role')).toBe('alert')
      const before = asked().length

      await click(button('Try again'))

      expect(asked().length).toBe(before + 3)
      expect(parts(el.querySelector('.search-warning'))).toEqual(['Search failed', 'Try again'])
      expect(text(el.querySelector('.search-warning'))).toContain('index closed')

      await type('quarterly')
      await key('Enter', input())

      expect(el.querySelector('.search-warning')).toBeNull()
      expect(titles()).toEqual(['Quarterly report'])
    })
  })

  describe('connection lost', () => {
    it('dims the results, which stay', async () => {
      const { el, titles } = await mountList('?q=pet')
      const before = titles()

      state.connected.value = false
      await flushPromises()

      expect(titles()).toEqual(before)
      expect(el.querySelector('.search-list')!.classList.contains('is-dimmed')).toBe(true)
    })
  })

  describe('the keys', () => {
    it('leads from the input to the first result with the arrow down, and back with the arrow up', async () => {
      const { input, rows, key } = await mountList('?q=pet')

      const down = await key('ArrowDown')
      expect(down.defaultPrevented).toBe(true)
      expect(document.activeElement).toBe(rows()[0])

      await key('ArrowUp', rows()[0]!)
      expect(document.activeElement).toBe(input())
    })

    it('leads from the input to the selected result, which stays selected', async () => {
      const { el, input, rows, click, key } = await mountList('?q=pet')
      await click(rows()[1]!)
      input().focus()

      await key('ArrowDown')

      expect(document.activeElement).toBe(rows()[1])
      expect(rows()[1]!.getAttribute('aria-current')).toBe('true')
      expect(el.querySelectorAll('a.search-item[aria-current="true"]').length).toBe(1)
    })

    it('moves the focus along the results while none is selected, and stops at the last one', async () => {
      const { rows, key } = await mountList('?q=pet')
      rows()[0]!.focus()

      await key('ArrowDown', rows()[0]!)
      expect(document.activeElement).toBe(rows()[1])
      await key('ArrowUp', rows()[1]!)
      expect(document.activeElement).toBe(rows()[0])

      rows()[rows().length - 1]!.focus()
      await key('ArrowDown', rows()[rows().length - 1]!)
      expect(document.activeElement).toBe(rows()[rows().length - 1])
    })

    it('has one tab stop: the selected result, otherwise the first', async () => {
      const { rows, click } = await mountList('?q=pet')
      expect(rows().map(r => r.tabIndex).filter(i => i === 0).length).toBe(1)
      expect(rows()[0]!.tabIndex).toBe(0)

      await click(rows()[2]!)

      expect(rows().map(r => r.tabIndex)).toEqual(rows().map((_, i) => i === 2 ? 0 : -1))
    })

    it('leaves the arrow keys to the selection once a result is selected, and the focus follows it', async () => {
      const { rows, click, key } = await mountList('?q=pet')
      await click(rows()[1]!)
      rows()[1]!.focus()

      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }))
      await flushPromises()

      expect(rows()[2]!.getAttribute('aria-current')).toBe('true')
      expect(document.activeElement).toBe(rows()[2])
      await key('ArrowUp', rows()[2]!)
      expect(rows()[1]!.getAttribute('aria-current')).toBe('true')
      expect(document.activeElement).toBe(rows()[1])
    })

    it('does not take the focus when the selection moves from somewhere else, but shows the result', async () => {
      const { rows, search } = await mountList('?q=pet')
      document.body.focus()

      await search.step('next')
      await search.select(rows()[1]!.closest('li')!.dataset.searchKey)
      await flushPromises()

      expect(document.activeElement).not.toBe(rows()[1])
      expect(Element.prototype.scrollIntoView).toHaveBeenCalled()
    })
  })

  describe('the position of the list', () => {
    it('scrolls where the list was left when it shows the remembered results', async () => {
      const { el, search } = await mountList('?q=pet')
      const scroller = el.querySelector<HTMLElement>('.search-scroll')!

      search.scrollTop.value = 120
      await flushPromises()

      expect(scroller.scrollTop).toBe(120)
    })

    it('remembers the scroll position of the user', async () => {
      const { el, search } = await mountList('?q=pet')
      const scroller = el.querySelector<HTMLElement>('.search-scroll')!

      scroller.scrollTop = 75
      scroller.dispatchEvent(new Event('scroll'))

      expect(search.scrollTop.value).toBe(75)
    })
  })
  describe('new results', () => {
        const notice = (el: HTMLElement) => el.querySelector<HTMLElement>('.search-notice')
    const show = (el: HTMLElement) => [...el.querySelectorAll('button')].find(b => b.getAttribute('aria-label') === 'Show new results')

    it('has its live region before the first notice, with the number in it and Show beside it', async () => {
      const { el } = await mountList('?q=pet&refresh=20')
      const region = el.querySelector('.search-notice [role="status"]')!
      expect(text(region)).toBe('')
      expect(show(el)).toBeUndefined()

      api.newEventsArrive(2)
      await refreshAll()

      expect(el.querySelector('.search-notice [role="status"]')).toBe(region)
      expect(text(region)).toBe('2 new results')
      expect(region.contains(show(el)!)).toBe(false)
      expect(text(show(el))).toBe('Show')
    })

    it('says 1 new result and 20+ new results', async () => {
      const { el } = await mountList('?q=pet&refresh=20')

      api.newEventsArrive(1)
      await refreshAll()
      expect(text(notice(el))).toContain('1 new result')
      expect(text(notice(el))).not.toContain('1 new results')

      api.newEventsArrive(25)
      await refreshAll()
      expect(text(notice(el))).toContain('20+ new results')
    })

    it('stands between the chips and the list, not inside of the scrolling list', async () => {
      const { el } = await mountList('?q=pet&refresh=20')
      api.newEventsArrive(2)

      await refreshAll()

      const scroller = el.querySelector('.search-scroll')!
      expect(scroller.contains(notice(el))).toBe(false)
      expect(el.querySelector('.search-filters')!.nextElementSibling).toBe(notice(el))
      expect(notice(el)!.nextElementSibling).toBe(scroller)
    })

    it('does not change the list, the chips and the selection', async () => {
      const { el, titles, chips, router } = await mountList('?q=pet&refresh=20')
      const key = [...el.querySelectorAll<HTMLElement>('li[data-search-key]')][1]!.dataset.searchKey!
      await router.replace({ query: { ...router.currentRoute.value.query, selected: key } })
      const before = { titles: titles(), chips: chips().map(c => text(c)) }

      api.newEventsArrive(2)
      await refreshAll()

      expect(titles()).toEqual(before.titles)
      expect(chips().map(c => text(c))).toEqual(before.chips)
      expect(router.currentRoute.value.query.selected).toBe(key)
    })

    it('is shown above "Nothing contains" when the search found nothing', async () => {
      const { el } = await mountList('?q=zzz&refresh=20')
      api.newEventsArrive(1)

      await refreshAll()

      expect(text(el.querySelector('.search-notice'))).toContain('1 new result')
      expect(el.querySelector('.search-scroll .search-state h3')).not.toBeNull()
    })

    it('is shown above a filter without a match', async () => {
      const { el } = await mountList('?q=quarterly&protocol=http&group=recorded&refresh=20')
      api.newEventsArrive(1)

      await refreshAll()

      expect(text(el.querySelector('.search-notice'))).toContain('1 new result')
      expect(text(el.querySelector('.search-state h3'))).toBe('No HTTP result in Recorded')
    })

    it('goes away while the text of the input is not searched', async () => {
      const { el, type } = await mountList('?q=pet&refresh=20')
      api.newEventsArrive(2)
      await refreshAll()
      expect(text(notice(el))).toContain('2 new results')

      await type('pe')

      expect(text(notice(el))).toBe('')
      expect(show(el)).toBeUndefined()
    })

    describe('Show', () => {
      it('searches again from the first page, scrolls to the top and removes the notice', async () => {
        const { el, search } = await mountList('?q=pet&refresh=20')
        const scroller = el.querySelector<HTMLElement>('.search-scroll')!
        scroller.scrollTop = 80
        scroller.dispatchEvent(new Event('scroll'))
        api.newEventsArrive(2)
        await refreshAll()
        vi.mocked(globalThis.fetch).mockClear()

        show(el)!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await flushPromises()

        expect(asked().filter(url => url.includes('limit=6'))).toHaveLength(3)
        expect(search.scrollTop.value).toBe(0)
        expect(scroller.scrollTop).toBe(0)
        expect(text(notice(el))).toBe('')
        expect(show(el)).toBeUndefined()
      })

      it('keeps the selection, also if the result is not in the new list', async () => {
        const { el, router } = await mountList('?q=pet&refresh=20&selected=config%3Aunknown')
        api.newEventsArrive(1)
        await refreshAll()

        show(el)!.click()
        await flushPromises()

        expect(router.currentRoute.value.query.selected).toBe('config:unknown')
      })

      it('puts the focus on the first result', async () => {
        const { el, rows } = await mountList('?q=pet&refresh=20')
        api.newEventsArrive(1)
        await refreshAll()
        show(el)!.focus()

        show(el)!.click()
        await flushPromises()

        expect(document.activeElement).toBe(rows()[0])
      })

      it('puts the focus in the input if there is no result', async () => {
        const { el, input } = await mountList('?q=zzz&refresh=20')
        api.newEventsArrive(1)
        await refreshAll()
        show(el)!.focus()

        show(el)!.click()
        await flushPromises()

        expect(document.activeElement).toBe(input())
      })

      it('does not take the focus away from another place', async () => {
        const { el, chip } = await mountList('?q=pet&refresh=20')
        api.newEventsArrive(1)
        await refreshAll()
        show(el)!.focus()
        const real = vi.mocked(globalThis.fetch).getMockImplementation()!
        const finish: (() => void)[] = []
        vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
          await new Promise<void>(resolve => finish.push(resolve))
          return real(input, init)
        })

        show(el)!.click()
        await flushPromises()
        chip('Recorded').focus()
        finish.forEach(resolve => resolve())
        await flushPromises()

        expect(document.activeElement).toBe(chip('Recorded'))
      })

      it('is there again if the search fails, with Try again', async () => {
        const { el, button } = await mountList('?q=pet&refresh=20')
        api.newEventsArrive(1)
        await refreshAll()
        vi.mocked(globalThis.fetch).mockImplementation(() => Promise.resolve(new Response('{"message":"index closed"}', { status: 500 })))

        show(el)!.click()
        await flushPromises()

        expect(text(el.querySelector('.search-warning'))).toContain('index closed')
        expect(button('Try again')).toBeDefined()
        expect(text(notice(el))).toBe('')
      })
    })

    describe('a selected result that is not in the list', () => {
      it('disables Previous and Next and lets the arrow keys move the focus in the list', async () => {
        const { rows, search, key } = await mountList('?q=pet&selected=config%3Aunknown')

        expect(search.neighbours.value).toEqual({ previous: false, next: false })
        rows()[0]!.focus()
        await key('ArrowDown', rows()[0]!)

        expect(document.activeElement).toBe(rows()[1])
        expect(search.selectedKey.value).toBe('config:unknown')
      })
    })
  })

  describe('Search again', () => {
    const searchAgain = (el: HTMLElement) => el.querySelector<HTMLButtonElement>('button[aria-label="Search again"]')

    it('is a button with a tooltip next to Clear search, there without auto refresh', async () => {
      const { el } = await mountList('?q=pet')

      expect(searchAgain(el)!.title).toBe('Search again')
      expect(searchAgain(el)!.previousElementSibling).toBe(el.querySelector('button[aria-label="Clear search"]'))
      expect(searchAgain(el)!.querySelector('i')!.className).toContain('bi-arrow-clockwise')
    })

    it('is there without results', async () => {
      const { el } = await mountList('?q=zzz')

      expect(searchAgain(el)).not.toBeNull()
    })

    it('is not there for less than 3 characters, an open quote or no text', async () => {
      const { el, type } = await mountList()
      expect(searchAgain(el)).toBeNull()

      await type('pe')
      expect(searchAgain(el)).toBeNull()

      await type('"pet')
      expect(searchAgain(el)).toBeNull()

      await type('pet')
      expect(searchAgain(el)).not.toBeNull()
    })

    it('searches again with the text of the input and keeps the focus', async () => {
      const { el, type } = await mountList('?q=pet')
      await type('pets')
      vi.mocked(globalThis.fetch).mockClear()
      searchAgain(el)!.focus()

      searchAgain(el)!.click()
      await flushPromises()

      expect(asked().every(url => url.includes('q=pets'))).toBe(true)
      expect(asked()).toHaveLength(3)
      expect(document.activeElement).toBe(searchAgain(el))
    })

    it('searches again with the same text, lists the newest event first and keeps the selected result', async () => {
      const { el, router, titles } = await mountList('?q=pet')
      const selected = [...el.querySelectorAll<HTMLElement>('li[data-search-key]')][2]!.dataset.searchKey!
      await router.replace({ query: { q: 'pet', selected } })
      const before = titles()
      const fetchMock = vi.mocked(globalThis.fetch)
      const real = fetchMock.getMockImplementation()!
      fetchMock.mockImplementation(async (input, init) => {
        const response = await real(input, init)
        if (!String(input).includes('group=recorded')) {
          return response
        }
        const body = await response.json()
        const newest = { ...body.results[0], title: 'newest event', fragments: [], params: { ...body.results[0].params, id: 'newest' } }
        return new Response(JSON.stringify({ ...body, results: [newest, ...body.results].slice(0, 6), total: body.total + 1 }), { status: 200, headers: { 'content-type': 'application/json' } })
      })
      fetchMock.mockClear()

      searchAgain(el)!.click()
      await flushPromises()

      expect(before).not.toContain('newest event')
      expect(titles()[0]).toBe('newest event')
      expect(router.currentRoute.value.query).toEqual({ q: 'pet', selected })
      expect(el.querySelectorAll('a.search-item[aria-current="true"]')).toHaveLength(1)
      expect(asked()).toHaveLength(3)
    })
  })
})
