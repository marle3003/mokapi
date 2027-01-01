import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { addFilterMenu, click, tableRows, text } from '@/test-support/dom-queries'
import { defineComponent, h, ref, type Component } from 'vue'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the dashboard tab in which the user is
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))
// the detail panel of a selected row needs source view and ace for its Event Handlers
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
// the body of the response in the panel is shown by SourceView, which pulls in ace
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/http-dashboard-api')
let Requests: typeof import('./Requests.vue').default

const saveFilter = (serviceName: string, filter: object) =>
  localStorage.setItem(`http-requests-filter-${serviceName}`, JSON.stringify(filter))

// answers of /api/services, everything else stays the mock data
function answer(handler: (url: URL) => Promise<Response> | undefined) {
  const mock = fetch
  vi.stubGlobal('fetch', vi.fn((input: RequestInfo | URL) =>
    handler(new URL(String(input), 'http://localhost')) ?? mock(input)))
}
const reply = (body: unknown, status = 200) => Promise.resolve(new Response(JSON.stringify(body),
  { status, headers: { 'content-type': 'application/json' } }))

// POST of the long path of the Petstore mock: its newest request got the override, the older one
// didn't because a handler started a stream (e2e/mocks/http.ts, `overrideEvents`)
const overriddenPath = '/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'

async function mountRequests() {
  const { wrapper } = await api.mountAt(Requests, { serviceName: 'Swagger Petstore', path: overriddenPath, method: 'POST' }, '/http/services/Swagger Petstore')
  return [...wrapper.element.querySelectorAll('table[data-testid="requests"] tbody tr')]
}

describe('Requests', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    Requests = (await import('./Requests.vue')).default
  })

  afterEach(resetDashboard)

  it('marks the request an override changed with an override label', async () => {
    const [overridden] = await mountRequests()

    expect(overridden!.querySelector('.request-flag')?.textContent).toBe('override')
  })

  it('shows no override label when the override was not applied', async () => {
    const rows = await mountRequests()
    const skipped = rows[1]

    expect(rows).toHaveLength(2)
    expect(skipped).toBeDefined()
    expect([...skipped!.querySelectorAll('.request-flag')].map(f => f.textContent)).not.toContain('override')
  })
})

