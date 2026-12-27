import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { countdownSeconds, withClock } from '@/test-support/countdown'
import { text } from '@/test-support/dom-queries'
import NextRuns from './NextRuns.vue'

vi.mock('@/composables/dashboard', async importOriginal => ({
  ...await importOriginal<typeof import('@/composables/dashboard')>(),
  getRouteName: (name: string) => ({ value: name }),
}))

const inMinutes = (minutes: number) => new Date(Date.now() + minutes * 60000 + 500).toISOString()

function job(id: string, name: string, schedule: string, nextRun: string | undefined, state: JobInfo['state'] = 'scheduled'): JobInfo {
  return { id, name, schedule, state, nextRun, runs: 0, maxRuns: -1, tags: { name, file: 'jobs.js' } } as JobInfo
}

async function mountNextRuns(jobs: JobInfo[]) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/jobs', name: 'jobs', component: { render: () => null } }] })
  await router.push('/jobs?refresh=5')
  const wrapper = mount(NextRuns, { props: { jobs }, global: { plugins: [router] } })
  return { wrapper, router }
}

const rows = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('li')

describe('NextRuns', () => {
  it('is a region named Next runs', async () => {
    const { wrapper } = await mountNextRuns([job('a', 'sync', '5m', inMinutes(3))])

    const heading = wrapper.get('h2')
    expect(heading.text()).toBe('Next runs')
    expect(wrapper.get('section').attributes('aria-labelledby')).toBe(heading.attributes('id'))
  })

  it('lists the jobs that run next, the soonest first, with time, name, schedule and countdown', async () => {
    const { wrapper } = await mountNextRuns([
      job('late', 'report', '24h', inMinutes(90)),
      job('soon', 'sync', '5m', inMinutes(3)),
    ])

    expect(rows(wrapper).map(row => text(row.get('.next-run-name').element))).toEqual(['sync', 'report'])
    const first = rows(wrapper)[0]
    expect(text(first.get('.next-run-schedule').element)).toBe('5m')
    expect(text(first.get('.next-run-time').element)).toMatch(/^(\d\d-\d\d )?\d\d:\d\d:\d\d$/)
    expect(text(first.get('.next-run-countdown').element)).toMatch(/^in 3min \d+s$/)
  })

  it('counts the next run down every second', () => withClock(async () => {
    const { wrapper } = await mountNextRuns([job('a', 'sync', '5m', inMinutes(3))])
    const countdown = () => countdownSeconds(text(rows(wrapper)[0].get('.next-run-countdown').element))
    const before = countdown()

    await vi.advanceTimersByTimeAsync(2000)

    expect(countdown()).toBe(before - 2)
  }))

  it('shows five jobs at most', async () => {
    const jobs = Array.from({ length: 8 }, (_, i) => job(`j${i}`, `job-${i}`, '1m', inMinutes(i + 1)))

    const { wrapper } = await mountNextRuns(jobs)

    expect(rows(wrapper)).toHaveLength(5)
  })

  it('leaves out a finished and a cancelled job', async () => {
    const { wrapper } = await mountNextRuns([
      job('a', 'sync', '5m', inMinutes(3)),
      job('b', 'seed', '1s', inMinutes(1), 'finished'),
      job('c', 'import', '15m', inMinutes(2), 'cancelled'),
    ])

    expect(rows(wrapper)).toHaveLength(1)
  })

  it('leads each job to its page, what else is in the address stays', async () => {
    const { wrapper, router } = await mountNextRuns([job('a', 'sync', '5m', inMinutes(3))])

    expect(rows(wrapper)[0].get('a').attributes('href')).toBe(router.resolve({ name: 'jobs', query: { refresh: '5', entry: 'a' } }).href)
  })

  it('says that nothing is scheduled when no job has a next run', async () => {
    const { wrapper } = await mountNextRuns([job('b', 'seed', '1s', undefined, 'finished')])

    expect(wrapper.find('ul').exists()).toBe(false)
    expect(wrapper.get('p').text()).toBe('Nothing is scheduled.')
  })
})
