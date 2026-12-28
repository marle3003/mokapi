import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { answerBefore } from '@/test-support/dashboard-api'
import { loadSystemDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'

let api: typeof import('@/test-support/system-dashboard-api')
let useSystemUptime: typeof import('./use-system-uptime').useSystemUptime

function mountUptime() {
  let uptime!: ReturnType<typeof useSystemUptime>
  mount(defineComponent({ setup() { uptime = useSystemUptime(); return () => null } }))
  return () => uptime.value
}

describe('useSystemUptime', () => {
  beforeEach(async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
    api = await loadSystemDashboard()
    useSystemUptime = (await import('./use-system-uptime')).useSystemUptime
  })

  afterEach(() => {
    vi.useRealTimers()
    resetDashboard()
  })

  it('is missing until the metrics have arrived, then tells the length of time and the start', async () => {
    const uptime = mountUptime()
    expect(uptime()).toBeUndefined()

    await flushPromises()

    expect(uptime()).toEqual({ text: '3 days', since: expect.stringMatching(/^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d$/) })
    expect(api.startedSecondsAgo).toBe(3 * 24 * 3600)
  })

  it('writes the length of time again while the page is open', async () => {
    const uptime = mountUptime()
    await flushPromises()
    expect(uptime()!.text).toBe('3 days')

    vi.setSystemTime(Date.now() + 2 * 24 * 3600 * 1000)
    await vi.advanceTimersByTimeAsync(60_000)

    expect(uptime()!.text).toBe('5 days')
  })

  it('stays missing if the metrics have no start time', async () => {
    answerBefore(url => url.pathname === '/api/metrics/app' ? new Response('[]', { headers: { 'content-type': 'application/json' } }) : undefined)
    const uptime = mountUptime()

    await flushPromises()

    expect(uptime()).toBeUndefined()
  })
})
