import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { countdownSeconds, withClock } from '@/test-support/countdown'
import { text } from '@/test-support/dom-queries'
import JobList from './JobList.vue'

vi.mock('@/composables/dashboard', async importOriginal => ({
  ...await importOriginal<typeof import('@/composables/dashboard')>(),
  getRouteName: (name: string) => ({ value: name }),
}))
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

const inMinutes = (minutes: number) => new Date(Date.now() + minutes * 60000 + 500).toISOString()

function job(id: string, name: string, schedule: string, overrides: Partial<JobInfo> = {}): JobInfo {
  return { id, name, schedule, state: 'scheduled', nextRun: inMinutes(3), runs: 1, maxRuns: -1, tags: { name, file: 'jobs.js' }, ...overrides } as JobInfo
}
const failedRun = { eventId: 'e1', time: '2025-05-01T09:00:00Z', duration: 1, status: 'error' } as JobLastRun

const jobs = [
  job('a', 'cleanup', '30m'),
  job('b', 'cleanup', '24h', { tags: { name: 'cleanup', file: 'maintenance.js' } }),
  job('c', 'seed', '1s', { state: 'finished', nextRun: undefined, lastRun: failedRun }),
  job('d', 'import', '15m', { state: 'cancelled', nextRun: undefined }),
]

async function mountList(props: { jobs?: JobInfo[], current?: string, text?: string, onlyFailed?: boolean } = {}) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/jobs', name: 'jobs', component: { render: () => null } }] })
  await router.push('/jobs?refresh=5')
  const wrapper = mount(JobList, {
    props: { jobs, text: '', onlyFailed: false, 'onUpdate:text': (value: string) => wrapper.setProps({ text: value }), 'onUpdate:onlyFailed': (value: boolean) => wrapper.setProps({ onlyFailed: value }), ...props },
    global: { plugins: [router] },
    attachTo: document.body,
  })
  const rows = () => wrapper.findAll('a.entry-link')
  return { wrapper, router, rows }
}

describe('JobList', () => {
  it('lists one line per job with its name, schedule and what comes next', async () => {
    const { rows } = await mountList()

    expect(rows().map(row => text(row.get('.job-row-name').element))).toEqual(['cleanup', 'cleanup', 'seed', 'import'])
    expect(rows().map(row => text(row.get('.job-row-schedule').element))).toEqual(['30m', '24h', '1s', '15m'])
    expect(rows().map(row => text(row.get('.job-row-next').element))).toEqual([expect.stringMatching(/^in 3min \d+s$/), expect.stringMatching(/^in 3min \d+s$/), 'Finished', 'Cancelled'])
  })

  it('counts the next run down every second', () => withClock(async () => {
    const { rows } = await mountList()
    const next = () => text(rows()[0].get('.job-row-next').element)
    const before = countdownSeconds(next())

    await vi.advanceTimersByTimeAsync(2000)

    expect(countdownSeconds(next())).toBe(before - 2)
  }))

  it('says due once the time of the next run has come and no new data arrived', () => withClock(async () => {
    const soon = job('e', 'soon', '2s', { nextRun: new Date(Date.now() + 2000).toISOString() })
    const { rows } = await mountList({ jobs: [soon] })
    expect(text(rows()[0].get('.job-row-next').element)).toMatch(/^in \ds$/)

    await vi.advanceTimersByTimeAsync(4000)

    expect(text(rows()[0].get('.job-row-next').element)).toBe('due')
  }))

  it('says failed for a job whose last run failed', async () => {
    const { rows } = await mountList()

    expect(rows().map(row => row.find('.entry-failed').exists())).toEqual([false, false, true, false])
    expect(text(rows()[2].get('.entry-failed').element)).toBe('failed')
  })

  it('counts the failed jobs on Only failed, which lists only them', async () => {
    const { wrapper, rows } = await mountList()
    const button = () => wrapper.get('button.only-failed')
    expect(text(button().element)).toBe('Only failed 1')
    expect(button().attributes('aria-pressed')).toBe('false')

    await button().trigger('click')

    expect(button().attributes('aria-pressed')).toBe('true')
    expect(rows().map(row => text(row.get('.job-row-name').element))).toEqual(['seed'])
  })

  it('looks for the text in the name and in the script file, in any case', async () => {
    const { rows } = await mountList({ text: 'MAINT' })

    expect(rows().map(row => row.attributes('data-entry'))).toEqual(['b'])
  })

  it('says that nothing matches and clears the text filter and Only failed', async () => {
    const { wrapper, rows } = await mountList({ text: 'zzz', onlyFailed: true })

    expect(rows()).toHaveLength(0)
    expect(text(wrapper.get('h3').element)).toBe('Nothing matches the filter')

    await wrapper.get('.state-message button').trigger('click')

    expect(rows()).toHaveLength(4)
    expect(wrapper.get<HTMLInputElement>('input').element.value).toBe('')
    expect(wrapper.get('button.only-failed').attributes('aria-pressed')).toBe('false')
  })

  it('marks the job that the right side shows, also one of two with the same name', async () => {
    const { rows } = await mountList({ current: 'b' })

    expect(rows().map(row => row.attributes('aria-current'))).toEqual([undefined, 'page', undefined, undefined])
  })

  it('leads each job to its page by its id, what else is in the address stays', async () => {
    const { rows, router } = await mountList()

    expect(rows().map(row => row.attributes('href'))).toEqual(
      ['a', 'b', 'c', 'd'].map(id => router.resolve({ name: 'jobs', query: { refresh: '5', entry: id } }).href))
  })

  it('has one stop for the Tab key: the selected job, otherwise the first', async () => {
    const selected = await mountList({ current: 'c' })
    expect(selected.rows().map(row => row.attributes('tabindex'))).toEqual(['-1', '-1', '0', '-1'])

    const none = await mountList()
    expect(none.rows().map(row => row.attributes('tabindex'))).toEqual(['0', '-1', '-1', '-1'])
  })

  it('moves the focus with the arrow keys and remembers the focused job', async () => {
    const { wrapper, rows } = await mountList()
    const first = rows()[0].element as HTMLElement
    first.focus()

    await rows()[0].trigger('keydown', { key: 'ArrowDown' })

    expect(document.activeElement).toBe(rows()[1].element)
    const focused = wrapper.emitted('update:focused')!
    expect(focused[focused.length - 1]).toEqual(['b'])
  })
})
