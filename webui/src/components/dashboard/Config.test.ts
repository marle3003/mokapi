import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadHttpDashboard, loadJobDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { field, region, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/http-dashboard-api')
let Config: typeof import('./Config.vue').default

// The first config of the HTTP mock (e2e/mocks/http.ts): file://foo.json with the provider File and one reference.
const petstore = 'b6fea8ac-56c7-4e73-a9c0-6887640bdca8'

// The view gets the id and doesn't read it from the route, so the search can show a file beside its results: the route here is
// the log of a service.
async function mountConfig(id: string) {
  const { wrapper } = await api.mountAt(Config, { id }, '/http/log/Swagger%20Petstore')
  return wrapper
}

describe('Config', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    Config = (await import('./Config.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the URL, the provider and the time of the config of the id', async () => {
    const info = region((await mountConfig(petstore)).element, 'Info')

    expect(text(field(info, 'URL'))).toBe('file://foo.json')
    expect(text(field(info, 'Provider'))).toBe('File')
    expect(text(field(info, 'Last Modified'))).not.toBe('')
  })

  it('shows the content of the file', async () => {
    const content = region((await mountConfig(petstore)).element, 'Content')

    expect(text(content.querySelector('pre'))).toContain('"openapi": "3.0.0"')
  })

  it('lists the references of the config', async () => {
    const wrapper = await mountConfig(petstore)

    expect(text(wrapper.get('.card-title').element)).toBe('References')
    expect(text(wrapper.get('section[aria-labelledby="configs"]').element)).toContain('file://foo2.json')
  })

  it('says that the config is not found for an id the dashboard does not know', async () => {
    const wrapper = await mountConfig('unknown')

    expect(text(wrapper.element)).toBe('Config not found')
  })
})

describe('Config of a playground script', () => {
  let jobs: typeof import('@/test-support/job-dashboard-api')

  beforeEach(async () => {
    jobs = await loadJobDashboard()
    Config = (await import('./Config.vue')).default
  })

  afterEach(resetDashboard)

  it('shows its URL as the playground names it and marks it with a badge', async () => {
    const { wrapper } = await jobs.mountAt(Config, { id: '5d8e2c71-3b0a-4f6e-9c14-7a2b6e0d1f35' }, '/jobs')

    const url = field(region(wrapper.element, 'Info'), 'URL')!
    expect(text(url)).toBe('playground:/orders.ts playground')
    expect(text(url.querySelector('.badge'))).toBe('playground')
  })
})
