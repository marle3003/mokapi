import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type { Router } from 'vue-router'

// The bar shows what useTabs() holds, so the test uses the real useTabs() and the real router with its routes and titles.
// A tab bar in the browser measures its row: jsdom has no layout, so the width of the row is the one of the test.
const rowWidth = 1584

let wrapper: VueWrapper
let router: Router

async function mountBarAt(path: string) {
  vi.resetModules()
  localStorage.clear()
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
  vi.stubGlobal('scrollTo', vi.fn())
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(rowWidth)
  router = (await import('@/router')).default
  const { useTabs } = await import('@/composables/use-tabs')
  await router.push(path)
  const tabs = useTabs()
  const { default: TabBar } = await import('./TabBar.vue')
  wrapper = mount(TabBar, { global: { plugins: [router] } })
  return tabs
}

const tabItems = () => wrapper.findAll('.tab-item')
const labels = () => tabItems().map(t => t.get('.tab-title').text())
const activeLabels = () => wrapper.findAll('.tab-item.active').map(t => t.get('.tab-title').text())
const address = () => router.currentRoute.value.fullPath

async function openInNewTab(tabs: Awaited<ReturnType<typeof mountBarAt>>, path: string) {
  await tabs.openInNewTab(path)
  await flushPromises()
}

describe('TabBar', () => {
  afterEach(() => {
    wrapper.unmount()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  describe('several tabs with the same path', () => {
    async function overviewAndConfigsTwice() {
      const tabs = await mountBarAt('/dashboard')
      await openInNewTab(tabs, '/dashboard/configs')
      await openInNewTab(tabs, '/dashboard/configs')
      expect(labels()).toEqual(['Overview', 'Configs', 'Configs'])
      return tabs
    }

    it('keeps the other when the close button of one is clicked, and the tab on its left becomes active', async () => {
      await overviewAndConfigsTwice()

      await tabItems()[2].get('button.tab-close').trigger('click')
      await flushPromises()

      expect(labels()).toEqual(['Overview', 'Configs'])
      expect(tabItems()[1].classes()).toContain('active')
      expect(address()).toBe('/dashboard/configs')
    })

    it('closes only the tab with a middle click on it, the active one stays', async () => {
      await overviewAndConfigsTwice()

      await tabItems()[1].get('a').trigger('auxclick', { button: 1 })
      await flushPromises()

      expect(labels()).toEqual(['Overview', 'Configs'])
      expect(tabItems()[1].classes()).toContain('active')
      expect(address()).toBe('/dashboard/configs')
    })
  })

  describe('the limit of tabs', () => {
    it('closes the least recently active tab for an eleventh tab when the row holds ten', async () => {
      const tabs = await mountBarAt('/dashboard')
      for (const page of ['http', 'kafka', 'mqtt', 'websocket', 'mail', 'ldap', 'jobs', 'configs', 'faker']) {
        await openInNewTab(tabs, `/dashboard/${page}`)
      }
      expect(labels()).toEqual(['Overview', 'HTTP', 'Kafka', 'MQTT', 'Websocket', 'Mail', 'LDAP', 'Jobs', 'Configs', 'Faker'])
      // Overview was opened first, but is used again, so HTTP is the least recently active tab
      await tabItems()[0].get('a').trigger('click')
      await flushPromises()

      await openInNewTab(tabs, '/dashboard/playground')

      expect(labels()).toEqual(['Overview', 'Kafka', 'MQTT', 'Websocket', 'Mail', 'LDAP', 'Jobs', 'Configs', 'Faker', 'Playground'])
      expect(activeLabels()).toEqual(['Playground'])
    })
  })

  describe('the title of a tab', () => {
    const petstore = '/dashboard/http/services/Swagger%20Petstore'

    it('shows the method of an HTTP endpoint as a badge, beside its path', async () => {
      await mountBarAt(`${petstore}/paths/pet/%7BpetId%7D/get`)

      const [endpoint] = tabItems()
      expect(endpoint.get('.badge').text()).toBe('GET')
      expect(endpoint.get('.tab-title').text()).toBe('/pet/{petId}')
    })

    it('shows the method of a webhook as a badge, beside its name', async () => {
      await mountBarAt(`${petstore}/webhooks/newPet/post`)

      const [webhook] = tabItems()
      expect(webhook.get('.badge').text()).toBe('POST')
      expect(webhook.get('.tab-title').text()).toBe('newPet')
    })

    it('has no badge for a path without an operation', async () => {
      await mountBarAt(`${petstore}/paths/pet/%7BpetId%7D`)

      const [path] = tabItems()
      expect(path.get('.tab-title').text()).toBe('/pet/{petId}')
      expect(path.find('.badge').exists()).toBe(false)
    })

    it('gives the full title of the page, without the prefix of the dashboard, as tooltip', async () => {
      await mountBarAt(`${petstore}/paths/pet`)

      expect(tabItems()[0].get('a').attributes('title')).toBe('HTTP Endpoint – Swagger Petstore/pet')
    })
  })
})
