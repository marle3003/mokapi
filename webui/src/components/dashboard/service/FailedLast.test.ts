import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { loadHttpDashboard, loadJobDashboard, loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let http: typeof import('@/test-support/http-dashboard-api')
let FailedLast: typeof import('./FailedLast.vue').default

// the failed request of the Swagger Petstore in the mock, and the failed calls of its webhooks
const scriptError = 'a5348a42-b69d-409f-8698-044d2ba845a3'

async function mountFailedLast(type: ServiceType = 'http', serviceName = 'Swagger Petstore', mountAt = http.mountAt) {
  const { wrapper, router } = await mountAt(FailedLast, { type, serviceName }, `/${type}/services/${serviceName}`)
  await flushPromises()
  return { wrapper, router }
}

const rows = (wrapper: Awaited<ReturnType<typeof mountFailedLast>>['wrapper']) => wrapper.findAll('ul li')

describe('FailedLast', () => {
  beforeEach(async () => {
    http = await loadHttpDashboard()
    FailedLast = (await import('./FailedLast.vue')).default
  })

  afterEach(resetDashboard)

  it('is a region named Failed last', async () => {
    const { wrapper } = await mountFailedLast()

    const heading = wrapper.get('h2')
    expect(heading.text()).toBe('Failed last')
    expect(wrapper.get('section').attributes('aria-labelledby')).toBe(heading.attributes('id'))
  })

  describe('with failures', () => {
    it('shows each failed request with its method, its path, the reason and the status', async () => {
      const { wrapper } = await mountFailedLast()

      expect(rows(wrapper)).toHaveLength(1)
      const row = rows(wrapper)[0]
      expect(text(row.get('.badge').element)).toBe('GET')
      expect(text(row.get('a').element)).toBe('GET /pet/findByStatus')
      expect(text(row.get('.failed-reason').element)).toBe('An example script error message')
      expect(text(row.get('.failed-status').element)).toBe('Script error')
    })

    it('shows the time of the failure, formatted like the logs', async () => {
      const { wrapper } = await mountFailedLast()

      expect(text(rows(wrapper)[0].get('.failed-time').element)).toMatch(/^(\d\d-\d\d )?\d\d:\d\d:\d\d$/)
    })

    it('leads the link to the tab of the requests with the failure selected', async () => {
      const { wrapper, router } = await mountFailedLast()

      expect(rows(wrapper)[0].get('a').attributes('href')).toBe(router.resolve({
        name: 'httpService', params: { service: 'Swagger Petstore' }, query: { request: scriptError }, hash: '#tab-requests',
      }).href)
    })

    it('leaves out the failed calls of the webhooks, which are no requests of the service', async () => {
      const { wrapper } = await mountFailedLast()

      expect(wrapper.text()).not.toContain('petUpdated')
      expect(wrapper.text()).not.toContain('newPet')
    })

    it('shows the failures of another service only for that one', async () => {
      const { wrapper } = await mountFailedLast('http', 'Books API')

      expect(rows(wrapper)).toHaveLength(1)
      const row = rows(wrapper)[0]
      expect(text(row.get('.badge').element)).toBe('POST')
      expect(text(row.get('a').element)).toBe('POST /books')
      expect(text(row.get('.failed-status').element)).toBe('500')
      expect(row.get('.failed-status').attributes('title')).toBe('500 Internal Server Error')
    })

    it('marks a client error as a warning and every other failure as an error', async () => {
      const [booksFailure] = http.events.filter(e => e.traits.name === 'Books API' && (e as { failure?: unknown }).failure)
      http.stubDashboardFetch([
        { ...booksFailure, id: 'client-error', failure: { status: '404 Not Found', reason: 'no such path' } },
        booksFailure,
      ] as never)
      const { wrapper } = await mountFailedLast('http', 'Books API')

      expect(rows(wrapper).map(r => r.classes().filter(c => c !== 'failed-row'))).toEqual([['failed-warning'], ['failed-error']])
    })
  })

  describe('without failures', () => {
    // the same events, none of them failed
    const withoutFailure = (events: typeof import('@/test-support/http-dashboard-api')['events']) =>
      events.map(e => Object.fromEntries(Object.entries(e).filter(([key]) => key !== 'failure')))

    it('says that nothing failed when the service has had requests', async () => {
      http.stubDashboardFetch(withoutFailure(http.events) as never)
      const { wrapper } = await mountFailedLast()

      expect(wrapper.find('ul').exists()).toBe(false)
      expect(wrapper.get('p').text()).toBe('Nothing failed.')
    })

    it('says that there are no requests yet when the service has had none', async () => {
      http.stubDashboardFetch([])
      const { wrapper } = await mountFailedLast()

      expect(wrapper.get('p').text()).toBe('No requests yet.')
    })

    it('counts the webhook calls of the service as no request', async () => {
      http.stubDashboardFetch(http.events.filter(e => e.traits.name === 'Swagger Petstore' && 'webhook' in e.traits) as never)
      const { wrapper } = await mountFailedLast()

      expect(wrapper.get('p').text()).toBe('No requests yet.')
    })
  })

  describe('while it loads and when loading fails', () => {
    it('says nothing until the failures have arrived', async () => {
      vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})))
      const { wrapper } = await mountFailedLast()

      expect(wrapper.find('ul').exists()).toBe(false)
      expect(wrapper.find('p.failed-note').exists()).toBe(false)
      expect(wrapper.get('[role="status"]').text()).toBe('Loading the last failures...')
    })

    it('says what could not be loaded and why, and asks again with Try again', async () => {
      const fetch = vi.fn(() => Promise.resolve(new Response('boom', { status: 500, statusText: 'Internal Server Error' })))
      vi.stubGlobal('fetch', fetch)
      const { wrapper } = await mountFailedLast()

      const alert = wrapper.get('[role="alert"]')
      expect(alert.get('h3').text()).toBe('The last failures could not be loaded')
      expect(alert.text()).toContain('Internal Server Error: boom')
      const loads = fetch.mock.calls.length

      await alert.get('button').trigger('click')
      await flushPromises()

      expect(fetch.mock.calls.length).toBeGreaterThan(loads)
    })
  })
})