describe('Requests log', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    // jsdom has no layout, stepping to a row scrolls it into view
    Element.prototype.scrollIntoView = vi.fn()
    Requests = (await import('./Requests.vue')).default
  })

  // a log with a selected request listens to the keys of the window until it is unmounted
  const mountedLogs: VueWrapper[] = []

  afterEach(() => {
    mountedLogs.splice(0).forEach(wrapper => wrapper.unmount())
    resetDashboard()
  })

  // the Books API of the mock: one request failed, POST /books with an invalid parameter
  const invalid = 'dd000007-0000-4000-8000-000000000007'
  const scriptError = 'a5348a42-b69d-409f-8698-044d2ba845a3'
  const booksId = (n: number) => `dd0000${String(n).padStart(2, '0')}-0000-4000-8000-0000000000${String(n).padStart(2, '0')}`

  async function mountLog(serviceName = 'Books API', query = '') {
    const { wrapper, router } = await api.mountAt(Requests, { serviceName }, `/http/log/x${query}`)
    mountedLogs.push(wrapper)
    return { wrapper, router }
  }
  type Log = Awaited<ReturnType<typeof mountLog>>['wrapper']

  const table = (log: Log) => log.get('table[data-testid="requests"]').element as HTMLTableElement
  const headers = (log: Log) => [...table(log).querySelectorAll('thead th')].map(th => text(th))
  const rows = (log: Log) => [...table(log).querySelectorAll('tbody tr')]
  const row = (log: Log, id: string) => rows(log).find(tr => tr.querySelector(`a[href$="/requests/${id}"]`))!
  const button = (log: Log, name: string) => log.findAll('button').find(b => b.text().replace(/\s+/g, ' ') === name)!
  const onlyFailed = (log: Log) => log.findAll('button').find(b => b.text().startsWith('Only failed'))!

  it('lists time, request, status and duration of one API', async () => {
    const { wrapper, router } = await mountLog()

    expect(headers(wrapper)).toEqual(['Time', 'Request', 'Status', 'Duration'])
    const [time, , status, duration] = tableRows(table(wrapper))[0]!
    expect(time).toMatch(/^02-14 \d\d:\d\d:\d\d$/)
    const link = rows(wrapper)[0]!.querySelector('a')!
    expect([...link.children].map(e => text(e))).toEqual(['GET', '/books'])
    expect([status, duration]).toEqual(['200 OK', '25 ms'])
    // the full view of the request, which a click on the link doesn't follow but a new tab does
    expect(link.getAttribute('href')).toBe(router.resolve({ name: 'httpRequest', params: { id: booksId(12) } }).href)
  })

  it('has the API as well in the log of all APIs', async () => {
    const { wrapper } = await mountLog('')

    expect(headers(wrapper)).toEqual(['Time', 'Request', 'API', 'Status', 'Duration'])
    expect(tableRows(table(wrapper)).map(cells => cells[2])).toContain('Books API')
  })

  it('keeps Recent Requests as the name of the table and region', async () => {
    const { wrapper } = await mountLog()

    const heading = wrapper.get('h2')
    expect(heading.text()).toBe('Recent Requests')
    expect(heading.classes()).toContain('visually-hidden')
    expect(table(wrapper).getAttribute('aria-labelledby')).toBe(heading.attributes('id'))
    expect(wrapper.get('section.log-list').attributes('aria-labelledby')).toBe(heading.attributes('id'))
  })

  it('shows why a request failed below its path, described to screen readers', async () => {
    const { wrapper } = await mountLog()

    const failed = row(wrapper, invalid)
    const reason = failed.querySelector('.request-reason')!
    expect(text(reason)).toBe('/year: invalid type, expected integer but got string (+1 more)')
    expect(reason.classList).toContain('error')
    expect(failed.querySelector('a')!.getAttribute('aria-describedby')).toBe(reason.id)
    expect(failed.querySelector('.request-status span')!.classList).toContain('error')
  })

  it('colors a 4xx that is no failure, without a reason', async () => {
    const { wrapper } = await mountLog()

    const notFound = row(wrapper, 'dd000002-0000-4000-8000-000000000002')
    expect(notFound.querySelector('.request-reason')).toBeNull()
    expect(notFound.querySelector('.request-status span')!.classList).toContain('warning')
    expect(row(wrapper, 'dd000001-0000-4000-8000-000000000001').querySelector('.request-status span')!.className).toBe('')
  })

  it('shows a script error in the row, also with a successful status', async () => {
    api.stubDashboardFetch(api.events.map(e => e.id === scriptError
      ? { ...e, data: { ...e.data as object, response: { statusCode: 200, size: 2, headers: {} } } }
      : e) as typeof api.events)
    const { wrapper } = await mountLog('Swagger Petstore')

    const failed = row(wrapper, scriptError)
    expect(text(failed.querySelector('.request-reason')!)).toBe('Script error: An example script error message')
    expect(text(failed.querySelector('.request-status')!)).toBe('200 OK')
    expect(failed.querySelector('.request-status span')!.className).toBe('')
  })

  it('shows the full URL as tooltip and the query apart from the path', async () => {
    const { wrapper } = await mountLog('Swagger Petstore')

    const link = [...table(wrapper).querySelectorAll('a')].find(a => a.querySelector('.request-query'))!
    expect(link.title).toMatch(/^http:\/\//)
    expect(link.title.endsWith(text(link.querySelector('.request-query')!)!)).toBe(true)
  })

  it('does not show the webhook calls of the API', async () => {
    const { wrapper } = await mountLog('Swagger Petstore')

    // the webhook calls of the Petstore go to 127.0.0.1:18081 and :18082 (e2e/mocks/http.ts), the row shows only the path
    const urls = [...table(wrapper).querySelectorAll('a')].map(a => a.title)
    expect(urls.length).toBeGreaterThan(0)
    expect(urls.filter(url => /:1808[12]\//.test(url))).toEqual([])
  })

  it('shows open instead of a duration for a feed that is still open, in the list and in the panel', async () => {
    const openFeed = 'ff000004-0000-4000-8000-000000000004'
    const { wrapper } = await mountLog('Chat API', `?request=${openFeed}`)

    expect(text(row(wrapper, openFeed).querySelector('.log-duration'))).toBe('open')
    expect(text(row(wrapper, 'ff000001-0000-4000-8000-000000000001').querySelector('.log-duration'))).toBe('305 ms')
    expect(text(wrapper.get('[aria-label="Request details"] .request-facts').element)).toContain('open')
  })

  describe('stream label', () => {
    // the label of each row of the log, in the order of the rows
    const flagsOf = (log: Log) => rows(log).map(tr => [...tr.querySelectorAll('.request-flag')].map(flag => text(flag)))

    it('marks every stream of the Chat API', async () => {
      const { wrapper } = await mountLog('Chat API')

      expect(flagsOf(wrapper)).toEqual([['stream'], ['stream'], ['stream'], ['stream']])
    })

    it('marks the streams of the log of an endpoint', async () => {
      const { wrapper } = await api.mountAt(Requests, { serviceName: 'Chat API', path: '/chat', method: 'GET' }, '/http/log/x')
      mountedLogs.push(wrapper)

      expect(flagsOf(wrapper)).toEqual([['stream']])
    })

    it('marks the streams of the Chat API in the log of all APIs', async () => {
      localStorage.setItem('http-requests-filter', JSON.stringify({ service: { checkbox: true, state: 'Single', value: ['Chat API'] } }))

      const { wrapper } = await api.mountAt(Requests, {}, '/http/log/x')
      mountedLogs.push(wrapper)

      expect(flagsOf(wrapper)).toEqual([['stream'], ['stream'], ['stream'], ['stream']])
    })

    it('marks no request that is not a stream', async () => {
      const { wrapper } = await mountLog('Books API')

      expect(rows(wrapper).length).toBeGreaterThan(0)
      expect(flagsOf(wrapper).flat()).not.toContain('stream')
    })
  })

  describe('selection', () => {
    const pageSize10 = () => localStorage.setItem('page_size', '10')
    const keydown = (key: string) => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
      return flushPromises()
    }
    const selectedIds = (log: Log) => rows(log).filter(tr => tr.getAttribute('aria-selected') === 'true').map(tr => tr.getAttribute('data-event-id'))

    it('stops at the last row of the page with ArrowDown', async () => {
      pageSize10()
      const { wrapper, router } = await mountLog('Books API', `?request=${booksId(4)}`)
      expect(rows(wrapper)).toHaveLength(10)

      await keydown('ArrowDown')
      expect(router.currentRoute.value.query.request).toBe(booksId(3))

      await keydown('ArrowDown')
      expect(router.currentRoute.value.query.request).toBe(booksId(3))
      expect(selectedIds(wrapper)).toEqual([booksId(3)])
    })

    it('keeps the open panel on an arrow key while the rows are not loaded yet', async () => {
      const mock = fetch
      let releaseRows!: () => void
      const rowsHeld = new Promise<void>(resolve => { releaseRows = resolve })
      // the list answers only after the key press, the panel loads its request on its own
      answer(url => url.pathname === '/api/events' ? rowsHeld.then(() => mock(url.pathname + url.search)) : undefined)
      const { wrapper, router } = await mountLog('Books API', `?request=${booksId(11)}`)
      await vi.waitFor(() => expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(true))
      expect(wrapper.findAll('tbody tr')).toHaveLength(0)

      await keydown('ArrowDown')

      expect(router.currentRoute.value.fullPath).toBe(`/http/log/x?request=${booksId(11)}`)
      expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(true)

      releaseRows()
      await vi.waitFor(() => expect(rows(wrapper)).toHaveLength(12))
      expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(true)
    })

    it('opens a request of another page in the panel without a highlighted row', async () => {
      pageSize10()
      const { wrapper } = await mountLog('Books API', `?request=${booksId(1)}`)

      expect(rows(wrapper)).toHaveLength(10)
      expect(text(wrapper.get('[aria-label="Request details"] h3').element)).toContain('http://127.0.0.1:18080/users')
      expect(selectedIds(wrapper)).toEqual([])
    })
  })

  describe('Pause', () => {
    const buttonNames = (log: Log) => log.findAll('button').map(b => b.text())

    it('is offered with ?refresh only, and then shows Paused', async () => {
      const without = (await mountLog()).wrapper
      expect(without.text()).not.toContain('Paused')
      expect(buttonNames(without)).not.toContain('Pause')

      const refreshing = (await mountLog('Books API', '?refresh=5')).wrapper
      expect(buttonNames(refreshing)).toContain('Pause')
      expect(refreshing.text()).not.toContain('Paused')
      await button(refreshing, 'Pause').trigger('click')
      expect(refreshing.text()).toContain('Paused')
    })
  })

  describe('Add filter', () => {
    it('offers the API name only in the log of all APIs', async () => {
      const one = await addFilterMenu((await mountLog()).wrapper)
      // the log of all APIs has no service name at all
      const { wrapper: allLogs } = await api.mountAt(Requests, {}, '/http/log/x')
      mountedLogs.push(allLogs)
      const all = await addFilterMenu(allLogs)

      expect(one).toContain('Method')
      expect(one).not.toContain('API Name')
      expect(all).toContain('API Name')
    })
  })

  it('opens the panel with Newer and Older for a selected row', async () => {
    const { wrapper, router } = await mountLog('Books API', `?request=${invalid}`)

    const panel = wrapper.get('[aria-label="Request details"]')
    await panel.findAll('button').find(b => b.text() === 'Older')!.trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBe('dd000006-0000-4000-8000-000000000006'))
  })

  it('keeps the picked tab after the panel was closed', async () => {
    const { wrapper, router } = await mountLog('Books API', `?request=${invalid}`)
    await wrapper.findAll('[role="tab"]').find(t => t.text() === 'Headers')!.trigger('click')
    await flushPromises()
    // the picked tab is not part of the address
    expect(router.currentRoute.value.fullPath).toBe(`/http/log/x?request=${invalid}`)
    await wrapper.get('.btn-close').trigger('click')
    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBeUndefined())

    await rows(wrapper)[0]!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await vi.waitFor(() => expect(wrapper.find('[role="tab"][aria-selected="true"]').text()).toBe('Headers'))
  })

  describe('Only failed', () => {
    it('shows how many requests failed and leaves only them', async () => {
      const { wrapper } = await mountLog()

      expect(onlyFailed(wrapper).text().replace(/\s+/g, ' ')).toBe('Only failed 1')
      expect(onlyFailed(wrapper).attributes('aria-pressed')).toBe('false')
      await onlyFailed(wrapper).trigger('click')
      await flushPromises()

      expect(onlyFailed(wrapper).attributes('aria-pressed')).toBe('true')
      // the one that is left is the request that failed, with its reason
      expect(text(row(wrapper, invalid)?.querySelector('.request-reason'))).toBe('/year: invalid type, expected integer but got string (+1 more)')
      expect(rows(wrapper)).toHaveLength(1)
      expect(onlyFailed(wrapper).text().replace(/\s+/g, ' ')).toBe('Only failed 1')
    })
  })

  describe('states', () => {
    it('says that the requests are loading, not that there are none', async () => {
      answer(url => url.pathname === '/api/events' ? new Promise(() => {}) : undefined)
      const { wrapper } = await mountLog()

      expect(wrapper.get('[role="status"]').text()).toBe('Loading requests...')
      expect(wrapper.find('table').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('No requests yet')
    })

    it('says why the requests could not be loaded and tries again', async () => {
      let fails = true
      answer(url => url.pathname === '/api/events' && fails ? reply('boom', 500) : undefined)
      const { wrapper } = await mountLog()

      const alert = wrapper.get('[role="alert"]')
      expect(alert.text()).toContain('Requests could not be loaded')
      expect(alert.text()).toContain('boom')

      fails = false
      await button(wrapper, 'Try again').trigger('click')
      await flushPromises()

      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(rows(wrapper)).toHaveLength(12)
    })

    const emptyApi = () => answer(url => {
      switch (url.pathname) {
        case '/api/services/http/Books%20API':
          return reply({ name: 'Books API', servers: [{ url: 'http://localhost:18080' }] })
        case '/api/services/http/Books%20API/operations':
          return reply([{ path: '/books', method: 'get', parameters: [] }])
        case '/api/events':
          return reply({ items: [], page: 1, size: 25, total: 0 })
      }
      return undefined
    })

    it('says what fills an empty log and shows a command for it', async () => {
      emptyApi()
      const { wrapper } = await mountLog()

      expect(wrapper.text()).toContain('No requests yet')
      expect(wrapper.text()).toContain('A request to Books API shows up here as soon as it arrives, for example:')
      await vi.waitFor(() => expect(wrapper.find('pre').text()).toBe('curl http://localhost:18080/books'))
    })

    it('says that a request shows up, without a command, if there is none to run', async () => {
      answer(url => url.pathname === '/api/events' ? reply({ items: [], page: 1, size: 25, total: 0 }) : undefined)
      const { wrapper } = await mountLog('')

      expect(wrapper.text()).toContain('A request to a mocked API shows up here as soon as it arrives.')
      expect(wrapper.find('pre').exists()).toBe(false)
    })

    it('offers all requests if none failed', async () => {
      saveFilter('Chat API', { failed: true })
      const { wrapper } = await mountLog('Chat API')

      expect(wrapper.text()).toContain('Nothing failed')
      await button(wrapper, 'Show all requests').trigger('click')
      await flushPromises()

      // all requests of the Chat API that are none of a stream
      expect(rows(wrapper)).toHaveLength(4)
      expect(onlyFailed(wrapper).attributes('aria-pressed')).toBe('false')
    })

    it('offers to clear a filter without a match, Only failed too', async () => {
      saveFilter('Books API', { failed: true, url: { checkbox: true, value: '/nothing' } })
      // the fetch stub doesn't filter by URL
      answer(url => url.searchParams.has('http[url]') ? reply({ items: [], page: 1, size: 25, total: 0 }) : undefined)
      const { wrapper } = await mountLog()

      expect(wrapper.text()).toContain('No request matches the filter')
      await button(wrapper, 'Clear filter').trigger('click')
      await flushPromises()

      expect(rows(wrapper)).toHaveLength(12)
      expect(onlyFailed(wrapper).attributes('aria-pressed')).toBe('false')
    })
  })
})

