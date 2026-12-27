import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref, type Ref } from 'vue'
import { mount } from '@vue/test-utils'
import type { EventQuery } from '@/types/dashboard'

const getEvents = vi.fn()

vi.mock('vue-router', async importOriginal => ({ ...await importOriginal<typeof import('vue-router')>(), useRoute: () => ({ query: { refresh: '20' } }) }))
vi.mock('@/composables/dashboard', async importOriginal => ({
  ...await importOriginal<typeof import('@/composables/dashboard')>(),
  useDashboard: () => ({ dashboard: ref({ getEvents }), getMode: () => 'live' }),
}))

import { runBarsSize } from './job'
import { useLogPause } from './log-pause'
import { useJobRuns } from './use-job-runs'

interface Request {
  query: EventQuery
  data: Ref<unknown>
  isLoading: Ref<boolean>
  hasData: Ref<boolean>
  error: Ref<string | null>
  refresh: ReturnType<typeof vi.fn>
  close: ReturnType<typeof vi.fn>
}

let requests: Request[]

const run = (id: string, runs: number, logs: { level: string, message: string }[] = []) => ({
  id, time: '2025-05-01T09:00:00Z', traits: { namespace: 'job', name: 'sync', jobId: 'f-0' }, data: { runs, logs, tags: { name: 'sync' } },
})

function answer(request: Request, total: number, items: unknown[] = []) {
  request.data.value = { items, total, page: 1, size: runBarsSize }
  request.isLoading.value = false
  request.hasData.value = true
}

function mountRuns(job = ref({ id: 'f-0', name: 'sync' }), pause = useLogPause()) {
  let runs!: ReturnType<typeof useJobRuns>
  mount(defineComponent({
    setup() {
      runs = useJobRuns(() => job.value, pause)
      return () => null
    },
  }))
  return { runs, job, pause }
}

describe('useJobRuns', () => {
  beforeEach(() => {
    requests = []
    getEvents.mockReset()
    getEvents.mockImplementation((query: EventQuery) => {
      const request: Request = {
        query, data: ref(null), isLoading: ref(true), hasData: ref(false), error: ref(null), refresh: vi.fn(), close: vi.fn(),
      }
      requests.push(request)
      return request
    })
  })

  it('asks for the newest runs of the job, by its id and name, without Only failed', () => {
    mountRuns()

    expect(requests).toHaveLength(1)
    expect(requests[0].query).toEqual({
      labels: [{ name: 'namespace', value: 'job' }, { name: 'jobId', value: 'f-0' }, { name: 'name', value: 'sync' }],
      page: 1,
      size: runBarsSize,
    })
    expect(runBarsSize).toBe(25)
  })

  it('has nothing until the runs have arrived, a run that is not there yet is not "not run yet"', () => {
    const { runs } = mountRuns()

    expect(runs.settled.value).toBe(false)
    expect(runs.total.value).toBeUndefined()
    expect(runs.bars.value).toBeUndefined()
  })

  it('shows the runs as bars, the number of kept runs and the newest run', async () => {
    const { runs } = mountRuns()

    answer(requests[0], 40, [run('r3', 40), run('r2', 39, [{ level: 'error', message: 'boom' }]), run('r1', 38)])
    await nextTick()

    expect(runs.settled.value).toBe(true)
    expect(runs.total.value).toBe(40)
    expect(runs.events.value.map(event => event.id)).toEqual(['r3', 'r2', 'r1'])
    expect(runs.bars.value!.bars.map(bar => [bar.id, bar.status])).toEqual([['r1', 'Success'], ['r2', 'Error'], ['r3', 'Success']])
    expect(runs.bars.value!.label).toBe('1 of the last 3 runs failed')
  })

  it('has no bars below two runs, but knows how many are kept', async () => {
    const { runs } = mountRuns()

    answer(requests[0], 1, [run('r1', 1)])
    await nextTick()

    expect(runs.bars.value).toBeUndefined()
    expect(runs.total.value).toBe(1)
  })

  it('is settled when the request failed, the log tells why', async () => {
    const { runs } = mountRuns()

    requests[0].error.value = 'boom'
    await nextTick()

    expect(runs.settled.value).toBe(true)
    expect(runs.total.value).toBeUndefined()
  })

  it('keeps the runs on screen while a reload fails', async () => {
    const { runs } = mountRuns()
    answer(requests[0], 2, [run('r2', 2), run('r1', 1)])

    requests[0].error.value = 'boom'
    await nextTick()

    expect(runs.total.value).toBe(2)
    expect(runs.bars.value).toBeDefined()
  })

  it('stands still with the pause it shares with the log', async () => {
    const { runs, pause } = mountRuns()
    answer(requests[0], 2, [run('r2', 2), run('r1', 1)])
    await nextTick()

    pause.toggle()
    await nextTick()

    expect(requests[0].close).toHaveBeenCalled()
    expect(requests).toHaveLength(1)
    expect(runs.bars.value!.bars).toHaveLength(2)
  })
})
