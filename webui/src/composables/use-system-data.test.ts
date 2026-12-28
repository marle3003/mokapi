import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, ref } from 'vue'
import { answerBefore, requestCount } from '@/test-support/dashboard-api'
import { loadSystemDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'

let api: typeof import('@/test-support/system-dashboard-api')
let useSystemData: typeof import('./use-system-data').useSystemData

// The composable of a view that shows the data of its open tab, mounted with the state of the tab in a ref.
function mountData(open = ref(true)) {
  let result!: ReturnType<typeof useSystemData<SystemMemory>>
  const wrapper = mount(defineComponent({
    setup() {
      result = useSystemData<SystemMemory>(open, dashboard => dashboard.getSystemMemory())
      return () => null
    },
  }))
  return { wrapper, open, result: () => result }
}

const failing = () => new Response('boom', { status: 500, statusText: 'Internal Server Error' })

describe('useSystemData', () => {
  beforeEach(async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    api = await loadSystemDashboard()
    useSystemData = (await import('./use-system-data')).useSystemData
  })

  afterEach(() => {
    vi.useRealTimers()
    resetDashboard()
  })

  it('asks for the data when the tab is open, and says loading until it has arrived', async () => {
    const { result } = mountData()
    expect(result().loadState.value).toEqual({ status: 'loading' })

    await flushPromises()

    expect(result().loadState.value).toEqual({ status: 'ready' })
    expect(result().data.value?.go.heap).toBe(api.systemMemory().go.heap)
    expect(requestCount('/api/system/memory')).toBe(1)
  })

  it('asks for nothing while the tab is closed, and for the data once it is opened', async () => {
    const { open, result } = mountData(ref(false))
    await flushPromises()
    expect(requestCount('/api/system/memory')).toBe(0)
    expect(result().data.value).toBeNull()

    open.value = true
    await flushPromises()

    expect(requestCount('/api/system/memory')).toBe(1)
    expect(result().data.value).not.toBeNull()
  })

  it('forgets the data of a tab that was left and loads it again when the user comes back', async () => {
    const { open, result } = mountData()
    await flushPromises()

    open.value = false
    await flushPromises()
    expect(result().data.value).toBeNull()
    expect(result().loadedAt.value).toBeUndefined()

    open.value = true
    await flushPromises()

    expect(requestCount('/api/system/memory')).toBe(2)
  })

  it('tells the time of the answer, which is later after a refresh', async () => {
    vi.setSystemTime(new Date('2026-12-28T10:14:32'))
    const { result } = mountData()
    await flushPromises()
    expect(result().loadedAt.value).toEqual(new Date('2026-12-28T10:14:32'))

    vi.setSystemTime(new Date('2026-12-28T10:20:00'))
    result().retry()
    await flushPromises()

    expect(result().loadedAt.value).toEqual(new Date('2026-12-28T10:20:00'))
  })

  it('says why it failed and has no data when the first request fails', async () => {
    answerBefore(url => url.pathname === '/api/system/memory' ? failing() : undefined)
    const { result } = mountData()
    await flushPromises()

    expect(result().loadState.value).toMatchObject({ status: 'failed' })
    expect(result().data.value).toBeNull()
    expect(result().loadedAt.value).toBeUndefined()
  })

  it('keeps the old data and its time when a refresh fails', async () => {
    vi.setSystemTime(new Date('2026-12-28T10:14:32'))
    const { result } = mountData()
    await flushPromises()
    let fail = true
    answerBefore(url => url.pathname === '/api/system/memory' && fail ? failing() : undefined)

    vi.setSystemTime(new Date('2026-12-28T10:20:00'))
    result().retry()
    await flushPromises()

    expect(result().loadState.value).toMatchObject({ status: 'failed' })
    expect(result().data.value).not.toBeNull()
    expect(result().loadedAt.value).toEqual(new Date('2026-12-28T10:14:32'))

    fail = false
    result().retry()
    await flushPromises()
    expect(result().loadState.value).toEqual({ status: 'ready' })
  })

  it('does nothing when asked to retry without an open tab', async () => {
    const { result } = mountData(ref(false))

    expect(() => result().retry()).not.toThrow()
  })
})
