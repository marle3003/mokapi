import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { fact, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/job-dashboard-api')
let Job: typeof import('./Job.vue').default

// runs of the job mock (e2e/mocks/jobs.ts)
const failed = '7002'
const failedWithLog = '8134'
const cronFileKey = '6f5cab53-9f51-4bbe-bb32-fe41ee71d542'

let router: Awaited<ReturnType<typeof api.mountAt>>['router']

async function mountJob(id: string) {
  const mounted = await api.mountAt(Job, {}, { name: 'job', params: { id } })
  router = mounted.router
  return mounted.wrapper.get('.run-content').element as HTMLElement
}

describe('Job (full view of a run)', () => {
  beforeEach(async () => {
    api = await loadJobDashboard()
    Job = (await import('./Job.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the same content as the panel: number, name, the error once, facts and logs, without a card', async () => {
    const view = await mountJob(failed)

    expect(text(view.querySelector('.job-kind'))).toBe('Run 2 / 10')
    expect(text(view.querySelector('h2'))).toBe('every')
    expect(view.querySelectorAll('.problem-why')).toHaveLength(1)
    expect(text(fact(view, 'Schedule'))).toBe('every 1m')
    expect(text(view.querySelector('.run-logs-section'))).toContain('This run logged nothing.')
    expect(view.querySelector('.card')).toBeNull()
  })

  it('shows the run with an error and its error log as the panel does, with its schedule, duration and script', async () => {
    const view = await mountJob(failedWithLog)

    expect(text(view.querySelector('.job-kind'))).toBe('Run 1 / 10')
    expect(text(view.querySelector('h2'))).toBe('cron')
    expect(text(view.querySelector('.problem-why'))).toContain('There was an error')
    expect(view.textContent!.match(/There was an error/g)).toHaveLength(1)
    expect(fact(view, 'Status')).toBeUndefined()
    expect(text(view.querySelector('.run-logs-section'))).toContain('an error message, see')
    expect(text(fact(view, 'Schedule'))).toBe('every 3s')
    expect(text(fact(view, 'Duration'))).toBe('2.3 s')
    expect(fact(view, 'Script')?.querySelector('a')?.getAttribute('href')).toBe(router.resolve({ name: 'config', params: { id: cronFileKey } }).href)
    expect([...view.querySelectorAll('a')].map(a => text(a))).toContain('Show in Timeline')
  })

  it('has Show in Timeline, it is a page of its own', async () => {
    const view = await mountJob(failed)

    expect([...view.querySelectorAll('a')].map(a => text(a))).toContain('Show in Timeline')
  })
})
