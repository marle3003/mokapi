import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref, shallowReactive } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

const events = ref<unknown>(null)
const isLoading = ref(true)
const getEvents = vi.fn()

vi.mock('@/composables/dashboard', () => ({
  useDashboard: () => ({ dashboard: ref({ getEvents }), getMode: () => 'live' }),
  getRouteName: (name: string) => ref(name),
}))
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

import { jobLogLabels, useJobLog, type JobLogProps } from './use-job-log'
import { provideLogRole, type LogRole } from './log-role'
import { useLogPause } from './log-pause'
import { runBars } from './job'
import { describeOnlyFailed } from '@/test-support/event-requests'

function jobEvent(id: string, name: string) {
  return { id, traits: { namespace: 'job', name } }
}

describe('jobLogLabels', () => {
  it('asks for the runs of all jobs', () => {
    expect(jobLogLabels()).toEqual([{ name: 'namespace', value: 'job' }])
  })

  it('asks for the runs of one job by its id and name', () => {
    expect(jobLogLabels({ id: 'shared-a.js-0', name: 'every' })).toEqual([
      { name: 'namespace', value: 'job' },
      { name: 'jobId', value: 'shared-a.js-0' },
      { name: 'name', value: 'every' },
    ])
  })
})

describe('useJobLog', () => {
  let router: Router
  let wrapper: VueWrapper
  let log: ReturnType<typeof useJobLog>
  let table: HTMLElement

  const namespaceLabel = { name: 'namespace', value: 'job' }

  async function mountLog(url = '/log') {
    await router.push(url)
    table = document.createElement('table')
    wrapper = mount(defineComponent({
      setup() {
        log = useJobLog(ref(table))
        return () => null
      },
    }), { global: { plugins: [router] } })
  }

  function lastLabels(): Label[] {
    const calls = getEvents.mock.calls
    return calls[calls.length - 1][0].labels
  }

  beforeEach(() => {
    localStorage.clear()
    events.value = { items: [jobEvent('a', 'every'), jobEvent('b', 'cron'), jobEvent('c', 'every')], total: 3 }
    isLoading.value = false
    vi.clearAllMocks()
    getEvents.mockImplementation(() => ({ data: events, isLoading, close: vi.fn() }))
    router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/log', component: { template: '<div/>' } },
        { path: '/jobs', name: 'jobs', component: { template: '<div/>' } },
      ],
    })
  })
  afterEach(() => wrapper.unmount())

  it('asks for the runs of jobs', async () => {
    await mountLog()

    expect(lastLabels()).toEqual([namespaceLabel])
    expect(log.events.value.map(e => e.id)).toEqual(['a', 'b', 'c'])
  })

  it('adds the filter of the user to the labels and asks again when it changes', async () => {
    await mountLog()

    log.filter.name = 'cron'
    await nextTick()

    expect(lastLabels()).toEqual([namespaceLabel, { name: 'name', value: 'cron' }])
  })

  it('saves the filter under job-jobs-filter', async () => {
    await mountLog()

    log.filter.name = 'cron'
    await nextTick()

    expect(JSON.parse(localStorage.getItem('job-jobs-filter')!)).toEqual({ name: 'cron', failed: false })
  })

  it('restores the saved filter', async () => {
    localStorage.setItem('job-jobs-filter', JSON.stringify({ name: 'cron' }))

    await mountLog()

    expect(log.filter.name).toBe('cron')
    expect(lastLabels()).toContainEqual({ name: 'name', value: 'cron' })
  })

  describe('suggestions', () => {
    it('are the unique names of the loaded rows, sorted', async () => {
      await mountLog()

      expect(log.suggestions.value).toEqual(['cron', 'every'])
    })

    it('are empty without rows', async () => {
      events.value = null

      await mountLog()

      expect(log.suggestions.value).toEqual([])
    })
  })

  describeOnlyFailed(getEvents, {
    mountLog: async () => {
      await mountLog()
      return log
    },
    narrow: l => {
      l.filter.name = 'cron'
      return { name: 'name', value: 'cron' }
    },
  })

  describe('selection', () => {
    it('reads the selected run from the address', async () => {
      await mountLog('/log?job=b')

      expect(log.selectedId.value).toBe('b')
    })

    it('lets Escape close the open filter popover before the selection', async () => {
      await mountLog('/log?job=b')
      log.editingFilter.value = 'name'

      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
      await nextTick()

      expect(log.editingFilter.value).toBeUndefined()
      expect(log.selectedId.value).toBe('b')
    })

    it('moves the selection with the arrow keys over the rows of the page', async () => {
      await mountLog('/log?job=a')

      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', cancelable: true }))
      await vi.waitFor(() => expect(log.selectedId.value).toBe('b'))
    })
  })

  // the log in the frame of the Jobs page, see `LogRole`
  describe('of one job, in the frame', () => {
    const every = { id: 'shared-a.js-0', name: 'every' }
    let props: JobLogProps

    async function mountInFrame(role: LogRole | undefined, url: string, given: JobLogProps = { job: every }) {
      await router.push(url)
      // like the props of a component
      props = shallowReactive(given)
      table = document.createElement('table')
      wrapper = mount(defineComponent({
        setup() {
          provideLogRole(role)
          return () => h(defineComponent({
            setup() {
              log = useJobLog(ref(table), () => props)
              return () => null
            },
          }))
        },
      }), { global: { plugins: [router] } })
    }

    it('asks for the runs of the job, whatever name filter is saved', async () => {
      localStorage.setItem('job-jobs-filter', JSON.stringify({ name: 'cron' }))

      await mountInFrame(undefined, '/jobs?entry=shared-a.js-0')

      expect(lastLabels()).toEqual([namespaceLabel, { name: 'jobId', value: 'shared-a.js-0' }, { name: 'name', value: 'every' }])
      expect(log.context.value).toEqual({ jobName: 'every' })
    })

    it('asks for the runs of all jobs again, and for the saved name, when there is no job any more', async () => {
      localStorage.setItem('job-jobs-filter', JSON.stringify({ name: 'cron' }))
      await mountInFrame(undefined, '/jobs?entry=shared-a.js-0')

      props.job = undefined
      await nextTick()

      expect(lastLabels()).toEqual([namespaceLabel, { name: 'name', value: 'cron' }])
    })

    it('shares Only failed with every job: one saved filter', async () => {
      await mountInFrame(undefined, '/jobs?entry=shared-a.js-0')

      log.filter.failed = true
      await nextTick()

      expect(JSON.parse(localStorage.getItem('job-jobs-filter')!)).toEqual({ name: '', failed: true })
      expect(getEvents.mock.calls[getEvents.mock.calls.length - 1][0].failed).toBe(true)
    })

    describe('the chip', () => {
      it('is Job: <name> for the log on the left', async () => {
        await mountInFrame('owner', '/jobs?entry=shared-a.js-0&job=r1#tab-runs')

        expect(log.entry.value).toBe('Job: every')
      })

      it.each([['the log in the job', 'opener' as const], ['a log without a role', undefined]])('is not for %s', async (_, role) => {
        await mountInFrame(role, '/jobs?entry=shared-a.js-0')

        expect(log.entry.value).toBeUndefined()
      })

      it('is not there for the runs of all jobs', async () => {
        await mountInFrame('owner', '/jobs#tab-runs', {})

        expect(log.entry.value).toBeUndefined()
      })

      it('can be removed: the same page without the job, the selected run and the other parameters stay', async () => {
        await mountInFrame('owner', '/jobs?entry=shared-a.js-0&job=r1&refresh=5#tab-runs')
        const steps = router.options.history.state.position as number

        await log.removeEntry()

        expect(router.currentRoute.value.fullPath).toBe('/jobs?job=r1&refresh=5#tab-runs')
        // replaced, so that Back leads to where the user came from
        expect(router.options.history.state.position).toBe(steps)
        expect(router.options.history.state).toMatchObject({ dashboardTab: 7 })
      })
    })

    describe('the way back from a run', () => {
      it('leads to the job, always', async () => {
        await mountInFrame('owner', '/jobs?entry=shared-a.js-0&job=r1')

        expect(log.back.value).toBe('every')
        expect(log.backNarrowOnly.value).toBe(false)
      })

      it('leads to the runs, below 760 px only, if no job filters the log', async () => {
        await mountInFrame('owner', '/jobs?job=r1', {})

        expect(log.back.value).toBe('Runs')
        expect(log.backNarrowOnly.value).toBe(true)
      })

      it('leads to the runs, always, in the docked panel of a page without a frame', async () => {
        await mountInFrame(undefined, '/jobs?job=r1', {})

        expect(log.back.value).toBe('Runs')
        expect(log.backNarrowOnly.value).toBe(false)
      })
    })

    describe('rows', () => {
      it('have one line in the job and two lines elsewhere', async () => {
        await mountInFrame('opener', '/jobs?entry=shared-a.js-0')
        expect(log.oneLine).toBe(true)
        wrapper.unmount()

        await mountInFrame('owner', '/jobs?entry=shared-a.js-0&job=r1')
        expect(log.oneLine).toBe(false)
        wrapper.unmount()

        await mountInFrame(undefined, '/jobs')
        expect(log.oneLine).toBe(false)
      })
    })

    describe('the pause of the job', () => {
      it('is the one it is given, so that what is beside the log stands still with it', async () => {
        const pause = useLogPause()
        await mountInFrame('opener', '/jobs?entry=shared-a.js-0', { job: every, pause })

        pause.toggle()

        expect(log.paused.value).toBe(true)
        log.togglePause()
        expect(pause.paused.value).toBe(false)
      })

      it('is its own without one', async () => {
        await mountInFrame('opener', '/jobs?entry=shared-a.js-0')

        log.togglePause()

        expect(log.paused.value).toBe(true)
      })
    })

    describe('the saved filter while the run is open', () => {
      it('is taken over by the log in the job when the run is closed', async () => {
        await mountInFrame('opener', '/jobs?entry=shared-a.js-0&job=r1')
        expect(log.filter.failed).toBe(false)
        localStorage.setItem('job-jobs-filter', JSON.stringify({ name: '', failed: true }))

        await router.replace('/jobs?entry=shared-a.js-0')
        await nextTick()

        expect(log.filter.failed).toBe(true)
      })
    })

    describe('a bar', () => {
      // r1 is the newest of 6 runs, r2 failed; the log shows 2 runs per page
      const bars = () => runBars(
        Array.from({ length: 6 }, (_, i) => ({
          id: `r${i + 1}`, time: '2025-05-01T09:00:00Z', traits: { namespace: 'job' },
          data: { runs: 6 - i, logs: [], ...(i === 1 && { error: { message: 'boom' } }) },
        })) as unknown as ServiceEvent[],
        () => '',
      )!.bars
      const step = () => router.options.history.state as Record<string, unknown>

      async function mountWithPageSize(size: number) {
        localStorage.setItem('page_size', String(size))
        await mountInFrame('opener', '/jobs?entry=shared-a.js-0&refresh=5')
      }

      it('opens its run on the page of the log that holds it', async () => {
        await mountWithPageSize(2)

        await log.openBar(bars(), 'r6')

        expect(router.currentRoute.value.fullPath).toBe('/jobs?entry=shared-a.js-0&refresh=5&job=r6')
        expect(step()).toMatchObject({ logPage: 3, dashboardTab: 7 })
      })

      it('switches Only failed off first if its run did not fail, and the log on the left then loads that filter', async () => {
        await mountWithPageSize(2)
        log.filter.failed = true
        await nextTick()

        await log.openBar(bars(), 'r6')

        expect(log.filter.failed).toBe(false)
        expect(JSON.parse(localStorage.getItem('job-jobs-filter')!).failed).toBe(false)
        expect(step()).toMatchObject({ logPage: 3 })
      })

      it('keeps Only failed if its run failed, and opens the page among the failed runs', async () => {
        await mountWithPageSize(1)
        log.filter.failed = true
        await nextTick()

        await log.openBar(bars(), 'r2')

        expect(log.filter.failed).toBe(true)
        expect(step()).toMatchObject({ logPage: 1 })
      })
    })
  })
})
