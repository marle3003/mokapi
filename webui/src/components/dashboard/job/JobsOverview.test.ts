import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/job-dashboard-api')
let JobsOverview: typeof import('./JobsOverview.vue').default

const inAnHour = new Date(Date.now() + 60 * 60 * 1000).toISOString()
const jobs = [
  { id: 'a-0', name: 'sync', schedule: '5m', state: 'scheduled', nextRun: inAnHour, runs: 3, maxRuns: -1, tags: { name: 'sync', file: 'sync.js' } },
] as JobInfo[]

describe('JobsOverview', () => {
  beforeEach(async () => {
    api = await loadJobDashboard()
    JobsOverview = (await import('./JobsOverview.vue')).default
  })

  afterEach(resetDashboard)

  it('shows Failed last with the runs of all jobs, then Next runs with the jobs it is given', async () => {
    const { wrapper } = await api.mountAt(JobsOverview, { jobs })

    expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['Failed last', 'Next runs'])
    expect(wrapper.findAll('.failed-row')).toHaveLength(2)
    expect(text(wrapper.get('.next-run-name').element)).toBe('sync')
  })
})
