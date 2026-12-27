import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { fact, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/job-dashboard-api')
let Job: typeof import('./Job.vue').default

// runs of the job mock (e2e/mocks/jobs.ts)
const failed = '7002'

async function mountJob(id: string) {
  const { wrapper } = await api.mountAt(Job, {}, { name: 'job', params: { id } })
  return wrapper.get('.run-content').element as HTMLElement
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

  it('has Show in Timeline, it is a page of its own', async () => {
    const view = await mountJob(failed)

    expect([...view.querySelectorAll('a')].map(a => text(a))).toContain('Show in Timeline')
  })
})
