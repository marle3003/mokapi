import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref, type Component } from 'vue'
import type { LogRole } from '@/composables/log-role'
import { formatDateTime } from '../../../../e2e/tests/helpers/format'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { addFilter, single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

let api: typeof import('@/test-support/job-dashboard-api')
let Jobs: typeof import('./Jobs.vue').default

// runs of the job mock (e2e/mocks/jobs.ts)
const success = '7001'
const failed = '7002'
const failedWithLog = '8134'
const warning = '81344'
const withoutLogs = '7004'
const withoutLogsAtAll = '8234'
// the jobs of the mock: the id is the one of `GET /api/jobs`
const everyJob = { id: '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21-0', name: 'every' }
const cronJobWithWarning = { id: '6f5cab53-9f51-4bbe-bb32-fe41ee71d542-2', name: 'cron' }
const cleanupJob = { id: '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21-1', name: 'cleanup' }

async function mountJobs(query = '', { role = 'owner', props = {} }: { role?: LogRole, props?: Record<string, unknown> } = {}) {
  // the frame of the Jobs page gives the log its role, the runs on the left are the log of the owner
  const { provideLogRole } = await import('@/composables/log-role')
  const component: Component = defineComponent({
    setup() {
      provideLogRole(role)
      return () => h(Jobs, props)
    },
  })
  const { wrapper: jobs, router } = await api.mountAt(component, {}, `/jobs${query}`)

  const rows = () => [...jobs.element.querySelectorAll('tbody tr')]
  const row = (id: string) => single(rows().filter(r => r.getAttribute('data-event-id') === id), id)
  const headers = () => [...jobs.element.querySelectorAll('thead th')].map(th => text(th))
  const cell = (id: string, column: 'time' | 'status' | 'duration') => row(id).querySelector(`td.log-${column}`)!
  const line = (id: string, part: 'entry' | 'detail' | 'reason') => text(row(id).querySelector(`.log-${part}`))
  const state = () => text(jobs.element.querySelector('.state-message h3'))
  return { jobs, router, rows, row, headers, cell, line, state }
}

describe('Jobs', () => {
  beforeEach(async () => {
    api = await loadJobDashboard()
    Jobs = (await import('./Jobs.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the name of the job with its schedule, status, time and duration, and links to the full view', async () => {
    const { row, cell, router } = await mountJobs()

    expect(text(row(success).querySelector('.log-name'))).toBe('every')
    expect(text(row(success).querySelector('.log-schedule'))).toBe('1m')
    expect(text(cell(success, 'status'))).toBe('Success')
    expect(text(cell(success, 'duration'))).toBe('1.5 s')
    expect(cell(success, 'time').getAttribute('title')).toBe(formatDateTime('2025-05-01T09:00:00Z'))
    const link = single([...row(success).querySelectorAll('a')], 'the links of the row')
    expect(link.getAttribute('href')).toBe(router.resolve({ name: 'job', params: { id: success } }).href)
    expect(text(link)).toBe('every1m')
    expect(row(success).querySelector('.badge')).toBeNull()
  })

  it('shows the error of a failed run instead of the last message, the status in the error color', async () => {
    const { row, cell } = await mountJobs()

    expect(row(failed).querySelector('.log-detail')).toBeNull()
    expect(cell(failed, 'status').classList).toContain('error')
  })

  it('leaves the failed runs with Only failed', async () => {
    const { jobs, rows } = await mountJobs()
    const onlyFailed = jobs.get('button.only-failed')
    expect(text(onlyFailed.element)).toBe('Only failed 2')

    await onlyFailed.trigger('click')
    await flushPromises()

    expect(rows().map(r => r.getAttribute('data-event-id'))).toEqual([failedWithLog, failed])
  })

  it('says that a filter has no match also for Only failed without a failed run, and Clear filter switches it off', async () => {
    // the one run of cleanup succeeded
    const { jobs, rows, state } = await mountJobs(`?entry=${cleanupJob.id}#tab-runs`, { role: 'owner', props: { job: cleanupJob } })
    await jobs.get('button.only-failed').trigger('click')
    await flushPromises()

    expect(state()).toBe('Nothing matches the filter')
    expect(text(jobs.get('.state-message button').element)).toBe('Clear filter')
    expect(jobs.text()).not.toContain('Nothing failed')

    await jobs.get('.state-message button').trigger('click')
    await flushPromises()

    expect(jobs.get('button.only-failed').attributes('aria-pressed')).toBe('false')
    expect(text(jobs.get('.entry-chip-label').element)).toBe('Job: cleanup')
    expect(rows()).toHaveLength(1)
  })

  it('shows 10 runs of a page with its paging, Add filter and Pause, and no rows that collapse', async () => {
    localStorage.setItem('page_size', '10')

    const { jobs, rows } = await mountJobs('?refresh=5')

    expect(rows()).toHaveLength(10)
    expect(text(jobs.element)).toContain('Showing 10 of 14 runs')
    expect(jobs.find('.filter-add').exists()).toBe(true)
    expect(text(jobs.get('.log-pause button').element)).toBe('Pause')
    expect(jobs.find('tbody .collapse-row').exists()).toBe(false)
    expect(jobs.find('table [data-bs-toggle="collapse"]').exists()).toBe(false)
  })

  it('says what fills a log without runs', async () => {
    api.stubDashboardFetch([])

    const { jobs, state } = await mountJobs()

    expect(state()).toBe('No runs yet')
    expect(text(jobs.element)).toContain('A run shows up here as soon as a job of one of your scripts starts.')
  })

  it('says in its own words that a filter has no match, and keeps its chip while the runs of the mock are there', async () => {
    localStorage.setItem('job-jobs-filter', JSON.stringify({ name: 'nothing' }))

    const { jobs, rows, state } = await mountJobs()

    expect(state()).toBe('Nothing matches the filter')
    expect(text(jobs.get('button.btn-outline-secondary').element)).toBe('Clear filter')
    expect(jobs.findAll('.filter-chip-label').map(chip => text(chip.element))).toEqual(['Name: nothing'])
    expect(rows()).toHaveLength(0)
  })

  it('suggests the names of the loaded rows in the popover of Name, which is the only filter on offer', async () => {
    const { jobs, rows } = await mountJobs()
    expect(rows()).toHaveLength(14)

    const offered = await addFilter(jobs, 'Name')

    expect(offered).toEqual(['Name'])
    expect(jobs.findAll('datalist option').map(option => option.attributes('value'))).toEqual(['cleanup', 'cron', 'every'])
  })

  it('suggests only the names of the rows that the filter leaves', async () => {
    localStorage.setItem('job-jobs-filter', JSON.stringify({ name: 'cron' }))
    const { jobs, rows } = await mountJobs()
    expect(rows()).toHaveLength(8)

    await jobs.get('.filter-chip-label').trigger('click')
    await flushPromises()

    expect(jobs.findAll('datalist option').map(option => option.attributes('value'))).toEqual(['cron'])
  })

  describe('in the frame of the Jobs page', () => {
    describe('on the left, the log of the runs of all jobs', () => {
      it('has two lines per row: the job and its schedule, then why the run failed, has a warning or what it logged', async () => {
        const { row, line, headers } = await mountJobs()

        expect(headers()).toEqual(['Time', 'Run', 'Status', 'Duration'])
        expect(text(row(success).querySelector('.log-name'))).toBe('every')
        expect(text(row(success).querySelector('.log-schedule'))).toBe('1m')
        expect(line(success, 'detail')).toBe('fetched 12 items from https://mokapi.io/api')
        expect(line(failed, 'reason')).toBe('connection refused')
        expect(line(warning, 'reason')).toBe('a warning message, see https://mokapi.io')
        expect(row(warning).querySelector('.log-reason')!.classList).toContain('warning')
        expect(line(withoutLogs, 'detail')).toBe('no logs')
        expect(line(withoutLogsAtAll, 'detail')).toBe('no logs')
      })

      it('colors the status of a run with a warning', async () => {
        const { cell } = await mountJobs()

        expect(cell(warning, 'status').classList).toContain('warning')
        expect(text(cell(warning, 'status'))).toBe('Warning')
        expect(text(cell(failed, 'status'))).toBe('Error')
      })

      it('offers the name filter and has no chip', async () => {
        const { jobs } = await mountJobs()

        expect(jobs.find('.entry-chip').exists()).toBe(false)
        expect(jobs.find('.filter-add').exists()).toBe(true)
      })
    })

    describe('on the left, the log of the runs of one job', () => {
      it('has the chip of the job, which can be removed, and no name filter', async () => {
        const { jobs, router } = await mountJobs(`?entry=${everyJob.id}#tab-runs`, { role: 'owner', props: { job: everyJob } })

        expect(text(jobs.get('.entry-chip-label').element)).toBe('Job: every')
        expect(jobs.find('.filter-add').exists()).toBe(false)

        await jobs.get('.entry-chip-remove').trigger('click')
        await flushPromises()

        expect(router.currentRoute.value.fullPath).toBe('/jobs#tab-runs')
      })

      it('shows only the runs of the job', async () => {
        const { rows } = await mountJobs(`?entry=${everyJob.id}#tab-runs`, { role: 'owner', props: { job: everyJob } })

        expect(rows().map(r => r.getAttribute('data-event-id'))).toEqual(['7001', '7002', '7006', '7008', '7010'])
      })
    })

    describe('in the job, the log of its runs', () => {
      const mountInJob = (job = everyJob, props: Record<string, unknown> = {}) =>
        mountJobs(`?entry=${job.id}`, { role: 'opener', props: { job, ...props } })

      it('has one line per row: time, what happened, duration, status', async () => {
        const { row, headers, cell } = await mountInJob()

        expect(headers()).toEqual(['Time', 'Run', 'Duration', 'Status'])
        expect(row(success).querySelector('.log-detail')).toBeNull()
        expect(row(failed).querySelector('.log-reason')).toBeNull()
        expect(text(row(success).querySelector('.log-entry'))).toBe('fetched 12 items from https://mokapi.io/api')
        expect(text(row(failed).querySelector('.log-entry'))).toBe('connection refused')
        expect(text(cell(success, 'duration'))).toBe('1.5 s')
        expect(text(cell(failed, 'status'))).toBe('Error')
        expect(cell(failed, 'status').classList).toContain('error')
      })

      it('says that a run has a warning or no logs', async () => {
        const warned = await mountInJob(cronJobWithWarning)
        expect(text(warned.row(warning).querySelector('.log-entry'))).toBe('a warning message, see https://mokapi.io')
        expect(warned.cell(warning, 'status').classList).toContain('warning')
        warned.jobs.unmount()

        const quiet = await mountInJob(cleanupJob)
        expect(text(quiet.row(withoutLogs).querySelector('.log-entry'))).toBe('no logs')
      })

      it('shows what a run says in the color of its status', async () => {
        const warned = await mountInJob(cronJobWithWarning)
        expect(warned.row(warning).querySelector('.log-entry .log-name')!.classList).toContain('run-warning')
        warned.jobs.unmount()

        const { row } = await mountInJob()
        expect(row(failed).querySelector('.log-entry .log-name')!.classList).toContain('run-error')
        expect(row(success).querySelector('.log-entry .log-name')!.classList).not.toContain('run-error')
      })

      it('has no chip and no name filter', async () => {
        const { jobs } = await mountInJob()

        expect(jobs.find('.entry-chip').exists()).toBe(false)
        expect(jobs.find('.filter-add').exists()).toBe(false)
      })

      it('opens a run with a step in the history, which keeps the job', async () => {
        const { row, router } = await mountInJob()

        row(success).dispatchEvent(new MouseEvent('click', { bubbles: true }))
        await flushPromises()

        expect(router.currentRoute.value.fullPath).toBe(`/jobs?entry=${everyJob.id}&job=7001`)
        expect(router.options.history.state).toMatchObject({ logPage: 1, dashboardTab: 7 })
      })

      it('stops with the pause that it shares', async () => {
        const { useLogPause } = await import('@/composables/log-pause')
        const pause = useLogPause()
        const { jobs } = await mountJobs(`?entry=${everyJob.id}&refresh=5`, { role: 'opener', props: { job: everyJob, pause } })

        pause.toggle()
        await nextTick()

        expect(text(jobs.get('.log-actions').element)).toContain('Resume')
      })
    })
  })
})
