import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let http: typeof import('@/test-support/http-dashboard-api')
let ServiceOverview: typeof import('./ServiceOverview.vue').default

const petstore = () => http.apps.find(a => a.name === 'Swagger Petstore') as unknown as Service

async function mountOverview(props: Record<string, unknown> = {}) {
  const { wrapper } = await http.mountAt(ServiceOverview, { type: 'http', service: petstore(), ...props }, '/http/services/Swagger Petstore')
  await flushPromises()
  return wrapper
}

describe('ServiceOverview', () => {
  beforeEach(async () => {
    http = await loadHttpDashboard()
    ServiceOverview = (await import('./ServiceOverview.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the facts of the service, then its errors, then the last failures', async () => {
    const wrapper = await mountOverview({ errors: [{ message: 'schema of /pets is invalid' }] })

    const parts = wrapper.findAll('section').map(s => s.attributes('aria-label') ?? text(s.element.querySelector('h2')))
    expect(parts).toEqual(['Facts', 'Errors', 'Failed last'])
    expect(text(wrapper.get('[data-testid="service-version"]').element)).toBe(petstore().version)
  })

  it('has no Errors without errors of the specification', async () => {
    const wrapper = await mountOverview()

    expect(wrapper.findAll('h2').map(h => h.text())).toEqual(['Failed last'])
  })

  it('asks for the failures of the service in its type', async () => {
    const fetch = vi.spyOn(globalThis, 'fetch')
    await mountOverview()

    const asked = fetch.mock.calls.map(([input]) => new URL(String(input), 'http://localhost')).filter(url => url.pathname === '/api/events')
    expect(asked).toHaveLength(1)
    expect(asked[0].searchParams.get('failed')).toBe('true')
    expect(asked[0].searchParams.get('traits[name]')).toBe('Swagger Petstore')
    expect(asked[0].searchParams.get('traits[type]')).toBe('request')
  })
})
