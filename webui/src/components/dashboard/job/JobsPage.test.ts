import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { createWebHistory, type RouterHistory } from 'vue-router'
import { jobList } from '../../../../e2e/mocks/jobs'
import { answerBefore, json, refreshAll, requestCount, stubFetch, type MockEvent } from '@/test-support/dashboard-api'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { click, fact, labelled, region, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

let api: typeof import('@/test-support/job-dashboard-api')
let JobsPage: typeof import('./JobsPage.vue').default

// the jobs and runs of the mock (e2e/mocks/jobs.ts): the id of a job is the trait `jobId` of its runs
const cronKey = '6f5cab53-9f51-4bbe-bb32-fe41ee71d542'
const everyKey = '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21'
const everyJob = `${everyKey}-0`
const failedRun = '7002'

// The room of the frame is the body of the dashboard. jsdom has no layout, so the test says how wide it is.
let room = 1200

function stubJobs(list: unknown = jobList, events: unknown[] = api.jobs) {
  stubFetch(events as MockEvent[], url => url.pathname === '/api/jobs' ? json(list) : undefined)
}

const mounted: VueWrapper[] = []

// attached to the document: the panel of the log on the left is teleported to the right side
async function mountPage(query = '', history?: RouterHistory) {
  const { wrapper: page, router } = await api.mountAt(JobsPage, {}, `/jobs${query}`, true, history)
  mounted.push(page)
  await flushPromises()
  const tabs = () => [...page.element.querySelectorAll('[role="tab"]')]
  const selectedTab = () => text(tabs().find(tab => tab.getAttribute('aria-selected') === 'true'))
  const entries = () => [...page.element.querySelectorAll('a.entry-link')]
  const rows = () => [...page.element.querySelectorAll('.sides-left tbody tr')]
  const right = () => page.find('.detail-side')
  // the left side is hidden, or not mounted at all
  const leftShown = () => page.find('.sides-left').exists() && page.get<HTMLElement>('.sides-left').element.style.display !== 'none'
  const selectedRows = () => rows().filter(row => row.getAttribute('aria-selected') === 'true')
  return { page, router, tabs, selectedTab, entries, rows, right, leftShown, selectedRows }
}

describe('JobsPage', () => {
  beforeEach(async () => {
    room = 1200
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => room)
    // jsdom has no scrollIntoView, which follows the selection
    Element.prototype.scrollIntoView = vi.fn()
    api = await loadJobDashboard()
    JobsPage = (await import('./JobsPage.vue')).default
    stubJobs()
  })

  afterEach(() => {
    mounted.splice(0).forEach(page => page.unmount())
    delete (Element.prototype as Partial<Element>).scrollIntoView
    vi.restoreAllMocks()
    window.history.replaceState(null, '', '/')
    resetDashboard()
  })

  describe('without a selection', () => {
    it('has the tabs Jobs with the number of jobs and Runs, and lists the jobs', async () => {
      const { tabs, selectedTab, entries } = await mountPage()

      expect(tabs().map(tab => text(tab))).toEqual(['Jobs 7', 'Runs'])
      expect(selectedTab()).toBe('Jobs 7')
      expect(entries()).toHaveLength(7)
    })

    it('shows the overview on the right: the runs that failed last and the next runs', async () => {
      const { page, right } = await mountPage()

      expect(right().attributes('aria-label')).toBe('Overview')
      expect(text(region(page.element, 'Failed last').querySelector('h2'))).toBe('Failed last')
      expect(region(page.element, 'Failed last').querySelectorAll('li')).toHaveLength(2)
      expect(region(page.element, 'Next runs').querySelectorAll('li')).toHaveLength(5)
    })

    it('shows the runs of all jobs on the tab Runs, with the overview on the right', async () => {
      const { page, selectedTab, rows, entries, right } = await mountPage('#tab-runs')

      expect(selectedTab()).toBe('Runs')
      expect(rows()).toHaveLength(14)
      expect(entries()).toHaveLength(0)
      expect(right().attributes('aria-label')).toBe('Overview')
      expect(region(page.element, 'Failed last').querySelectorAll('li')).toHaveLength(2)
    })

    it('switches the left side with the tabs and sets the hash', async () => {
      const { page, router, tabs, entries, rows } = await mountPage()

      await click(tabs()[1])

      expect(router.currentRoute.value.hash).toBe('#tab-runs')
      expect(rows()).toHaveLength(14)

      await click(tabs()[0])

      expect(router.currentRoute.value.hash).toBe('#tab-jobs')
      expect(entries()).toHaveLength(7)
      expect(labelled(page.element, 'Recent Jobs')).toBeUndefined()
    })

    it('does not save the filter of the list', async () => {
      const first = await mountPage()
      await click(first.page.get('button.only-failed').element)
      await first.page.get('input').setValue('cron')
      expect(first.entries()).toHaveLength(1)
      first.page.unmount()

      const { page, entries } = await mountPage()

      expect(entries()).toHaveLength(7)
      expect(page.get<HTMLInputElement>('input').element.value).toBe('')
    })
  })

  describe('a job', () => {
    it('is shown on the right and marked in the list', async () => {
      const { page, right, entries } = await mountPage(`?entry=${everyJob}`)

      expect(right().attributes('aria-label')).toBe('Job')
      expect(text(page.get('h2.job-name').element)).toBe('every')
      expect(entries().filter(entry => entry.hasAttribute('aria-current')).map(entry => entry.getAttribute('data-entry'))).toEqual([everyJob])
    })

    it('is shown by a click on another job, which mounts it again and keeps the list and its filter', async () => {
      const { page, entries, right } = await mountPage(`?entry=${everyJob}`)
      await page.get('input').setValue('c')
      const list = page.get('section.job-list').element
      const view = page.get('.job-view').element
      expect(page.findAll('.run-bar')).toHaveLength(5)

      await click(entries().find(entry => entry.getAttribute('data-entry') === `${cronKey}-0`))

      expect(text(right().get('h2.job-name').element)).toBe('cron')
      expect(text(fact(right().element, 'Runs'))).toBe('4')
      expect(page.findAll('.run-bar')).toHaveLength(6)
      expect(page.findAll('.job-runs tbody tr').map(row => row.attributes('data-event-id'))).toEqual(['8234', '7003', '7005', '7007', '7009', '7011'])
      expect(page.get('.job-view').element).not.toBe(view)
      expect(page.get('section.job-list').element).toBe(list)
      expect(page.get<HTMLInputElement>('input').element.value).toBe('c')
    })

    it('stays paused when the list of jobs reloads, and its bars stand still', async () => {
      // a run of `every` that arrives while the job is paused
      const arriving = { id: '9001', traits: { namespace: 'job', name: 'every', jobId: everyJob }, time: new Date().toISOString(),
        data: { schedule: '1m', maxRuns: 10, runs: 16, duration: 1000, logs: [], tags: { name: 'every', file: 'every.js', fileKey: everyKey } } }
      const events: unknown[] = [...api.jobs]
      stubJobs(jobList, events)
      const { page } = await mountPage(`?entry=${everyJob}&refresh=5`)
      expect(page.findAll('.run-bar')).toHaveLength(5)
      await click(page.get('.job-runs .log-actions button').element)
      expect(text(page.get('.job-runs .log-actions .badge').element)).toBe('Paused')
      events.unshift(arriving)
      const jobLoads = requestCount('/api/jobs')
      const eventLoads = requestCount('/api/events')

      await refreshAll()

      expect(requestCount('/api/jobs')).toBeGreaterThan(jobLoads)
      expect(text(page.get('.job-runs .log-actions .badge').element)).toBe('Paused')
      expect(requestCount('/api/events')).toBe(eventLoads)
      expect(page.findAll('.run-bar')).toHaveLength(5)
    })

    it('is not found when it is not registered, the list stays and still works', async () => {
      const { page, right, entries } = await mountPage('?entry=gone')

      expect(text(right().get('h3').element)).toBe('Job not found')
      expect(page.text()).toContain('Its script was reloaded or removed')
      expect(entries()).toHaveLength(7)
      expect(entries().some(entry => entry.hasAttribute('aria-current'))).toBe(false)

      await click(entries().find(entry => entry.getAttribute('data-entry') === everyJob))

      expect(text(right().get('h2.job-name').element)).toBe('every')
    })

    it('has only the runs of its own in its log, not those of another job with the same name', async () => {
      const { page } = await mountPage(`?entry=${cronKey}-1`)

      const log = region(page.element, 'Recent Jobs')
      expect([...log.querySelectorAll('tbody tr')].map(row => row.getAttribute('data-event-id'))).toEqual(['8134'])
    })

    it('is left for the runs of all jobs, without a chip, when the tab Runs is clicked', async () => {
      const { page, router, tabs, rows } = await mountPage(`?entry=${everyJob}`)

      await click(tabs()[1])

      expect(router.currentRoute.value.hash).toBe('#tab-runs')
      expect(router.currentRoute.value.query).not.toHaveProperty('entry')
      expect(rows()).toHaveLength(14)
      expect(page.find('.entry-chip').exists()).toBe(false)
    })
  })

  describe('a run', () => {
    it('opens Runs with all runs on the left and the run on the right', async () => {
      const { page, selectedTab, rows } = await mountPage(`?job=${failedRun}`)

      expect(selectedTab()).toBe('Runs')
      expect(rows()).toHaveLength(14)
      expect(text(region(page.element, 'Job details').querySelector('.problem-why'))).toContain('connection refused')
      expect(page.find('.entry-chip').exists()).toBe(false)
    })

    it('has exactly one selected row, the one of the run', async () => {
      const { selectedRows } = await mountPage(`?job=${failedRun}`)

      expect(selectedRows().map(row => row.getAttribute('data-event-id'))).toEqual([failedRun])
    })

    it('leaves the job and the run when the tab Jobs is clicked', async () => {
      const { router, tabs, entries, right } = await mountPage(`?entry=${everyJob}&job=${failedRun}`)

      await click(tabs()[0])

      expect(entries()).toHaveLength(7)
      expect(right().attributes('aria-label')).toBe('Overview')
      expect(router.currentRoute.value.query).not.toHaveProperty('entry')
      expect(router.currentRoute.value.query).not.toHaveProperty('job')
    })

    it('shows the runs of its job under a chip when it comes from the job', async () => {
      const { page, rows } = await mountPage(`?entry=${everyJob}&job=${failedRun}`)

      expect(text(page.get('.entry-chip').element)).toBe('Job: every')
      expect(rows()).toHaveLength(5)
    })

    it('opens from the bar of a run that did not fail on its page, with Only failed off', async () => {
      localStorage.setItem('page_size', '2')
      // the log on the left reads from the history state, where the user came from
      const { page, selectedRows } = await mountPage(`?entry=${everyJob}`, createWebHistory())
      const onlyFailed = () => page.get('.job-runs button.only-failed')
      await click(onlyFailed().element)
      expect(onlyFailed().attributes('aria-pressed')).toBe('true')
      expect(page.findAll('.job-runs tbody tr')).toHaveLength(1)

      // the oldest run of the job, on the third page of the log
      await click(page.findAll('.run-bar')[0].element)

      expect(page.findAll('.sides-left tbody tr')).toHaveLength(1)
      expect(selectedRows().map(row => row.getAttribute('data-event-id'))).toEqual(['7010'])
      expect(page.get('.sides-left button.only-failed').attributes('aria-pressed')).toBe('false')
    })

    it('shows the runs of all jobs, without a chip, for a job that is not registered', async () => {
      const { page, rows } = await mountPage(`?entry=gone&job=${failedRun}`)

      expect(page.find('.entry-chip').exists()).toBe(false)
      expect(rows()).toHaveLength(14)
      expect(text(region(page.element, 'Job details').querySelector('.problem-why'))).toContain('connection refused')
    })

    it('says Run not found beside the runs of all jobs for a run that does not exist', async () => {
      const { page, rows } = await mountPage('?job=unknown')

      expect(text(region(page.element, 'Job details').querySelector('h2'))).toBe('Run not found')
      expect(rows()).toHaveLength(14)
    })

    it('keeps the run when the chip of its job is removed, and shows the runs of all jobs', async () => {
      const { page, router, rows, selectedRows } = await mountPage(`?entry=${everyJob}&job=${failedRun}`)
      expect(rows()).toHaveLength(5)

      await click(page.get('.entry-chip-remove').element)

      expect(router.currentRoute.value.fullPath).toBe(`/jobs?job=${failedRun}`)
      expect(page.find('.entry-chip').exists()).toBe(false)
      expect(rows()).toHaveLength(14)
      expect(selectedRows().map(row => row.getAttribute('data-event-id'))).toEqual([failedRun])
      expect(text(region(page.element, 'Job details').querySelector('.problem-why'))).toContain('connection refused')
    })

    it('leads back to the job with the button back, which shows its runs again with none selected', async () => {
      const { page, router, entries, right } = await mountPage(`?entry=${everyJob}&job=${failedRun}`)

      const back = [...region(page.element, 'Job details').querySelectorAll('button')].find(button => text(button) === 'every')!
      await click(back)

      expect(router.currentRoute.value.query).toEqual({ entry: everyJob })
      expect(text(right().get('h2.job-name').element)).toBe('every')
      expect(page.findAll('.job-runs tbody tr')).toHaveLength(5)
      expect(page.findAll('.job-runs tbody tr[aria-selected="true"]')).toHaveLength(0)
      expect(entries().filter(entry => entry.getAttribute('aria-current') === 'page').map(entry => entry.getAttribute('data-entry'))).toEqual([everyJob])
    })
  })

  describe('room', () => {
    it('shows only the list below 760 px, with a link to the overview', async () => {
      room = 759

      const { page, right, leftShown, entries } = await mountPage()

      expect(right().exists()).toBe(false)
      const overview = [...page.element.querySelectorAll('button.overview-link')].find(button => text(button) === 'Overview')!
      overview.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()
      expect(right().attributes('aria-label')).toBe('Overview')
      expect(leftShown()).toBe(false)
      expect(text(right().get('.detail-back').element)).toBe('Jobs')

      await click(right().get('.detail-back').element)

      expect(entries()).toHaveLength(7)
      expect(leftShown()).toBe(true)
      expect(right().exists()).toBe(false)
    })

    it('shows both sides from 760 px, without a button back and a link to the overview', async () => {
      room = 760

      const { page, leftShown, right } = await mountPage(`?entry=${everyJob}`)

      expect(leftShown()).toBe(true)
      expect(text(page.get('h2.job-name').element)).toBe('every')
      expect(right().find('.detail-back').exists()).toBe(false)
      expect(page.find('button.overview-link').exists()).toBe(false)
    })

    it('shows a run of a job in the full width below 760 px, with a button back to the job', async () => {
      room = 759
      const { page, router, leftShown, right } = await mountPage(`?entry=${everyJob}`)

      await click(page.get(`.job-runs tr[data-event-id="${failedRun}"] .log-name`).element)

      expect(router.currentRoute.value.query).toEqual({ entry: everyJob, job: failedRun })
      const panel = region(page.element, 'Job details')
      expect(text(panel.querySelector('.problem-why'))).toContain('connection refused')
      expect(leftShown()).toBe(false)
      const back = [...panel.querySelectorAll('button')].find(button => text(button) === 'every')!
      await click(back)

      expect(router.currentRoute.value.query).toEqual({ entry: everyJob })
      expect(text(right().get('h2.job-name').element)).toBe('every')
    })

    it('shows only the job below 760 px, with a button back to the jobs', async () => {
      room = 759

      const { page, right } = await mountPage(`?entry=${everyJob}`)

      expect(text(right().get('.detail-back').element)).toBe('Jobs')
      expect(page.find('h2.job-name').exists()).toBe(true)
    })
  })

  describe('states', () => {
    it('says that the jobs are loading', async () => {
      vi.stubGlobal('fetch', () => new Promise(() => {}))

      const { page, entries } = await mountPage()

      expect(text(page.get('[role="status"]').element)).toBe('Loading jobs...')
      expect(entries()).toHaveLength(0)
      expect(labelled(page.element, 'Jobs and runs')).toBeUndefined()
    })

    it('says that no job is defined, with an example and links to mokapi.every and mokapi.cron', async () => {
      stubJobs([])

      const { page, entries } = await mountPage()

      expect(text(page.get('h3').element)).toBe('No jobs defined')
      expect(page.text()).toContain('A job is a function that a script runs on a schedule')
      expect(page.get('pre').text()).toContain("every('10s'")
      expect(page.findAll('a').map(link => link.attributes('href'))).toEqual(['/docs/javascript-api/mokapi/every', '/docs/javascript-api/mokapi/cron'])
      expect(entries()).toHaveLength(0)
    })

    describe('without any registered job', () => {
      beforeEach(() => stubJobs([]))

      it('shows the runs of jobs that are gone on the tab Runs, with the overview beside them', async () => {
        const { page, selectedTab, tabs, rows, right } = await mountPage('#tab-runs')

        expect(tabs().map(tab => text(tab))).toEqual(['Jobs 0', 'Runs'])
        expect(selectedTab()).toBe('Runs')
        expect(rows()).toHaveLength(14)
        expect(right().attributes('aria-label')).toBe('Overview')
        expect(page.text()).not.toContain('No jobs defined')
      })

      it('shows a selected run beside the runs of all jobs, as an existing link does', async () => {
        const { page, selectedTab, rows, selectedRows } = await mountPage(`?job=${failedRun}`)

        expect(selectedTab()).toBe('Runs')
        expect(rows()).toHaveLength(14)
        expect(selectedRows().map(row => row.getAttribute('data-event-id'))).toEqual([failedRun])
        expect(text(region(page.element, 'Job details').querySelector('.problem-why'))).toContain('connection refused')
      })

      it('leads to the full-page state from the tab Jobs', async () => {
        const { page, tabs, router } = await mountPage('#tab-runs')

        tabs()[0].dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await flushPromises()

        expect(router.currentRoute.value.hash).toBe('#tab-jobs')
        expect(text(page.get('h3').element)).toBe('No jobs defined')
      })
    })

    it('says that the runs could not be loaded in the log, the tabs stay', async () => {
      answerBefore(url => url.pathname === '/api/events' ? new Response('store failure', { status: 500 }) : undefined)

      const { page, tabs, entries } = await mountPage('#tab-runs')

      expect(text(region(page.element, 'Recent Jobs').querySelector('h3'))).toBe('Runs could not be loaded')
      expect(tabs().map(tab => text(tab))).toEqual(['Jobs 7', 'Runs'])
      expect(entries()).toHaveLength(0)
    })

    it('says that the jobs could not be loaded, with the reason and Try again, and loads them again', async () => {
      answerBefore(url => url.pathname === '/api/jobs' ? new Response('upstream connect error', { status: 502, statusText: 'Bad Gateway' }) : undefined)

      const { page, entries } = await mountPage()

      expect(text(page.get('[role="alert"] h3').element)).toBe('Jobs could not be loaded')
      expect(text(page.get('[role="alert"]').element)).toContain('Bad Gateway: upstream connect error')
      expect(entries()).toHaveLength(0)

      stubJobs()
      page.get('[role="alert"] button').element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()

      expect(page.find('[role="alert"]').exists()).toBe(false)
      expect(entries()).toHaveLength(7)
    })
  })
})
