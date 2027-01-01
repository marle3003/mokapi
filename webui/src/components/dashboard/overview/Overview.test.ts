import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { answerBefore, refreshAll, type MockEvent } from '@/test-support/dashboard-api'
import { loadOverviewDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { click, fact, text, tableRows } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the body of a request is shown by SourceView, which pulls in ace
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/overview-dashboard-api')
let Overview: typeof import('./Overview.vue').default

const allServices = ['http', 'kafka', 'ldap', 'mail', 'mqtt', 'websocket']
const httpOnly = ['http']
const fullDate = /^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d$/

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString()
const eventId = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`

// a request of the Petstore that failed, `n` is its id and its age in minutes
function failedRequest(n: number, path: string, failure = { status: '404 Not Found', reason: 'no matching endpoint found' }, method = 'GET') {
  return {
    id: eventId(n),
    traits: { namespace: 'http', type: 'request', name: 'Swagger Petstore', method, path },
    time: ago(n),
    failure,
    data: {
      duration: 4,
      request: { method, url: `http://localhost${path}`, contentType: 'application/json', body: method === 'POST' ? '{"quantity":"two"}' : undefined },
      response: { statusCode: 404, headers: {} },
    },
  } as unknown as MockEvent
}

// a rejected Kafka message, its key and value are only in `binary`
function rejectedMessage(n: number, key: string) {
  const reason = 'invalid message: missing property id'
  return {
    id: eventId(n),
    traits: { namespace: 'kafka', type: 'message', name: 'Kafka World', topic: 'orders' },
    time: ago(n),
    failure: { status: 'Rejected', reason },
    data: { topic: 'orders', offset: -1, key: { binary: btoa(key) }, message: { binary: btoa('{}') }, error: reason },
  } as unknown as MockEvent
}

const petstore = () => [
  failedRequest(1, '/pet'),
  failedRequest(2, '/store/order', { status: '400 Bad Request', reason: 'invalid request body' }, 'POST'),
  failedRequest(3, '/pet'),
]

// Services, counters and jobs of a Mokapi without traffic, the HTTP services have counted `requests` and `errors`.
function stubServices({ requests = 0, errors = 0, services = ['Shop', 'Books'] } = {}) {
  const service = (name: string) => ({ name, type: 'http', metrics: { requests_total: requests, requests_errors_total: errors, request_timestamp: 0 } })
  const answers: Record<string, unknown> = {
    '/api/services': services.map(service),
    '/api/jobs': [],
    '/api/metrics/app': [
      { name: 'app_start_timestamp', value: Math.floor(Date.now() / 1000) - 38 * 60 },
      { name: 'app_memory_usage_bytes', value: 58_100_000 },
    ],
  }
  answerBefore(url => url.pathname in answers
    ? new Response(JSON.stringify(answers[url.pathname]), { headers: { 'content-type': 'application/json' } })
    : undefined)
}

const mounted: VueWrapper[] = []

async function mountOverview(activeServices = allServices, location = '/dashboard') {
  const { wrapper, router } = await api.mountAt(Overview, { appInfo: { activeServices } }, location)
  mounted.push(wrapper)
  const el = wrapper.element
  const heading = () => text(el.querySelector('h2'))
  const table = () => el.querySelector('table')
  const rows = () => [...el.querySelectorAll('tbody tr')]
  const link = (row: Element) => row.querySelector('a')!
  const panel = () => el.querySelector('[aria-label="Problem details"]')
  const tiles = () => [...el.querySelectorAll('nav[aria-label="Protocols"] a')]
  const tile = (label: string) => tiles().find(tile => text(tile.querySelector('.overview-tile-label')) === label)!
  const note = () => text(el.querySelector('.overview-note'))
  const button = (name: string | RegExp) => [...el.querySelectorAll('button')].find(b => typeof name === 'string' ? text(b) === name : name.test(text(b) ?? ''))!
  // the row is selected by a click outside of its link, like a user who aims at the row
  const clickRow = (index: number) => click(rows()[index].querySelector('td:last-child')!)
  const occurrences = () => [...panel()!.querySelectorAll('[role="group"] button')]
  return { wrapper, router, heading, table, rows, link, panel, tiles, tile, note, button, clickRow, occurrences }
}

