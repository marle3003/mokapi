import type { VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { loadSystemDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

let api: typeof import('@/test-support/system-dashboard-api')
let SystemHeader: typeof import('./SystemHeader.vue').default

const mounted: VueWrapper[] = []

async function mountHeader(props: Record<string, unknown> = {}, location = '/system/startup') {
  const { wrapper } = await api.mountAt(SystemHeader, props, location)
  mounted.push(wrapper)
  return wrapper
}

describe('SystemHeader', () => {
  beforeEach(async () => {
    api = await loadSystemDashboard()
    SystemHeader = (await import('./SystemHeader.vue')).default
  })

  afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    resetDashboard()
  })

  it('has the title System, which leads to the overview and keeps the refresh interval', async () => {
    const header = await mountHeader({}, '/system/stores/default?refresh=20')

    const title = header.get('h2 a')
    expect(title.text()).toBe('System')
    expect(title.attributes('href')).toBe('/system?refresh=20')
  })

  it('tells how long Mokapi runs, with the date it started on as a tooltip', async () => {
    const header = await mountHeader({ uptime: { text: '3 days', since: '2026-12-25 09:02:11' } })

    expect(text(header.get('.system-uptime').element)).toBe('Up 3 days')
    expect(header.get('.system-uptime').attributes('title')).toBe('Started 2026-12-25 09:02:11')
  })

  it('leaves the uptime out until the metrics have arrived', async () => {
    const header = await mountHeader()

    expect(header.find('.system-uptime').exists()).toBe(false)
  })

  it('tells the time of the last load', async () => {
    const header = await mountHeader({ loadedAt: new Date(2026, 11, 28, 10, 14, 32) })

    expect(text(header.get('.system-loaded').element)).toBe('Loaded 10:14:32')
  })

  it('says nothing about a load before the first answer, and still has Refresh', async () => {
    const header = await mountHeader()

    expect(header.find('.system-loaded').exists()).toBe(false)
    expect(header.get('button').text()).toBe('Refresh')
  })

  it('asks for a refresh with the button', async () => {
    const header = await mountHeader()

    await header.get('button').trigger('click')

    expect(header.emitted('refresh')).toHaveLength(1)
  })
})
