import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { jobList } from '../../../../e2e/mocks/jobs'
import { formatDateTime } from '../../../../e2e/tests/helpers/format'
import { countdownSeconds, withClock } from '@/test-support/countdown'
import { refreshAll, requestCount, type MockEvent } from '@/test-support/dashboard-api'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { fact, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

let api: typeof import('@/test-support/job-dashboard-api')
let JobView: typeof import('./JobView.vue').default

const fileKey = '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21'
const inAnHour = new Date(Date.now() + 60 * 60 * 1000 + 500).toISOString()

function jobInfo(overrides: Partial<JobInfo> = {}): JobInfo {
  return {
    id: `${fileKey}-0`, name: 'every', schedule: '1m', state: 'scheduled', nextRun: inAnHour, runs: 30, maxRuns: -1,
    tags: { name: 'every', file: 'every.js', fileKey }, ...overrides,
  } as JobInfo
}

interface RunOptions { error?: string, warn?: string, runs?: number }

// run number `no` of the job, the higher the newer
function run(job: JobInfo, no: number, { error, warn, runs = no }: RunOptions = {}): MockEvent {
  const logs = error ? [{ level: 'error', message: error }] : warn ? [{ level: 'warn', message: warn }] : [{ level: 'log', message: `ran ${no}` }]
  return {
    id: `run-${job.id}-${no}`,
    traits: { namespace: 'job', name: job.name, jobId: job.id },
    time: new Date(Date.UTC(2025, 4, 1, 9, no)).toISOString(),
    ...(error ? { failure: { status: 'Error', reason: error } } : {}),
    data: { schedule: job.schedule, maxRuns: job.maxRuns, runs, duration: 12, logs, tags: job.tags },
  } as unknown as MockEvent
}

// the runs 1 to `count`, the newest first as the API lists them
const runsOf = (job: JobInfo, count: number, options: (no: number) => RunOptions = () => ({})) =>
  Array.from({ length: count }, (_, i) => run(job, count - i, options(count - i)))

async function mountJobView(job: JobInfo, query = '') {
  // the frame of the Jobs page gives the log in the job its role
  const { provideLogRole } = await import('@/composables/log-role')
  const component = defineComponent({
    setup() {
      provideLogRole('opener')
      return () => h(JobView, { job })
    },
  })
  const { wrapper, router } = await api.mountAt(component, {}, `/jobs?entry=${job.id}${query}`)
  await flushPromises()
  const bars = () => wrapper.findAll('.run-bar')
  const rows = () => wrapper.findAll('tbody tr')
  const onlyFailed = () => wrapper.get('button.only-failed')
  return { wrapper, router, bars, rows, onlyFailed }
}

describe('JobView', () => {
  beforeEach(async () => {
    api = await loadJobDashboard()
    JobView = (await import('./JobView.vue')).default
  })

  afterEach(resetDashboard)

  describe('head', () => {
    it('names the job and shows its facts', async () => {
      const job = jobInfo()
      api.stubDashboardFetch(runsOf(job, 3))

      const { wrapper } = await mountJobView(job)

      expect(text(wrapper.get('.job-kind').element)).toBe('Job')
      expect(text(wrapper.get('h2').element)).toBe('every')
      expect(text(fact(wrapper.element, 'Schedule'))).toBe('every 1m')
    })
  })

  describe('bars', () => {
    it('show the last 25 runs of the job with their number failed in the name', async () => {
      const job = jobInfo()
      api.stubDashboardFetch(runsOf(job, 30, no => no % 10 === 0 ? { error: 'boom' } : {}))

      const { wrapper, bars } = await mountJobView(job)

      expect(bars()).toHaveLength(25)
      expect(wrapper.get('[role="img"]').attributes('aria-label')).toBe('3 of the last 25 runs failed')
      expect(wrapper.get('.run-bars-note').text()).toBe('Last 25 runs, newest on the right')
    })

    it('show only the runs of the job, not those of a job with the same name', async () => {
      const job = jobInfo()
      const other = jobInfo({ id: `${fileKey}-1` })
      api.stubDashboardFetch([...runsOf(job, 3), ...runsOf(other, 5).map(event => ({ ...event, id: `other-${event.id}` }))])

      const { bars } = await mountJobView(job)

      expect(bars()).toHaveLength(3)
    })

    it('are left out below two runs', async () => {
      const job = jobInfo({ runs: 1 })
      api.stubDashboardFetch(runsOf(job, 1))

      const { wrapper } = await mountJobView(job)

      expect(wrapper.find('.run-bars').exists()).toBe(false)
      expect(wrapper.findAll('tbody tr')).toHaveLength(1)
    })

    it('ignore Only failed and the page of the log', async () => {
      const job = jobInfo()
      api.stubDashboardFetch(runsOf(job, 30, no => no === 29 ? { error: 'boom' } : {}))
      const { wrapper, bars, rows, onlyFailed } = await mountJobView(job)
      const image = () => wrapper.get('[role="img"]').attributes('aria-label')

      // 30 runs, 25 on a page
      await wrapper.findAll('.page-link').find(link => link.text() === '2')!.trigger('click')
      await flushPromises()

      expect(rows()).toHaveLength(5)
      expect(bars()).toHaveLength(25)
      expect(image()).toBe('1 of the last 25 runs failed')

      await onlyFailed().trigger('click')
      await flushPromises()

      expect(rows()).toHaveLength(1)
      expect(bars()).toHaveLength(25)
      expect(image()).toBe('1 of the last 25 runs failed')
    })

    it('have the time, the status and the reason of the run in their title', async () => {
      const job = jobList.find(info => info.name === 'every')! as unknown as JobInfo
      api.stubDashboardFetch()

      const { bars } = await mountJobView(job)

      expect(bars().map(bar => bar.attributes('title')).slice(3)).toEqual([
        `${formatDateTime('2025-05-01T08:59:00Z')} Error: connection refused`,
        `${formatDateTime('2025-05-01T09:00:00Z')} Success`,
      ])
    })

    it('open the run of the bar with a step in the history, which keeps the job', async () => {
      const job = jobInfo()
      api.stubDashboardFetch(runsOf(job, 3))
      const { bars, router } = await mountJobView(job)

      await bars()[2].trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.query).toEqual({ entry: job.id, job: `run-${job.id}-3` })
    })

    it('switch Only failed off for a run that did not fail, which the log could not show', async () => {
      const job = jobInfo()
      api.stubDashboardFetch(runsOf(job, 3, no => no === 3 ? { error: 'boom' } : {}))
      const { bars, onlyFailed } = await mountJobView(job)
      await onlyFailed().trigger('click')
      expect(onlyFailed().attributes('aria-pressed')).toBe('true')

      await bars()[0].trigger('click')
      await flushPromises()

      expect(onlyFailed().attributes('aria-pressed')).toBe('false')
    })

    it('keep Only failed on for a run that failed', async () => {
      const job = jobInfo()
      api.stubDashboardFetch(runsOf(job, 3, no => no === 3 ? { error: 'boom' } : {}))
      const { bars, onlyFailed } = await mountJobView(job)
      await onlyFailed().trigger('click')

      await bars()[2].trigger('click')
      await flushPromises()

      expect(onlyFailed().attributes('aria-pressed')).toBe('true')
    })
  })

  describe('log', () => {
    it('has one line per run of the job', async () => {
      const job = jobInfo()
      api.stubDashboardFetch(runsOf(job, 3))

      const { wrapper, rows } = await mountJobView(job)

      expect(wrapper.get('table').classes()).toContain('one-line')
      expect(rows().map(row => text(row.get('.log-entry').element))).toEqual(['ran 3', 'ran 2', 'ran 1'])
    })

    it('shows a new run on top of the log and on the right of the bars after a reload', async () => {
      const job = jobInfo({ runs: 5 })
      const events = runsOf(job, 5, no => no === 3 ? { error: 'boom' } : {})
      api.stubDashboardFetch(events)
      const { wrapper, bars, rows } = await mountJobView(job, '&refresh=5')
      expect(bars()).toHaveLength(5)

      events.unshift(run(job, 6))
      await refreshAll()

      expect(rows()).toHaveLength(6)
      expect(rows()[0].attributes('data-event-id')).toBe(`run-${job.id}-6`)
      expect(bars()).toHaveLength(6)
      expect(bars()[5].attributes('title')).toContain(`${formatDateTime('2025-05-01T09:06:00Z')} Success`)
      expect(wrapper.get('[role="img"]').attributes('aria-label')).toBe('1 of the last 6 runs failed')
      expect(text(wrapper.get('h2').element)).toBe('every')
    })

    it('is below the heading Runs', async () => {
      const job = jobInfo()
      api.stubDashboardFetch(runsOf(job, 3))

      const { wrapper } = await mountJobView(job)

      const heading = wrapper.get('.job-runs h3')
      expect(heading.text()).toBe('Runs')
      expect(wrapper.get('.job-runs').attributes('aria-labelledby')).toBe(heading.attributes('id'))
    })
  })

  describe('a job that did not run yet', () => {
    it('says so with the time of the first run, and has neither bars nor log', async () => {
      const job = jobInfo({ runs: 0 })
      api.stubDashboardFetch([])

      const { wrapper } = await mountJobView(job)

      expect(text(wrapper.get('.job-runs .run-note').element)).toMatch(/^Not run yet\. The first run starts at \d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\.$/)
      expect(wrapper.find('.run-bars').exists()).toBe(false)
      expect(wrapper.find('.event-log').exists()).toBe(false)
    })

    it('shows the runs from before a reload, which the store still keeps', async () => {
      const job = jobInfo({ runs: 0 })
      api.stubDashboardFetch(runsOf(job, 3))

      const { wrapper, bars } = await mountJobView(job)

      expect(wrapper.text()).not.toContain('Not run yet')
      expect(bars()).toHaveLength(3)
    })

    it('shows nothing of the runs until it is known whether there are some', async () => {
      const job = jobInfo({ runs: 0 })
      vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})))

      const { wrapper } = await mountJobView(job)

      expect(wrapper.find('.job-runs .run-note').exists()).toBe(false)
      expect(wrapper.find('.event-log').exists()).toBe(false)
    })
  })

  describe('Older runs are no longer kept.', () => {
    const note = 'Older runs are no longer kept.'
    // the job ran 150 times, the store keeps the last 3
    const dropped = (job: JobInfo) => runsOf(job, 3, no => ({ runs: 147 + no }))

    it('is below the log if the number of the newest run is higher than the runs that are kept', async () => {
      const job = jobInfo({ runs: 150 })
      api.stubDashboardFetch(dropped(job))

      const { wrapper } = await mountJobView(job)

      const logs = wrapper.get('.event-log')
      expect(text(wrapper.get('.job-runs').element)).toContain(note)
      expect(logs.element.compareDocumentPosition(wrapper.get('.job-runs-gone').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    })

    it('is not there if all runs are kept', async () => {
      const job = jobInfo({ runs: 3 })
      api.stubDashboardFetch(runsOf(job, 3))

      const { wrapper } = await mountJobView(job)

      expect(wrapper.text()).not.toContain(note)
    })

    it('is not there with Only failed, which counts the failed runs only', async () => {
      const job = jobInfo({ runs: 150 })
      api.stubDashboardFetch(dropped(job))
      const { wrapper, onlyFailed } = await mountJobView(job)

      await onlyFailed().trigger('click')
      await flushPromises()

      expect(wrapper.text()).not.toContain(note)
    })

    it('is not there while paused, the answer stands still', async () => {
      const job = jobInfo({ runs: 150 })
      api.stubDashboardFetch(dropped(job))
      const { wrapper } = await mountJobView(job, '&refresh=5')

      await wrapper.get('.log-actions button').trigger('click')
      await flushPromises()

      expect(wrapper.text()).not.toContain(note)
    })
  })

  describe('Pause', () => {
    it('stops the bars and the log together, Resume loads both again, the countdown goes on', () => withClock(async () => {
      const job = jobInfo()
      const events = runsOf(job, 3)
      api.stubDashboardFetch(events)
      const { wrapper, bars, rows } = await mountJobView(job, '&refresh=5')
      const nextRun = () => countdownSeconds(text(fact(wrapper.element, 'Next run')))
      const pauseButton = () => wrapper.get('.log-actions button')

      // a reload brings a new run while the page runs
      events.unshift(run(job, 4))
      await refreshAll()
      expect(bars()).toHaveLength(4)
      expect(wrapper.find('.log-actions .badge').exists()).toBe(false)

      await pauseButton().trigger('click')
      expect(text(wrapper.get('.log-actions .badge').element)).toBe('Paused')
      expect(text(pauseButton().element)).toBe('Resume')
      const loaded = requestCount('/api/events')
      const before = nextRun()
      events.unshift(run(job, 5))
      await refreshAll()
      await vi.advanceTimersByTimeAsync(3000)

      expect(requestCount('/api/events')).toBe(loaded)
      expect(bars()).toHaveLength(4)
      expect(rows()).toHaveLength(4)
      expect(nextRun()).toBe(before - 3)

      await pauseButton().trigger('click')
      await flushPromises()

      expect(bars()).toHaveLength(5)
      expect(rows()).toHaveLength(5)
    }))
  })
})