describe('FailedLast of a message service', () => {
  let kafka: typeof import('@/test-support/kafka-dashboard-api')

  beforeEach(async () => {
    kafka = await loadKafkaDashboard()
    FailedLast = (await import('./FailedLast.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the failed messages with their topic, no method badge, and a link to the tab of the messages', async () => {
    const { wrapper, router } = await mountFailedLast('kafka', 'Kafka World', kafka.mountAt)

    expect(rows(wrapper)).toHaveLength(3)
    const row = rows(wrapper)[0]
    expect(row.find('.badge').exists()).toBe(false)
    expect(text(row.get('a').element)).toBe('mokapi.shop.payments')
    expect(text(row.get('.failed-reason').element)).toBe('unknown topic mokapi.shop.payments')
    expect(text(row.get('.failed-status').element)).toBe('Rejected')
    expect(row.get('a').attributes('href')).toBe(router.resolve({
      name: 'kafkaService', params: { service: 'Kafka World' }, query: { message: 'a0000000-0000-4000-8000-000000000009' }, hash: '#tab-messages',
    }).href)
  })

  it('shows the first violation of a message rejected by its schema', async () => {
    const { wrapper } = await mountFailedLast('kafka', 'Kafka World', kafka.mountAt)

    expect(text(rows(wrapper)[1].get('.failed-reason').element)).toBe('/userId: integer 0 is less than minimum value of 1 (+1 more)')
  })

  it('names messages where there are none yet', async () => {
    kafka.stubDashboardFetch([])
    const { wrapper } = await mountFailedLast('kafka', 'Kafka World', kafka.mountAt)

    expect(wrapper.get('p').text()).toBe('No messages yet.')
  })
})

describe('FailedLast of the jobs', () => {
  let jobs: typeof import('@/test-support/job-dashboard-api')

  // the failed runs of the job mock (e2e/mocks/jobs.ts), the newest first
  const failedRuns = ['8134', '7002']

  beforeEach(async () => {
    jobs = await loadJobDashboard()
    FailedLast = (await import('./FailedLast.vue')).default
  })

  afterEach(resetDashboard)

  const mountJobs = async () => {
    const { wrapper, router } = await jobs.mountAt(FailedLast, { type: 'job' })
    await flushPromises()
    return { wrapper, router }
  }

  it('shows the failed runs of all jobs with the name and schedule of the job, the reason and the status', async () => {
    const { wrapper } = await mountJobs()

    expect(rows(wrapper)).toHaveLength(2)
    const newest = rows(wrapper)[0]
    expect(text(newest.get('a').element)).toBe('cron (every 3s)')
    expect(text(newest.get('.failed-reason').element)).toBe('There was an error')
    const row = rows(wrapper)[1]
    expect(text(row.get('a').element)).toBe('every (every 1m)')
    expect(row.find('.badge').exists()).toBe(false)
    expect(text(row.get('.failed-reason').element)).toBe('connection refused')
    expect(text(row.get('.failed-status').element)).toBe('Error')
    expect(row.classes()).toContain('failed-error')
  })

  it('leads each run to the Jobs page with the run selected and the runs of all jobs beside it', async () => {
    const { wrapper, router } = await mountJobs()

    expect(rows(wrapper).map(row => row.get('a').attributes('href'))).toEqual(
      failedRuns.map(id => router.resolve({ name: 'jobs', query: { job: id } }).href))
  })

  it('says that no run failed when there are runs', async () => {
    jobs.stubDashboardFetch(jobs.jobs.filter(run => !('failure' in run)) as never)
    const { wrapper } = await mountJobs()

    expect(wrapper.find('ul').exists()).toBe(false)
    expect(wrapper.get('p').text()).toBe('No run failed.')
  })

  it('says that there are no runs yet when no job ran', async () => {
    jobs.stubDashboardFetch([])
    const { wrapper } = await mountJobs()

    expect(wrapper.get('p').text()).toBe('No runs yet.')
  })
})
