import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, nextTick, type PropType } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { viewlessRoutes } from '@/test-support/dashboard-api'
import type { ServiceLoadState } from '@/composables/service'
import type { ListPosition } from '@/composables/service-sides'
import ServiceSides from './ServiceSides.vue'

// the route and the router of the app, as the views of the dashboard see them
vi.mock('@/router', async () => {
  const { getCurrentInstance } = await import('vue')
  const app = () => getCurrentInstance()!.appContext.config.globalProperties
  return { useRoute: () => app().$route, useRouter: () => app().$router }
})

const petstore = '/http/services/Petstore'
const tabs = [
  { id: 'paths', label: 'Paths', count: 3 },
  { id: 'webhooks', label: 'Webhooks' },
  { id: 'servers', label: 'Servers' },
]

// The room of the frame is the body of the dashboard. jsdom has no layout, so the test says how wide it is.
let room = 1200
const resizeObservers: (() => void)[] = []

beforeEach(() => {
  room = 1200
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(function (this: HTMLElement) {
    return this.classList.contains('dashboard-body') ? room : 0
  })
  vi.stubGlobal('ResizeObserver', class {
    constructor(callback: () => void) { resizeObservers.push(callback) }
    observe() {}
    disconnect() {}
  })
})

const mounted: VueWrapper[] = []
afterEach(() => {
  mounted.splice(0).forEach(w => w.unmount())
  resizeObservers.length = 0
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

// What the view of a service puts on the frame: a list with a link per entry, the entry and the overview as
// plain markers, and a marker for the tab without a list.
const Host = defineComponent({
  props: {
    loadState: { type: Object as PropType<ServiceLoadState>, default: () => ({ status: 'ready' }) },
    // null: the service is not there (undefined would take the default)
    service: { type: Object as PropType<{ name: string } | null>, default: () => ({ name: 'Petstore' }) },
    entryKey: String,
    sideTabs: { type: Array as PropType<string[]>, default: () => ['paths'] },
    idleLabels: Object as PropType<Record<string, string>>,
  },
  emits: ['retry', 'position'],
  setup(props, { emit }) {
    return () => h('div', { class: 'dashboard-body' }, h(ServiceSides, {
      typeLabel: 'HTTP', serviceName: 'Petstore', service: props.service ?? undefined, loadState: props.loadState,
      tabs, selectionKey: 'request', sideTabs: props.sideTabs, idleLabels: props.idleLabels, entryKey: props.entryKey,
      onRetry: () => emit('retry'),
    }, {
      paths: ({ position }: { position: ListPosition }) => { emit('position', position); return h('ul', { class: 'paths-list' }, ['/pet', '/store'].map(p => h('li', h('a', { class: 'entry-link' }, p)))) },
      webhooks: () => h('p', { class: 'webhooks-list' }, 'webhooks'),
      servers: () => h('p', { class: 'servers-table' }, 'servers'),
      entry: () => h('p', { class: 'entry' }, `entry ${props.entryKey}`),
      overview: () => h('p', { class: 'overview' }, 'overview of the service'),
      idle: () => h('p', { class: 'idle' }, 'what the tab shows without a selection'),
    }))
  },
})

async function mountFrame(location: string, props: Record<string, unknown> = {}) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: viewlessRoutes([
      { path: '/http/services/:service', name: 'httpService' },
      { path: '/http/services/:service/paths/:endpoint(.*)*', name: 'httpEndpoint' },
      { path: '/http/services/:service/webhooks/:webhook/:method', name: 'httpWebhook' },
    ]),
  })
  await router.push(location)
  const wrapper = mount(Host, { props, global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

const has = (wrapper: VueWrapper, selector: string) => wrapper.find(selector).exists()
const tabNames = (wrapper: VueWrapper) => wrapper.findAll('[role="tab"]').map(t => t.text())
const selectedTab = (wrapper: VueWrapper) => wrapper.get('[role="tab"][aria-selected="true"]').text()
const click = async (wrapper: VueWrapper, selector: string) => { await wrapper.get(selector).trigger('click'); await flushPromises() }
const tab = (wrapper: VueWrapper, name: string) => wrapper.findAll('[role="tab"]').find(t => t.text().startsWith(name))!
const backButton = (wrapper: VueWrapper) => wrapper.find('.detail-back')

describe('ServiceSides', () => {
  describe('with room for both sides', () => {
    it('shows the header, the tabs and the list on the left and the overview on the right', async () => {
      const { wrapper } = await mountFrame(`${petstore}#tab-paths`)

      expect(wrapper.get('[data-testid="service-name"]').text()).toBe('Petstore')
      expect(wrapper.get('[data-testid="service-type"]').text()).toBe('HTTP')
      expect(tabNames(wrapper)).toEqual(['Paths 3', 'Webhooks', 'Servers'])
      expect(has(wrapper, '.sides-left .paths-list')).toBe(true)
      expect(wrapper.get('.detail-side .overview').text()).toBe('overview of the service')
      expect(wrapper.get('.service-sides').classes()).toContain('is-split')
      expect(has(wrapper, '.detail-back')).toBe(false)
    })

    it('gives the list as wide as 38 % of the room, at least 320 and at most 520 px', async () => {
      const { wrapper } = await mountFrame(petstore)
      const width = () => (wrapper.get('.service-sides').element as HTMLElement).style.getPropertyValue('--list-width')

      expect(width()).toBe('456px')
      room = 800
      resizeObservers.forEach(callback => callback())
      await nextTick()
      expect(width()).toBe('320px')
    })

    it('shows the selected entry on the right, and the tab of its list on the left', async () => {
      const { wrapper } = await mountFrame(`${petstore}/paths/pet`, { entryKey: '/pet' })

      expect(selectedTab(wrapper)).toBe('Paths 3')
      expect(has(wrapper, '.sides-left .paths-list')).toBe(true)
      expect(wrapper.get('.detail-side .entry').text()).toBe('entry /pet')
      expect(wrapper.get('.detail-side').attributes('aria-label')).toBe('/pet')
      expect(has(wrapper, '.overview')).toBe(false)
    })

    it('keeps the list and mounts the right side again only for another entry', async () => {
      const { wrapper, router } = await mountFrame(`${petstore}/paths/pet`, { entryKey: '/pet' })
      const list = wrapper.get('.paths-list').element
      const entry = wrapper.get('.entry').element
      const scroll = wrapper.get('.detail-scroll').element

      // the same entry, another method
      await router.push(`${petstore}/paths/pet/post`)
      expect(wrapper.get('.paths-list').element).toBe(list)
      expect(wrapper.get('.entry').element).toBe(entry)

      await router.push(`${petstore}/paths/store`)
      await wrapper.setProps({ entryKey: '/store' })

      expect(wrapper.get('.paths-list').element).toBe(list)
      expect(wrapper.get('.entry').element).not.toBe(entry)
      expect(wrapper.get('.detail-scroll').element).not.toBe(scroll)
      expect(wrapper.get('.entry').text()).toBe('entry /store')
    })

    it('keeps the list when the user looks at the overview and comes back to an entry', async () => {
      const { wrapper, router } = await mountFrame(`${petstore}/paths/pet`, { entryKey: '/pet' })
      const list = wrapper.get('.paths-list').element

      await router.push(`${petstore}#tab-paths`)
      expect(has(wrapper, '.entry')).toBe(false)
      expect(wrapper.get('.overview').text()).toBe('overview of the service')
      await router.push(`${petstore}/paths/pet`)

      expect(wrapper.get('.paths-list').element).toBe(list)
      expect(has(wrapper, '.entry')).toBe(true)
    })

    it('shows the overview for the name of the service, and the entry again after a click on a list entry', async () => {
      const { wrapper } = await mountFrame(`${petstore}/paths/pet`, { entryKey: '/pet' })

      await click(wrapper, '[data-testid="service-name"]')

      expect(has(wrapper, '.entry')).toBe(false)
      expect(wrapper.get('.overview').text()).toBe('overview of the service')

      await click(wrapper, 'a.entry-link')

      expect(has(wrapper, '.overview')).toBe(false)
      expect(has(wrapper, '.entry')).toBe(true)
    })

    describe('on a tab whose right side without a selection has a name of its own', () => {
      const props = { sideTabs: ['paths', 'webhooks'], idleLabels: { webhooks: 'Calls' } }

      it('shows that side beside the list until the user asks for the overview with the name of the service', async () => {
        const { wrapper } = await mountFrame(`${petstore}#tab-webhooks`, props)
        expect(has(wrapper, '.detail-side .idle')).toBe(true)
        expect(wrapper.get('.detail-side').attributes('aria-label')).toBe('Calls')

        await click(wrapper, '[data-testid="service-name"]')

        expect(wrapper.get('.detail-side .overview').text()).toBe('overview of the service')
        expect(has(wrapper, '.idle')).toBe(false)
        expect(has(wrapper, '.webhooks-list')).toBe(true)
      })

      it('leads from the name of the service to the overview while an entry is selected too', async () => {
        const { wrapper } = await mountFrame(`${petstore}/webhooks/updated/post`, { ...props, entryKey: 'updated' })

        await click(wrapper, '[data-testid="service-name"]')

        expect(has(wrapper, '.entry')).toBe(false)
        expect(wrapper.get('.overview').text()).toBe('overview of the service')
      })

      it('shows that side again after a click on the tab that is open', async () => {
        const { wrapper } = await mountFrame(`${petstore}#tab-webhooks`, props)
        await click(wrapper, '[data-testid="service-name"]')
        expect(has(wrapper, '.overview')).toBe(true)

        await tab(wrapper, 'Webhooks').trigger('click')
        await flushPromises()

        expect(has(wrapper, '.idle')).toBe(true)
        expect(has(wrapper, '.overview')).toBe(false)
      })

      it('shows that side again after a visit to another tab', async () => {
        const { wrapper } = await mountFrame(`${petstore}#tab-webhooks`, props)
        await click(wrapper, '[data-testid="service-name"]')

        await tab(wrapper, 'Paths').trigger('click')
        await flushPromises()
        await tab(wrapper, 'Webhooks').trigger('click')
        await flushPromises()

        expect(has(wrapper, '.idle')).toBe(true)
        expect(has(wrapper, '.overview')).toBe(false)
      })
    })

    it('leaves the overview by a move to another entry', async () => {
      const { wrapper, router } = await mountFrame(`${petstore}/paths/pet`, { entryKey: '/pet' })
      await click(wrapper, '[data-testid="service-name"]')

      await router.push(`${petstore}/paths/store`)

      expect(has(wrapper, '.overview')).toBe(false)
    })

    it('gives the list a place for its scroll position and focus that stays when the frame shows only one side', async () => {
      const { wrapper, router } = await mountFrame(`${petstore}#tab-paths`)
      const positions = wrapper.emitted<[ListPosition]>('position')!
      const position = positions[0][0]
      position.scrollTop = 120
      position.focused = '/store'

      room = 700
      resizeObservers.forEach(callback => callback())
      await router.push(`${petstore}/paths/store`)
      expect(has(wrapper, '.paths-list')).toBe(false)
      await router.push(`${petstore}#tab-paths`)

      expect(has(wrapper, '.paths-list')).toBe(true)
      expect(positions[positions.length - 1][0]).toBe(position)
      expect(positions[positions.length - 1][0]).toMatchObject({ scrollTop: 120, focused: '/store' })
    })
  })

  describe('tabs without a list', () => {
    it('show their content in the full width below the header and the tabs', async () => {
      const { wrapper } = await mountFrame(`${petstore}#tab-servers`)

      expect(selectedTab(wrapper)).toBe('Servers')
      expect(wrapper.get('.sides-left .servers-table').text()).toBe('servers')
      expect(has(wrapper, '.detail-side')).toBe(false)
      expect(wrapper.get('.service-sides').classes()).not.toContain('is-split')
    })

    it('lead from an entry to the service with that tab, as a step in the history', async () => {
      const { wrapper, router } = await mountFrame(`${petstore}/paths/pet`, { entryKey: '/pet' })

      await tab(wrapper, 'Servers').trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe(`${petstore}#tab-servers`)
      expect(has(wrapper, '.servers-table')).toBe(true)
      await router.back()
      await flushPromises()
      expect(router.currentRoute.value.fullPath).toBe(`${petstore}/paths/pet`)
      expect(has(wrapper, '.entry')).toBe(true)
    })

    it('lead back to the overview with the name of the service', async () => {
      const { wrapper, router } = await mountFrame(`${petstore}#tab-servers`)

      await click(wrapper, '[data-testid="service-name"]')

      expect(router.currentRoute.value.fullPath).toBe(`${petstore}#tab-paths`)
      expect(wrapper.get('.overview').text()).toBe('overview of the service')
    })
  })

  describe('with room for one side', () => {
    beforeEach(() => { room = 759 })

    it('shows the list with the header and the tabs, and a link to the overview', async () => {
      const { wrapper } = await mountFrame(`${petstore}#tab-paths`)

      expect(has(wrapper, '.sides-left .paths-list')).toBe(true)
      expect(has(wrapper, '.detail-side')).toBe(false)
      expect(wrapper.get('.overview-link').text()).toBe('Overview')
    })

    it('shows the overview in the full width with a button back to the list', async () => {
      const { wrapper, router } = await mountFrame(`${petstore}#tab-paths`)

      await click(wrapper, '.overview-link')

      expect(has(wrapper, '.sides-left')).toBe(false)
      expect(wrapper.get('.overview').text()).toBe('overview of the service')
      expect(backButton(wrapper).text()).toBe('Paths')

      await click(wrapper, '.detail-back')

      expect(has(wrapper, '.paths-list')).toBe(true)
      expect(has(wrapper, '.detail-side')).toBe(false)
      expect(router.currentRoute.value.fullPath).toBe(`${petstore}#tab-paths`)
    })

    describe('for a tab whose right side without a selection has a name of its own', () => {
      const props = { sideTabs: ['paths', 'webhooks'], idleLabels: { webhooks: 'Calls' } }

      it('names the link above its list after it, the other tabs keep Overview', async () => {
        const { wrapper } = await mountFrame(`${petstore}#tab-webhooks`, props)
        expect(wrapper.get('.overview-link').text()).toBe('Calls')

        await wrapper.get('[role="tab"]').trigger('click')
        await flushPromises()

        expect(wrapper.get('.overview-link').text()).toBe('Overview')
      })

      it('shows that side in the full width, named after the tab, with a button back to the list', async () => {
        const { wrapper } = await mountFrame(`${petstore}#tab-webhooks`, props)

        await click(wrapper, '.overview-link')

        expect(wrapper.get('.detail-side').attributes('aria-label')).toBe('Calls')
        expect(wrapper.get('.idle').text()).toBe('what the tab shows without a selection')
        expect(has(wrapper, '.overview')).toBe(false)
        expect(backButton(wrapper).text()).toBe('Webhooks')
      })

      it('leads from the name of the service to the overview of the service, not to that side', async () => {
        const { wrapper } = await mountFrame(`${petstore}#tab-webhooks`, props)

        await click(wrapper, '[data-testid="service-name"]')

        expect(wrapper.get('.detail-side').attributes('aria-label')).toBe('Overview')
        expect(wrapper.get('.overview').text()).toBe('overview of the service')
        expect(has(wrapper, '.idle')).toBe(false)
        expect(backButton(wrapper).text()).toBe('Webhooks')

        await click(wrapper, '.detail-back')

        expect(has(wrapper, '.webhooks-list')).toBe(true)
        expect(has(wrapper, '.overview')).toBe(false)
      })
    })

    it('shows the selected entry in the full width, and the button back leads to the list of the service', async () => {
      const { wrapper, router } = await mountFrame(`${petstore}/paths/pet`, { entryKey: '/pet' })

      expect(has(wrapper, '.sides-left')).toBe(false)
      expect(wrapper.get('.entry').text()).toBe('entry /pet')
      expect(backButton(wrapper).text()).toBe('Paths')

      await click(wrapper, '.detail-back')

      expect(router.currentRoute.value.fullPath).toBe(`${petstore}#tab-paths`)
      expect(has(wrapper, '.paths-list')).toBe(true)
      expect(has(wrapper, '.detail-side')).toBe(false)
    })

    it('shows a tab without a list as it is', async () => {
      const { wrapper } = await mountFrame(`${petstore}#tab-servers`)

      expect(has(wrapper, '.servers-table')).toBe(true)
      expect(has(wrapper, '.overview-link')).toBe(false)
    })

    it('follows the width of the window', async () => {
      const { wrapper } = await mountFrame(`${petstore}/paths/pet`, { entryKey: '/pet' })
      expect(has(wrapper, '.paths-list')).toBe(false)

      room = 760
      resizeObservers.forEach(callback => callback())
      await nextTick()

      expect(has(wrapper, '.paths-list')).toBe(true)
      expect(has(wrapper, '.entry')).toBe(true)
      expect(has(wrapper, '.detail-back')).toBe(false)
    })
  })

  describe('while the service is not there', () => {
    it('says that it loads', async () => {
      const { wrapper } = await mountFrame(`${petstore}/paths/pet`, { service: null, loadState: { status: 'loading' } })

      expect(wrapper.get('.sides-notice').text()).toContain('Loading service')
      expect(has(wrapper, '.sides-body')).toBe(false)
    })

    it('says that Mokapi has no such service, also on the address of an entry', async () => {
      const { wrapper } = await mountFrame(`${petstore}/paths/pet`, { service: null, loadState: { status: 'notFound' } })

      expect(wrapper.get('.sides-notice').text()).toContain('Service "Petstore" not found')
      expect(has(wrapper, '.entry')).toBe(false)
    })

    it('says why the load failed and asks again with Try again', async () => {
      const { wrapper } = await mountFrame(`${petstore}/paths/pet`, { service: null, loadState: { status: 'failed', reason: 'boom' } })

      expect(wrapper.get('.sides-notice').text()).toContain('could not be loaded')
      await click(wrapper, '.sides-notice button')

      expect(wrapper.emitted('retry')).toHaveLength(1)
    })

    it('shows the old data beside the failure of a reload', async () => {
      const { wrapper } = await mountFrame(`${petstore}#tab-paths`, { loadState: { status: 'failed', reason: 'boom' } })

      expect(wrapper.get('.sides-notice').text()).toContain('last successful load')
      expect(has(wrapper, '.paths-list')).toBe(true)
    })
  })
})