// The log of a path in the frame of a service (see `LogRole`): on the left it is filtered by the path and owns the selection, in the
// path view on the right it only opens a request.
describe('Requests in the frame of a service', () => {
  const mountedBoth: VueWrapper[] = []
  let Role: Component
  // the right side of the service, where the panel of the log on the left is shown
  let place: HTMLElement

  beforeEach(async () => {
    place = document.createElement('div')
    place.id = 'detail-panel-slot'
    document.body.append(place)
    api = await loadHttpDashboard()
    Element.prototype.scrollIntoView = vi.fn()
    Requests = (await import('./Requests.vue')).default
    const { provideLogRole } = await import('@/composables/log-role')
    Role = defineComponent({
      props: { role: String, serviceName: String, path: String, method: String },
      setup(props) {
        provideLogRole(props.role as 'owner' | 'opener')
        return () => h(Requests, { serviceName: props.serviceName, path: props.path, method: props.method })
      },
    })
  })

  afterEach(() => {
    mountedBoth.splice(0).forEach(wrapper => wrapper.unmount())
    resetDashboard()
    place.remove()
  })

  async function mountAs(role: 'owner' | 'opener', props: Record<string, unknown>, query = '') {
    return api.mountAt(Role, { role, serviceName: 'Books API', ...props }, `/http/services/Books%20API/paths/books${query}`)
  }

  it('shows the path and the method that filter the log on the left as a chip', async () => {
    const { wrapper } = await mountAs('owner', { path: '/books', method: 'POST' })

    expect(wrapper.get('.entry-chip').text()).toBe('Path: POST /books')
  })

  it('names the path without a method, if the view shows none', async () => {
    const { wrapper } = await mountAs('owner', { path: '/books' })

    expect(wrapper.get('.entry-chip').text()).toBe('Path: /books')
  })

  it('shows no chip for the log of the whole service, nor for the log in the path view', async () => {
    expect((await mountAs('owner', {})).wrapper.find('.entry-chip').exists()).toBe(false)
    expect((await mountAs('opener', { path: '/books', method: 'GET' })).wrapper.find('.entry-chip').exists()).toBe(false)
  })

  it('removes the chip with the log of the service, where the request stays', async () => {
    const { wrapper, router } = await mountAs('owner', { path: '/books', method: 'GET' }, '?request=dd000001-0000-4000-8000-000000000001')

    await wrapper.get('.entry-chip button').trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe('/http/services/Books%20API?request=dd000001-0000-4000-8000-000000000001#tab-requests'))
  })

  it('has Open as tab as an icon beside Pause on the left only', async () => {
    const owner = (await mountAs('owner', {}, '?refresh=5')).wrapper
    const opener = (await mountAs('opener', { path: '/books', method: 'GET' }, '?refresh=5')).wrapper

    const link = owner.get('a[aria-label="Open as tab"]')
    expect(link.attributes('href')).toBe('/http/log/Books%20API?refresh=5')
    expect(opener.find('a[aria-label="Open as tab"]').exists()).toBe(false)
  })

  it('opens the request in the frame without a panel of its own when a row of the log in the path view is clicked', async () => {
    const { wrapper, router } = await mountAs('opener', { path: '/books', method: 'GET' })

    await wrapper.get('tbody tr').trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBeDefined())
    expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(false)
    expect(wrapper.find('[aria-selected="true"]').exists()).toBe(false)
  })

  // The log of the path on the right and, once a request is open, the log on the left, as the frame mounts them: the first stays mounted
  // behind the request. `logs()` has the log of the entry (`opener`) and the log on the left (`owner`, there from the first click on).
  async function mountBoth(query = '') {
    const logOf = (role: 'owner' | 'opener') => h('div', { class: role, key: role }, h(Role, { role, serviceName: 'Books API', path: '/books', method: 'POST' }))
    // after the reset of the modules: the router of the adapter is the one that provides the route
    const { useRoute } = await import('vue-router')
    const Both = defineComponent({
      setup() {
        const route = useRoute()
        return () => [route.query.request ? logOf('owner') : null, logOf('opener')]
      },
    })
    const { wrapper, router } = await api.mountAt(Both, {}, `/http/services/Books%20API/paths/books/post${query}`, true)
    mountedBoth.push(wrapper)
    const root = wrapper.element as Element
    const logs = () => ({
      owner: root.querySelector<HTMLElement>('.owner'),
      opener: root.querySelector<HTMLElement>('.opener')!,
    })
    return { router, logs }
  }

  const rowsOf = (log: HTMLElement | null) => [...log!.querySelectorAll('tbody tr')]
  const buttonOf = (log: HTMLElement | null, label: RegExp) => [...log!.querySelectorAll('button')].find(b => label.test(text(b)!))
  const onlyFailedOf = (log: HTMLElement | null) => buttonOf(log, /^Only failed/)!
  const isPaused = (log: HTMLElement | null) => text(log!.querySelector('.log-pause .badge')) === 'Paused'

  it('shows the filter that was set on the left in the log of the path when the request is closed: Only failed on and off', async () => {
    const { router, logs } = await mountBoth()
    expect(rowsOf(logs().opener)).toHaveLength(3)
    await click(rowsOf(logs().opener)[0])
    expect(router.currentRoute.value.query.request).toBe('dd000011-0000-4000-8000-000000000011')
    await vi.waitFor(() => expect(place.querySelector('[aria-label="Request details"]')).not.toBeNull())

    await click(onlyFailedOf(logs().owner))
    expect(rowsOf(logs().owner)).toHaveLength(1)
    router.back()
    await flushPromises()

    expect(onlyFailedOf(logs().opener).getAttribute('aria-pressed')).toBe('true')
    expect(rowsOf(logs().opener)).toHaveLength(1)
    await click(rowsOf(logs().opener)[0])
    await click(onlyFailedOf(logs().owner))
    expect(rowsOf(logs().owner)).toHaveLength(3)
    router.back()
    await flushPromises()

    expect(onlyFailedOf(logs().opener).getAttribute('aria-pressed')).toBe('false')
    expect(rowsOf(logs().opener)).toHaveLength(3)
  })

  it('pauses only the log it belongs to: Pause is on the left, and runs again there after a click in the log of the path', async () => {
    const { logs } = await mountBoth('?refresh=5')
    await click(buttonOf(logs().opener, /^Pause$/))
    expect(isPaused(logs().opener)).toBe(true)

    await click(rowsOf(logs().opener)[0])

    expect(buttonOf(logs().owner, /^Pause$/)).toBeDefined()
    expect(isPaused(logs().owner)).toBe(false)
    await click(buttonOf(logs().owner, /^Pause$/))
    expect(isPaused(logs().owner)).toBe(true)
  })

  it('keeps the path and the request when a filter has no match, and Clear filter clears the filter only', async () => {
    const getRequest = 'dd000008-0000-4000-8000-000000000008'
    saveFilter('Books API-/books-GET', { response: { statusCode: { checkbox: true, value: '418' } } })
    // the fetch stub doesn't filter by status code
    answer(url => url.searchParams.has('http[statusCode]') ? reply({ items: [], page: 1, size: 25, total: 0 }) : undefined)
    const { wrapper, router } = await mountAs('owner', { path: '/books', method: 'GET' }, `?request=${getRequest}`)
    const filterChips = () => wrapper.element.querySelectorAll('ul[aria-label="Active filters"] li')
    const rows = () => [...wrapper.element.querySelectorAll('tbody tr')]

    expect(wrapper.text()).toContain('No request matches the filter')
    expect(filterChips()).toHaveLength(1)
    expect(wrapper.get('.entry-chip').text()).toBe('Path: GET /books')
    await vi.waitFor(() => expect(place.querySelector('[aria-label="Request details"]')).not.toBeNull())

    const clear = wrapper.findAll('button').find(b => b.text() === 'Clear filter')!
    await clear.trigger('click')
    await flushPromises()

    expect(filterChips()).toHaveLength(0)
    expect(wrapper.get('.entry-chip').text()).toBe('Path: GET /books')
    expect(rows()).toHaveLength(6)
    expect(rows().filter(tr => tr.getAttribute('aria-selected') === 'true').map(tr => tr.getAttribute('data-event-id'))).toEqual([getRequest])
    expect(router.currentRoute.value.fullPath).toBe(`/http/services/Books%20API/paths/books?request=${getRequest}`)
  })

  describe('the panel of the log on the left', () => {
    const back = () => vi.waitFor(() => {
      const button = place.querySelector('.log-detail-back')
      expect(button).not.toBeNull()
      return button!
    })

    it('leads back to the path of the entry, whatever the room is', async () => {
      await mountAs('owner', { path: '/books', method: 'GET' }, '?request=dd000001-0000-4000-8000-000000000001')

      const button = await back()

      expect(button.textContent?.trim()).toBe('/books')
      expect(button.classList).not.toContain('narrow-only')
    })

    it('leads back to the log in a log tab, where there is room for one side only', async () => {
      await mountAs('owner', {}, '?request=dd000001-0000-4000-8000-000000000001')

      const button = await back()

      expect(button.textContent?.trim()).toBe('Requests')
      expect(button.classList).toContain('narrow-only')
    })
  })
})