describe('Overview', () => {
  beforeEach(async () => {
    api = await loadOverviewDashboard()
    Overview = (await import('./Overview.vue')).default
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    vi.restoreAllMocks()
    resetDashboard()
  })

  describe('a rejected message with validation errors', () => {
    const errors = [{ path: '/a', message: 'invalid type' }, { path: '/b', message: 'invalid type' }]
    const message = rejectedMessage(1, 'PAY-1') as unknown as ServiceEvent
    const withErrors = (data: object) => ({ ...message, data: { ...message.data, ...data } }) as unknown as MockEvent
    const box = (panel: Element) => [...panel.querySelector('.problem-why')!.children].map(e => text(e))

    it('shows the first violation in the table, and the box with the number and the table in the panel', async () => {
      api.stubDashboardFetch([withErrors({ validationErrors: errors })])
      const { rows, panel } = await mountOverview(allServices, `/dashboard?event=${eventId(1)}`)

      expect(text(rows()[0])).toContain('/a: invalid type (+1 more)')
      expect(box(panel()!)).toEqual(['Rejected', '2 validation errors'])
      expect(tableRows(panel()!.querySelector('table')!).map(cells => cells[0])).toEqual(['/a', '/b'])
    })

    it('has a table per message id for a WebSocket message', async () => {
      const websocket = withErrors({ validationErrors: { Chat: errors, Typing: errors } })
      websocket.traits = { namespace: 'websocket', type: 'message', name: 'Chat', channel: '/chat' }
      api.stubDashboardFetch([websocket])
      const { panel } = await mountOverview(allServices, `/dashboard?event=${eventId(1)}`)

      expect(box(panel()!)).toEqual(['Rejected', 'Matches none of the 2 messages of /chat'])
      expect([...panel()!.querySelectorAll('table')].map(t => t.getAttribute('aria-label')))
        .toEqual(['Validation errors, Chat', 'Validation errors, Typing'])
    })
  })

  describe('tiles', () => {
    it('has a tile per protocol with its failed events', async () => {
      const { tiles, tile } = await mountOverview()

      expect(tiles().map(t => text(t.querySelector('.overview-tile-label')))).toEqual([
        'HTTP requests', 'Kafka messages', 'MQTT messages', 'WebSocket messages', 'Mails', 'LDAP requests', 'Job runs',
      ])
      expect(text(tile('HTTP requests'))).toContain('4 failed')
      expect(text(tile('Mails'))).toContain('3 failed')
      expect(text(tile('Job runs'))).toContain('2 failed')
      // the runs of the job log, so more runs than failed ones
      expect(text(tile('Job runs').querySelector('.overview-tile-count'))).toBe('14')
    })

    it('shows the full date of the last activity as tooltip', async () => {
      const { tile } = await mountOverview()

      expect(tile('HTTP requests').querySelector('[title]')!.getAttribute('title')).toMatch(fullDate)
    })
  })

  describe('heading', () => {
    it('leads from uptime and from memory to the System view', async () => {
      stubServices()
      const { wrapper, router } = await mountOverview()
      await flushPromises()

      const links = wrapper.findAll('.overview-runtime a')

      expect(links.map(link => link.attributes('href'))).toEqual([router.resolve({ name: 'system' }).href, router.resolve({ name: 'system' }).href])
      expect(links.map(link => link.attributes('aria-label'))).toEqual([
        expect.stringMatching(/^Uptime 38 minutes since \d\d:\d\d:\d\d, open System$/),
        'Memory 55 MB, open System',
      ])
    })

    it('writes the memory like the System view, with 1024 so that both show one number for one heap', async () => {
      stubServices()
      const { wrapper } = await mountOverview()
      await flushPromises()

      expect(text(wrapper.findAll('.overview-runtime dd')[1]!.element)).toBe('55 MB')
    })

    it('keeps the time of the start as tooltip of the uptime', async () => {
      stubServices()
      const { wrapper } = await mountOverview()
      await flushPromises()

      expect(wrapper.get('.overview-runtime [title]').attributes('title')).toMatch(fullDate)
    })
  })

  describe('table', () => {
    it('shows title, status and reason, service, times and last of a row, and links the title to the full view', async () => {
      api.stubDashboardFetch([
        failedRequest(2, '/pet'), failedRequest(9, '/pet'),
        failedRequest(20, '/store', { status: '500 Internal Server Error', reason: '' }, 'POST'),
      ])
      const { heading, table, rows, link } = await mountOverview()

      expect(heading()).toBe('2 problems')
      expect([...table()!.querySelectorAll('th')].map(th => text(th))).toEqual(['What failed and why', 'Service', 'Times', 'Last'])
      const first = rows()[0]
      const cells = [...first.querySelectorAll('td')]
      expect(text(cells[0])).toContain('404 Not Found no matching endpoint found')
      // the name of the link is its title, the status and reason describe it
      expect(text(link(first))).toMatch(/^GET\s*\/pet$/)
      expect(text(first.querySelector(`#${link(first).getAttribute('aria-describedby')}`))).toBe('404 Not Found no matching endpoint found')
      expect(link(first).getAttribute('href')).toBe(`/http/requests/${eventId(2)}`)
      expect(text(cells[1])).toBe('Swagger Petstore')
      expect(text(cells[2])).toBe('2')
      expect(text(cells[3])).toBe('2 min ago')
      expect(cells[3].getAttribute('title')).toMatch(fullDate)
      // an empty reason leaves the status alone
      expect(text(rows()[1].querySelector('.problem-failure'))).toBe('500 Internal Server Error')
    })

    it('marks a 4xx as warning and other failures as error', async () => {
      api.stubDashboardFetch([failedRequest(1, '/a'), failedRequest(2, '/b', { status: 'Script error', reason: 'x' })])
      const { rows } = await mountOverview()

      expect(rows()[0].querySelector('.problem-status')!.classList).toContain('warning')
      expect(rows()[1].querySelector('.problem-status')!.classList).toContain('error')
    })
  })

  describe('panel', () => {
    it('switches between the events of a problem', async () => {
      api.stubDashboardFetch(petstore())
      const { router, rows, panel, occurrences, clickRow } = await mountOverview()
      await clickRow(0)

      expect(text(panel())).toContain('Same problem 2 times')
      expect(occurrences()).toHaveLength(2)
      expect(occurrences()[0].getAttribute('aria-pressed')).toBe('true')

      await click(occurrences()[1])

      expect(router.currentRoute.value.query.event).toBe(eventId(3))
      expect(occurrences()[1].getAttribute('aria-pressed')).toBe('true')
      expect(rows().filter(row => row.getAttribute('aria-selected') === 'true').map(row => text(row.querySelector('a')))).toEqual(['GET/pet'])
    })

    it('shows the key of the selected message when Kafka messages with different keys share a row', async () => {
      api.stubDashboardFetch([rejectedMessage(1, 'order-1'), rejectedMessage(2, 'order-2')])
      const { rows, panel, occurrences, clickRow } = await mountOverview()
      expect(rows()).toHaveLength(1)

      await clickRow(0)

      expect(text(panel()!.querySelector('h3'))).toMatch(/^Kafka\s*orders$/)
      expect(fact(panel()!, 'Key')!.textContent).toBe('order-1')

      await click(occurrences()[1])

      expect(fact(panel()!, 'Key')!.textContent).toBe('order-2')
    })

    it('opens the panel of a rejected mail with its reason and without a full view', async () => {
      const { rows, link, panel, button } = await mountOverview()
      await click(button(/^Show all \d+ problems$/))
      const mail = rows().find(row => text(row)!.includes('Mail rejected by rule spam'))!

      // the title leads to the overview with the event, which a new tab can open too
      expect(link(mail).getAttribute('href')).toMatch(/^\/dashboard\?event=/)
      await click(link(mail))

      expect(text(panel()!.querySelector('.problem-why'))).toContain('Mail rejected by rule spam')
      expect([...panel()!.querySelectorAll('a')].map(a => text(a))).not.toContain('Full details')
    })

    it('says that an event that is not kept is not found', async () => {
      api.stubDashboardFetch(petstore())
      const { panel } = await mountOverview(allServices, '/dashboard?event=gone')

      expect(text(panel())).toContain('Event not found')
    })
  })

  describe('states', () => {
    it('says that there are no problems', async () => {
      api.stubDashboardFetch([])
      stubServices({ requests: 5 })
      const { heading, note, table, tile } = await mountOverview(httpOnly)

      expect(heading()).toBe('No problems')
      expect(note()).toContain('Failed requests, invalid messages and job errors show up here with their reason.')
      expect(note()).not.toContain('Older errors are no longer kept.')
      expect(table()).toBeNull()
      expect(text(tile('HTTP requests'))).toContain('10')
    })

    it('says that older errors are no longer kept', async () => {
      api.stubDashboardFetch([])
      stubServices({ requests: 5, errors: 2 })
      const { heading, note } = await mountOverview(httpOnly)

      expect(heading()).toBe('No problems')
      expect(note()).toContain('Older errors are no longer kept.')
    })

    it('waits for traffic', async () => {
      api.stubDashboardFetch([])
      stubServices()
      const { heading, note, tile } = await mountOverview(httpOnly)

      expect(heading()).toBe('Waiting for traffic')
      expect(note()).toBe('2 services are ready. Requests, messages and jobs show up here as soon as they arrive.')
      expect(text(tile('HTTP requests'))).toContain('0')
      expect(text(tile('HTTP requests'))).toContain('no activity')
    })

    it('says how to start when there is no service', async () => {
      api.stubDashboardFetch([])
      stubServices({ services: [] })
      const { wrapper, router, heading, tiles } = await mountOverview([])

      expect(heading()).toBe('No service available')
      expect(text(wrapper.element.querySelector('pre'))).toBe('mokapi ./petstore.yaml')
      expect(tiles()).toHaveLength(0)

      const configs = [...wrapper.element.querySelectorAll('a')].find(a => text(a) === 'Configs')!
      await click(configs)

      expect(router.currentRoute.value.name).toBe('configs')
    })

    it('claims nothing before the events are there', async () => {
      api.stubDashboardFetch([])
      let answer = () => {}
      const answered = new Promise<void>(resolve => { answer = resolve })
      const stubbed = globalThis.fetch
      vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        if (new URL(String(input), 'http://localhost').pathname === '/api/events') {
          await answered
        }
        return stubbed(input, init)
      }))
      const { wrapper, heading, tiles } = await mountOverview(httpOnly)

      expect(text(wrapper.element.querySelector('[role="status"]'))).toBe('Loading...')
      expect(heading()).toBeUndefined()
      expect(tiles()).toHaveLength(0)

      answer()
      await flushPromises()

      expect(heading()).toBe('No problems')
    })

    it('says when the problems could not be loaded', async () => {
      answerBefore(url => url.pathname === '/api/events' ? new Response('broken', { status: 500 }) : undefined)
      const { wrapper, heading } = await mountOverview(httpOnly)

      expect(text(wrapper.element)).toContain('The problems could not be loaded.')
      expect(heading()).toBeUndefined()
    })

    // the counters are missing, but what failed is known: it must not be hidden
    it.each([
      ['services', '/api/services', httpOnly],
      ['metrics', '/api/metrics/app', httpOnly],
      ['metrics', '/api/metrics/websocket', ['http', 'websocket']],
    ])('shows the problems when the %s could not be loaded (%s)', async (name, path, activeServices) => {
      api.stubDashboardFetch(petstore())
      answerBefore(url => url.pathname === path ? new Response('broken', { status: 500 }) : undefined)
      const { wrapper, heading, rows, clickRow, panel, tiles } = await mountOverview(activeServices)

      expect(text(wrapper.element.querySelector('[role="alert"]'))).toBe(`The ${name} could not be loaded. Reload the page to try again.`)
      expect(heading()).toBe('2 problems')
      expect(rows()).toHaveLength(2)
      // without the counters a tile would claim 0 requests
      expect(tiles()).toHaveLength(0)

      await clickRow(0)
      expect(panel()).not.toBeNull()
    })

    it('opens the problem of a link when the metrics could not be loaded, and has the tiles after the next reload', async () => {
      api.stubDashboardFetch(petstore())
      let broken = true
      answerBefore(url => broken && url.pathname === '/api/metrics/app' ? new Response('broken', { status: 500 }) : undefined)
      const { wrapper, panel, table, tiles } = await mountOverview(httpOnly, `/dashboard?refresh=1&event=${eventId(2)}`)
      const alert = () => wrapper.element.querySelector('[role="alert"]')
      expect(text(panel()!)).toContain('invalid request body')
      expect(wrapper.element.querySelector('.overview-runtime')).toBeNull()

      await refreshAll()
      expect(alert()).not.toBeNull()
      expect(table()).not.toBeNull()

      broken = false
      await refreshAll()
      expect(alert()).toBeNull()
      expect(tiles()).not.toHaveLength(0)
      expect(text(panel()!)).toContain('invalid request body')
    })

    it('says when the metrics could not be loaded and recovers with the next reload', async () => {
      api.stubDashboardFetch([])
      stubServices({ requests: 3 })
      let broken = true
      answerBefore(url => broken && url.pathname === '/api/metrics/app' ? new Response('broken', { status: 500 }) : undefined)
      const { wrapper, heading, tiles } = await mountOverview(httpOnly, '/dashboard?refresh=1')

      expect(text(wrapper.element.querySelector('[role="alert"]'))).toBe('The metrics could not be loaded. Reload the page to try again.')
      expect(tiles()).toHaveLength(0)

      broken = false
      await refreshAll()

      expect(heading()).toBe('No problems')
      expect(wrapper.element.querySelector('[role="alert"]')).toBeNull()
    })
  })
})
