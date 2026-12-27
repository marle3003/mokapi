import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { jobList } from '../../../../e2e/mocks/jobs'
import { fact, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/job-dashboard-api')
let JobFacts: typeof import('./JobFacts.vue').default

const fileKey = '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21'
const inTwoHours = new Date(Date.now() + (2 * 60 + 5) * 60 * 1000 + 500).toISOString()

function job(overrides: Partial<JobInfo> = {}): JobInfo {
  return {
    id: `${fileKey}-0`, name: 'sync', schedule: '5m', state: 'scheduled', nextRun: inTwoHours, runs: 3, maxRuns: 10,
    tags: { name: 'sync', file: 'every.js', fileKey }, ...overrides,
  } as JobInfo
}

async function mountFacts(info: JobInfo) {
  const { wrapper, router } = await api.mountAt(JobFacts, { job: info })
  return { el: wrapper.element as HTMLElement, router }
}

describe('JobFacts', () => {
  beforeEach(async () => {
    api = await loadJobDashboard()
    JobFacts = (await import('./JobFacts.vue')).default
  })

  afterEach(resetDashboard)

  it('shows schedule, next run with its countdown, runs with the limit and the script', async () => {
    const { el } = await mountFacts(job())

    expect(text(fact(el, 'Schedule'))).toBe('every 5m')
    expect(text(fact(el, 'Next run'))).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} \(in 2h 5min \d+s\)$/)
    expect(text(fact(el, 'Runs'))).toBe('3 / 10')
    expect(text(fact(el, 'Script'))).toBe('every.js')
  })

  it('counts the next run down every second', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] })
    try {
      const { el } = await mountFacts(job())
      const seconds = () => Number(/(\d+)s\)$/.exec(text(fact(el, 'Next run'))!)![1])
      const before = seconds()

      await vi.advanceTimersByTimeAsync(3000)

      expect(seconds()).toBe((before + 60 - 3) % 60)
    } finally {
      vi.useRealTimers()
    }
  })

  it('says a cron schedule as such and the runs of a job without a limit as a number', async () => {
    const { el } = await mountFacts(job({ schedule: '0 2 * * *', maxRuns: -1 }))

    expect(text(fact(el, 'Schedule'))).toBe('cron 0 2 * * *')
    expect(text(fact(el, 'Runs'))).toBe('3')
  })

  it('links the script to its config', async () => {
    const { el, router } = await mountFacts(job())

    expect(fact(el, 'Script')!.querySelector('a')!.getAttribute('href')).toBe(router.resolve({ name: 'config', params: { id: fileKey } }).href)
  })

  it('marks the script of a job that runs from the playground, not the script of a file', async () => {
    const jobOf = (name: string) => jobList.find(info => info.name === name)! as unknown as JobInfo

    const playground = fact((await mountFacts(jobOf('sync'))).el, 'Script')!
    expect(text(playground)).toBe('playground:/orders.ts playground')
    expect(text(playground.querySelector('.badge'))).toBe('playground')

    const file = fact((await mountFacts(jobOf('every'))).el, 'Script')!
    expect(text(file)).toBe('every.js')
    expect(file.querySelector('.badge')).toBeNull()
  })

  it('shows the tags that the script gave the job, not the ones Mokapi sets', async () => {
    const { el } = await mountFacts(job({ tags: { name: 'sync', file: 'every.js', fileKey, team: 'platform' } }))

    expect([...el.querySelectorAll('dt')].map(term => text(term))).toEqual(['Schedule', 'Next run', 'Runs', 'Script', 'team'])
    expect(text(fact(el, 'team'))).toBe('platform')
  })

  it('has no sentence for a job that is scheduled', async () => {
    const { el } = await mountFacts(job())

    expect(el.querySelector('.job-state-note')).toBeNull()
  })

  it('explains a finished job: its limit is reached, the next run says Finished', async () => {
    const { el } = await mountFacts(job({ state: 'finished', runs: 10, nextRun: '0001-01-01T00:00:00Z' }))

    expect(text(fact(el, 'Next run'))).toBe('Finished')
    expect(text(el.querySelector('.job-state-note'))).toBe('All 10 runs are done (times: 10). It starts again when the script is reloaded.')
  })

  it('explains a cancelled job', async () => {
    const { el } = await mountFacts(job({ state: 'cancelled', nextRun: '0001-01-01T00:00:00Z' }))

    expect(text(fact(el, 'Next run'))).toBe('Cancelled')
    expect(text(el.querySelector('.job-state-note'))).toBe('The job was cancelled. It starts again when the script is reloaded.')
  })
})
