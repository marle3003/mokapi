import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { MockEvent } from '@/test-support/dashboard-api'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the request and response of a handler are shown through SourceView, which pulls in ace
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let HttpTrace: typeof import('./HttpTrace.vue').default
let events: MockEvent[]

// POST /books with handlers without changes (e2e/mocks/http.ts) and a second request with a trace
const booksIdle = 'dd000004-0000-4000-8000-000000000004'
const booksPost = 'dd000011-0000-4000-8000-000000000011'

const eventOf = (id: string) => events.find(e => e.id === id) as MockEvent

describe('HttpTrace', () => {
  beforeEach(async () => {
    vi.resetModules()
    ;({ events } = await import('@/test-support/http-dashboard-api'))
    HttpTrace = (await import('./HttpTrace.vue')).default
  })

  afterEach(() => vi.unstubAllGlobals())

  it('collapses groups and request/response again when another request is shown', async () => {
    const wrapper = mount(HttpTrace, { props: { event: eventOf(booksIdle) } })
    await wrapper.get('li[data-kind="unchanged-handlers"] button').trigger('click')
    await wrapper.get('li[data-kind="handler"] button').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('li[data-kind="unchanged-handlers"] button[aria-expanded="true"]')).toHaveLength(1)
    expect(wrapper.findAll('.accordion pre').length).toBeGreaterThan(0)

    await wrapper.setProps({ event: eventOf(booksPost) })
    await wrapper.setProps({ event: eventOf(booksIdle) })

    expect(wrapper.findAll('li[data-kind="unchanged-handlers"] button[aria-expanded="true"]')).toHaveLength(0)
    expect(wrapper.findAll('button[aria-expanded="true"]')).toHaveLength(0)
    expect(wrapper.findAll('.accordion pre')).toHaveLength(0)
  })
})
