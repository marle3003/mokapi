import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { jobList } from '../../../../e2e/mocks/jobs'
import { answerBefore, json, stubFetch, type MockEvent } from '@/test-support/dashboard-api'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, text } from '@/test-support/dom-queries'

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

function stubJobs(list: unknown = jobList) {
  stubFetch(api.jobs as unknown as MockEvent[], url => url.pathname === '/api/jobs' ? json(list) : undefined)
}

const mounted: VueWrapper[] = []

// attached to the document: the panel of the log on the left is teleported to the right side
async function mountPage(query = '') {
  const { wrapper: page, router } = await api.mountAt(JobsPage, {}, `/jobs${query}`, true)
  mounted.push(page)
  await flushPromises()
  const tabs = () => [...page.element.querySelectorAll('[role="tab"]')]
  const selectedTab = () => text(tabs().find(tab => tab.getAttribute('aria-selected') === 'true'))
  const entries = () => [...page.element.querySelectorAll('a.entry-link')]
  const rows = () => [...page.element.querySelectorAll('.sides-left tbody tr')]
  const right = () => page.find('.detail-side')
  return { page, router, tabs, selectedTab, entries, rows, right }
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

    it('shows the runs of all jobs on the tab Runs', async () => {
      const { selectedTab, rows, entries } = await mountPage('#tab-runs')

      expect(selectedTab()).toBe('Runs')
      expect(rows()).toHaveLength(14)
      expect(entries()).toHaveLength(0)
    })
  })

  describe('a job', () => {
    it('is shown on the right and marked in the list', async () => {
      const { page, right, entries } = await mountPage(`?entry=${everyJob}`)

      expect(right().attributes('aria-label')).toBe('Job')
      expect(text(page.get('h2.job-name').element)).toBe('every')
      expect(entries().filter(entry => entry.hasAttribute('aria-current')).map(entry => entry.getAttribute('data-entry'))).toEqual([everyJob])
    })

    it('is not found when it is not registered, the list stays', async () => {
      const { page, right, entries } = await mountPage('?entry=gone')

      expect(text(right().get('h3').element)).toBe('Job not found')
      expect(page.text()).toContain('Its script was reloaded or removed')
      expect(entries()).toHaveLength(7)
      expect(entries().some(entry => entry.hasAttribute('aria-current'))).toBe(false)
    })

    it('has only the runs of its own in its log, not those of another job with the same name', async () => {
      const { page } = await mountPage(`?entry=${cronKey}-1`)

      const log = region(page.element, 'Recent Jobs')
      expect([...log.querySelectorAll('tbody tr')].map(row => row.getAttribute('data-event-id'))).toEqual(['8134'])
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

    it('shows the runs of its job under a chip when it comes from the job', async () => {
      const { page, rows } = await mountPage(`?entry=${everyJob}&job=${failedRun}`)

      expect(text(page.get('.entry-chip').element)).toBe('Job: every')
      expect(rows()).toHaveLength(5)
    })

    it('shows the runs of all jobs, without a chip, for a job that is not registered', async () => {
      const { page, rows } = await mountPage(`?entry=gone&job=${failedRun}`)

      expect(page.find('.entry-chip').exists()).toBe(false)
      expect(rows()).toHaveLength(14)
    })
  })

  describe('room', () => {
    it('shows only the list below 760 px, with a link to the overview', async () => {
      room = 759

      const { page, right } = await mountPage()

      expect(right().exists()).toBe(false)
      const overview = [...page.element.querySelectorAll('button.overview-link')].find(button => text(button) === 'Overview')!
      overview.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()
      expect(right().attributes('aria-label')).toBe('Overview')
      expect(text(right().get('.detail-back').element)).toBe('Jobs')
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
        const { page, selectedTab, rows } = await mountPage(`?job=${failedRun}`)

        expect(selectedTab()).toBe('Runs')
        expect(rows()).toHaveLength(14)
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
