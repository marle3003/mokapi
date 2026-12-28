import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/job-dashboard-api')
let Configs: typeof import('./Configs.vue').default

// The configs of the job mock (e2e/mocks/jobs.ts): two scripts from files and one from the playground
const playgroundId = '5d8e2c71-3b0a-4f6e-9c14-7a2b6e0d1f35'

describe('Configs', () => {
  beforeEach(async () => {
    api = await loadJobDashboard()
    Configs = (await import('./Configs.vue')).default
  })

  afterEach(resetDashboard)

  async function mountConfigs() {
    const { wrapper, router } = await api.mountAt(Configs, { configs: Object.values(api.configs) })
    const rows = wrapper.findAll('tbody tr')
    return { rows, router, row: (url: string) => rows.find(r => text(r.get('td').element)!.startsWith(url))! }
  }

  it('marks the config of a playground script with a badge and links to its page', async () => {
    const { row, router } = await mountConfigs()

    const playground = row('playground:/orders.ts')
    expect(text(playground.get('td').element)).toBe('playground:/orders.ts playground')
    expect(playground.get('td .badge').text()).toBe('playground')
    expect(playground.get('a').attributes('href')).toBe(router.resolve({ name: 'config', params: { id: playgroundId } }).href)
  })

  // the API leaves the field out for a service without files
  it.each([undefined, null])('has no rows and asks for no files if the service sends %s', async configs => {
    const fetch = vi.spyOn(globalThis, 'fetch')
    const { wrapper } = await api.mountAt(Configs, { configs })

    expect(wrapper.findAll('tbody tr')).toHaveLength(0)
    expect(fetch).not.toHaveBeenCalled()
  })

  it('shows the config of a file without a badge', async () => {
    const { rows, row } = await mountConfigs()

    expect(rows).toHaveLength(3)
    expect(text(row('file://cron.js').get('td').element)).toBe('file://cron.js')
    expect(row('file://cron.js').find('.badge').exists()).toBe(false)
  })
})
