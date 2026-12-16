import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import CompareTool from './CompareTool.vue'
import { featureRows } from './compare/types'
import { compareTools, findCompareTool } from '@/composables/compare-tools'

async function mountTool(id: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/compare', component: { template: '<div />' } },
      { path: '/compare/:tool', name: 'compare-tool', component: CompareTool },
    ],
  })
  await router.push(`/compare/${id}`)
  const wrapper = mount(CompareTool, { global: { plugins: [router], stubs: { Footer: true } } })
  await flushPromises()
  return { wrapper, router }
}

describe('CompareTool', () => {
  afterEach(() => {
    document.head.innerHTML = ''
  })

  it('shows the name in the h1 and the lead', async () => {
    const { wrapper } = await mountTool('wiremock')

    expect(wrapper.find('h1').text()).toBe('Mokapi vs WireMock')
    expect(wrapper.find('.lead').text()).toContain('WireMock alternative')
  })

  it('has the sections in order', async () => {
    const { wrapper } = await mountTool('wiremock')

    expect(wrapper.findAll('h2').map((h) => h.text())).toEqual([
      'Short answer',
      'Feature comparison',
      'Migrating from WireMock',
      'Frequently asked questions',
      'More comparisons',
    ])
  })

  it('has a row for every feature', async () => {
    const { wrapper } = await mountTool('wiremock')

    expect(wrapper.findAll('tbody tr')).toHaveLength(featureRows.length)
    expect(wrapper.find('tbody tr').text()).toContain('Protocols')
  })

  it('shows when the claims were checked', async () => {
    const { wrapper } = await mountTool('wiremock')

    expect(wrapper.text()).toContain('Last checked: December 2026')
  })

  it('links to the other four comparisons and to /compare', async () => {
    const { wrapper, router } = await mountTool('wiremock')

    const hrefs = wrapper.findAll('a').map((a) => a.attributes('href'))
    for (const tool of compareTools.filter((t) => t.id !== 'wiremock')) {
      expect(hrefs).toContain(router.resolve(`/compare/${tool.id}`).href)
    }
    expect(hrefs).not.toContain('/compare/wiremock')
    expect(hrefs).toContain('/compare')
  })

  it('sets title, description and canonical URL', async () => {
    await mountTool('prism')

    expect(document.title).toBe(findCompareTool('prism')!.meta.title)
    expect(document.head.querySelector('link[rel="canonical"]')?.getAttribute('href')).toBe('https://mokapi.io/compare/prism')
  })
})
