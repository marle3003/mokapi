import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { formatDateTime } from '../../../../e2e/tests/helpers/format'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/job-dashboard-api')
let Jobs: typeof import('./Jobs.vue').default

// runs of the job mock (e2e/mocks/jobs.ts)
const success = '7001'
const failed = '7002'
const failedWithLog = '8134'
const warning = '81344'

async function mountJobs(query = '') {
  const { wrapper: jobs, router } = await api.mountAt(Jobs, {}, `/jobs${query}`)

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

  it('has the columns Time, Run, Status and Duration', async () => {
    const { headers } = await mountJobs()

    expect(headers()).toEqual(['Time', 'Run', 'Status', 'Duration'])
  })

  it('shows the name of the job, its schedule below, status, time and duration', async () => {
    const { row, line, cell, router } = await mountJobs()

    expect(line(success, 'entry')).toBe('every')
    expect(line(success, 'detail')).toBe('1m')
    expect(text(cell(success, 'status'))).toBe('Success')
    expect(text(cell(success, 'duration'))).toBe('1.5 s')
    expect(cell(success, 'time').getAttribute('title')).toBe(formatDateTime('2025-05-01T09:00:00Z'))
    expect(row(success).querySelector('a')!.getAttribute('href')).toBe(router.resolve({ name: 'job', params: { id: success } }).href)
    expect(row(success).querySelector('.badge')).toBeNull()
  })

  it('shows the error of a failed run instead of the schedule, the status in the error color', async () => {
    const { row, line, cell } = await mountJobs()

    expect(line(failed, 'reason')).toBe('connection refused')
    expect(row(failed).querySelector('.log-detail')).toBeNull()
    expect(text(cell(failed, 'status'))).toBe('Error')
    expect(cell(failed, 'status').classList).toContain('error')
  })

  it('shows a run with a warning as no failure', async () => {
    const { row, cell, line } = await mountJobs()

    expect(text(cell(warning, 'status'))).toBe('Warning')
    expect(cell(warning, 'status').className).toBe('log-status')
    expect(row(warning).querySelector('.log-reason')).toBeNull()
    expect(line(warning, 'detail')).toBe('3s')
  })

  it('leaves the failed runs with Only failed', async () => {
    const { jobs, rows } = await mountJobs()
    const onlyFailed = jobs.get('button.only-failed')
    expect(text(onlyFailed.element)).toBe('Only failed 2')

    await onlyFailed.trigger('click')
    await flushPromises()

    expect(rows().map(r => r.getAttribute('data-event-id'))).toEqual([failedWithLog, failed])
  })

  it('says what fills a log without runs', async () => {
    api.stubDashboardFetch([])

    const { jobs, state } = await mountJobs()

    expect(state()).toBe('No runs yet')
    expect(text(jobs.element)).toContain('A run shows up here as soon as a job of one of your scripts starts.')
  })

  it('shows the not found state in the panel for a run that is gone', async () => {
    const { jobs } = await mountJobs('?job=unknown')

    expect(text(jobs.get('[aria-label="Job details"]').element)).toContain('Job not found')
  })
})
