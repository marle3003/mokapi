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

// POST of the overridden operation: the override replaced the 404 of a handler with 503, and a
// request where a handler started a stream
const overridden = '0e000020-0000-4000-8000-000000000002'
const overrideSkipped = '0e000010-0000-4000-8000-000000000001'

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

  describe('playground script', () => {
    const handlers = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('li[data-kind="handler"]')

    it('names the handler of a playground script by its URL and marks it with a badge', () => {
      const wrapper = mount(HttpTrace, { props: { event: eventOf(booksPost) } })

      const audit = handlers(wrapper).find(li => li.text().includes('"audit"'))!
      expect(audit.get('.summary').text()).toContain('playground:/audit.ts · "audit"')
      expect(audit.findAll('.badge').map(badge => badge.text())).toEqual(['playground'])
    })

    it('marks no other handler', () => {
      const wrapper = mount(HttpTrace, { props: { event: eventOf(booksPost) } })

      const others = handlers(wrapper).filter(li => !li.text().includes('"audit"'))
      expect(others).not.toHaveLength(0)
      expect(others.flatMap(li => li.findAll('.badge'))).toHaveLength(0)
    })
  })

  describe('override step', () => {
    const overrideStep = (wrapper: ReturnType<typeof mount>) => wrapper.get('li[data-kind="override"]')

    it('lists status code and data changes in a compact trace without a diff', () => {
      const wrapper = mount(HttpTrace, { props: { event: eventOf(overridden), compact: true } })

      const step = overrideStep(wrapper)
      expect(step.findAll('.summary > span').map(span => span.text())).toEqual(['Override', '503 after 2000 ms'])
      expect(step.findAll('.changes li').map(li => li.text())).toEqual(['statusCode 404 → 503', 'data: 1 change'])
      expect(step.find('pre.diff').exists()).toBe(false)
    })

    it('shows the response before and after the override as a diff in the full view', () => {
      const wrapper = mount(HttpTrace, { props: { event: eventOf(overridden) } })

      const diff = overrideStep(wrapper).get('pre.diff').text()
      expect(diff).toContain('"statusCode": 404')
      expect(diff).toContain('"statusCode": 503')
      expect(diff).toContain('"message": "unavailable"')
      expect(overrideStep(wrapper).find('.changes').exists()).toBe(false)
      expect(overrideStep(wrapper).get('pre.diff').attributes('aria-label')).toBe('Response changes')
    })

    it('has no action, logs or Show request/response', () => {
      const wrapper = mount(HttpTrace, { props: { event: eventOf(overridden) } })

      expect(overrideStep(wrapper).find('button').exists()).toBe(false)
    })

    it('says that the override was not applied after a stream', () => {
      const wrapper = mount(HttpTrace, { props: { event: eventOf(overrideSkipped), compact: true } })

      const step = overrideStep(wrapper)
      expect(step.findAll('.summary > span').map(span => span.text())).toEqual(['Override', 'not applied: a handler started a stream'])
      expect(step.find('.changes').exists()).toBe(false)

      const full = overrideStep(mount(HttpTrace, { props: { event: eventOf(overrideSkipped) } }))
      expect(full.findAll('.summary > span').map(span => span.text())).toEqual(['Override', 'not applied: a handler started a stream'])
      expect(full.find('pre.diff').exists()).toBe(false)
    })
  })
})
