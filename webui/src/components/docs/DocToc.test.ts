import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import DocToc from './DocToc.vue'

enableAutoUnmount(afterEach)
afterEach(() => {
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

// The page fits the window: nothing scrolls, all headings stay where they are and the first one is the current one.
async function mountToc() {
  document.body.innerHTML = '<h2 id="one">One</h2><h2 id="two">Two</h2><h2 id="three">Three</h2>'
  const tops: Record<string, number> = { one: 0, two: 200, three: 400 }
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
    return { top: tops[this.id] ?? 0, bottom: 0 } as DOMRect
  })
  vi.spyOn(window, 'getComputedStyle').mockReturnValue({ scrollMarginTop: '0px' } as CSSStyleDeclaration)

  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/docs', component: { template: '<div />' } }] })
  await router.push('/docs')
  const headings = ['one', 'two', 'three'].map((id) => ({ id, text: id, level: 2 as const }))
  const wrapper = mount(DocToc, { props: { headings }, global: { plugins: [router] } })
  await flushPromises()
  return { router, marked: () => wrapper.findAll('[aria-current="location"]').map((entry) => entry.text()) }
}

describe('DocToc', () => {
  it('marks the entry of a new hash, and without a hash the current section again', async () => {
    const { router, marked } = await mountToc()
    expect(marked()).toEqual(['one'])

    await router.push('/docs#three')
    await flushPromises()
    expect(marked()).toEqual(['three'])

    // Back to the address without a hash
    await router.push('/docs')
    await flushPromises()
    expect(marked()).toEqual(['one'])
  })
})
