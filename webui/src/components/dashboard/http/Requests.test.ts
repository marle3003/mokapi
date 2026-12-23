import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of a selected row needs source view and ace for its Event Handlers
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/http-dashboard-api')
let Requests: typeof import('./Requests.vue').default

// POST of the long path of the Petstore mock: its newest request got the override, the older one
// didn't because a handler started a stream (e2e/mocks/http.ts, `overrideEvents`)
const overriddenPath = '/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'

async function mountRequests() {
  const { wrapper } = await api.mountAt(Requests, { serviceName: 'Swagger Petstore', path: overriddenPath, method: 'POST' }, '/http/services/Swagger Petstore')
  return [...wrapper.element.querySelectorAll('table[data-testid="requests"] tbody tr')]
}

describe('Requests', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    // jsdom has no ResizeObserver, the URL column uses it to truncate
    vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
    Requests = (await import('./Requests.vue')).default
  })

  afterEach(resetDashboard)

  it('marks the request an override changed with an override badge', async () => {
    const [overridden] = await mountRequests()

    expect(overridden!.querySelector('.badge.override')?.textContent).toBe('override')
  })

  it('shows no override badge when the override was not applied', async () => {
    const [, skipped] = await mountRequests()

    expect(skipped).toBeDefined()
    expect(skipped!.querySelector('.badge.override')).toBeNull()
  })
})
