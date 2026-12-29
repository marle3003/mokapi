import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, nextTick, reactive, ref, type PropType } from 'vue'
import { createMemoryHistory, createRouter, createWebHistory, useRoute } from 'vue-router'
import { viewlessRoutes } from '@/test-support/dashboard-api'
import type { ServiceLoadState } from '@/composables/service'
import type { ListPosition } from '@/composables/service-sides'
import { useLogRole, type LogRole } from '@/composables/log-role'
import { useLogSelection } from '@/composables/use-log-selection'
import { useRemoveEntry } from '@/composables/use-remove-entry'
import type { LogState } from '@/composables/use-filtered-log'
import EventLog from '../log/EventLog.vue'
import LogDetailPanel from '../log/LogDetailPanel.vue'
import ServiceSides from './ServiceSides.vue'

// the dashboard tab in which the user is
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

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
  seenRoles.length = 0
  resizeObservers.length = 0
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const requestIds = ['r1', 'r2', 'r3']
const seenRoles: (LogRole | undefined)[] = []

// A small log with the parts that matter to the frame: rows with a selection, a chip for the entry that it is filtered by and
// a panel. The role that the frame gives it is recorded.
const SmallLog = defineComponent({
  props: {
    entry: String,
    // the calls of the webhooks: the panel leads back to the list of the webhooks (or the webhook of the chip) in every width
    calls: Boolean,
  },
  setup(props) {
    seenRoles.push(useLogRole())
    const selection = useLogSelection('request', { ids: () => requestIds, onMoved: () => {} })
    const removeEntry = useRemoveEntry('http', () => 'Petstore', props.calls ? 'webhooks' : 'requests')
    const log = {
      state: ref<LogState>('list'), loadFailure: ref<string | null>(null), retry: () => {}, failedCount: ref<number>(), paging: reactive({ current: 1, size: 25 }),
      result: ref({ items: [], total: 3 } as unknown as ServiceEventPage), events: ref(requestIds.map(id => ({ id })) as ServiceEvent[]),
      paused: ref(false), canPause: ref(false), togglePause: () => {}, selectedId: selection.selectedId,
    }
    return () => h(EventLog, { log, noun: 'request', title: 'Recent Requests', entry: props.entry, onRemoveEntry: removeEntry }, {
      table: () => h('table', h('tbody', requestIds.map(id => h('tr', {
        'data-event-id': id, 'aria-selected': id === selection.selectedId.value ? 'true' : undefined, onClick: (e: MouseEvent) => selection.onRowClick(e, id),
      }, h('td', h('a', { href: `/requests/${id}`, onClick: selection.onLinkClick }, id)))))),
      panel: () => selection.selectedId.value
        ? h(LogDetailPanel, { label: 'Request details', state: { status: 'ready' }, subject: 'Request', back: props.calls ? (props.entry ? 'updated' : 'Webhooks') : props.entry ? '/pet' : 'Requests', backNarrowOnly: !props.calls && !props.entry, onClose: selection.close },
          () => `request ${selection.selectedId.value}`)
        : null,
    })
  },
})

// What the view of a service puts on the frame: a list with a link per entry, the entry and the overview as
// plain markers, and a marker for the tab without a list.
const Host = defineComponent({
  props: {
    logTabs: { type: Array as PropType<string[]>, default: () => [] },
    // the chip of the log on the left
    logEntry: String,
    // puts a log into the entry
    entryLog: Boolean,
    // the tab Webhooks is a list and a log, like in the view of HTTP: the calls are on the left while one is selected, and on the right
    // without a selection
    calls: Boolean,
    loadState: { type: Object as PropType<ServiceLoadState>, default: () => ({ status: 'ready' }) },
    // null: the service is not there (undefined would take the default)
    service: { type: Object as PropType<{ name: string } | null>, default: () => ({ name: 'Petstore' }) },
    entryKey: String,
    sideTabs: { type: Array as PropType<string[]>, default: () => ['paths'] },
    idleLabels: Object as PropType<Record<string, string>>,
  },
  emits: ['retry', 'position'],
  setup(props, { emit }) {
    const route = useRoute()
    return () => h('div', { class: 'dashboard-body' }, h(ServiceSides, {
      typeLabel: 'HTTP', serviceName: 'Petstore', service: props.service ?? undefined, loadState: props.loadState,
      tabs: props.logTabs.length > 0 ? [...tabs.slice(0, 2), { id: 'requests', label: 'Requests' }, tabs[2]!] : tabs,
      selectionKey: 'request', sideTabs: props.sideTabs, logTabs: props.logTabs, idleLabels: props.idleLabels, entryKey: props.entryKey,
      onRetry: () => emit('retry'),
    }, {
      requests: () => h(SmallLog, { entry: props.logEntry }),
      paths: ({ position }: { position: ListPosition }) => { emit('position', position); return h('ul', { class: 'paths-list' }, ['/pet', '/store'].map(p => h('li', h('a', { class: 'entry-link' }, p)))) },
      webhooks: ({ position }: { position: ListPosition }) => {
        if (props.calls && route.query.request) {
          return h(SmallLog, { entry: props.logEntry, calls: true })
        }
        emit('position', position)
        return h('p', { class: 'webhooks-list' }, 'webhooks')
      },
      servers: () => h('p', { class: 'servers-table' }, 'servers'),
      entry: () => h('div', { class: 'entry' }, [`entry ${props.entryKey}`, props.entryLog ? h(SmallLog, { calls: props.calls }) : null]),
      overview: () => h('p', { class: 'overview' }, 'overview of the service'),
      idle: () => props.calls ? h('div', { class: 'idle' }, h(SmallLog, { calls: true })) : h('p', { class: 'idle' }, 'what the tab shows without a selection'),
    }))
  },
})

async function mountFrame(location: string, props: Record<string, unknown> = {}, options: { before?: string } = {}) {
  // the router keeps the step before in the history state of the browser, which a memory history doesn't have
  window.history.replaceState(null, '', '/')
  const router = createRouter({
    history: options.before ? createWebHistory() : createMemoryHistory(),
    routes: viewlessRoutes([
      { path: '/http/services/:service', name: 'httpService' },
      { path: '/http/services/:service/paths/:endpoint(.*)*', name: 'httpEndpoint' },
      { path: '/http/services/:service/webhooks/:webhook/:method?', name: 'httpWebhook' },
    ]),
  })
  await router.push(options.before ?? location)
  if (options.before) {
    await router.push(location)
  }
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
      expect(wrapper.get('.two-sides').classes()).toContain('is-split')
      expect(has(wrapper, '.detail-back')).toBe(false)
    })

    it('gives the list as wide as 38 % of the room, at least 320 and at most 520 px', async () => {
      const { wrapper } = await mountFrame(petstore)
      const width = () => (wrapper.get('.two-sides').element as HTMLElement).style.getPropertyValue('--list-width')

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
      const { wrapper, router } = await mountFrame(`${petstore}/paths/pet`, { entryKey: '/pet' })

      await click(wrapper, '[data-testid="service-name"]')

      expect(has(wrapper, '.entry')).toBe(false)
      expect(wrapper.get('.overview').text()).toBe('overview of the service')
      // the overview is state of the frame: the address stays the one of the entry
      expect(router.currentRoute.value.fullPath).toBe(`${petstore}/paths/pet`)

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
      expect(wrapper.get('.two-sides').classes()).not.toContain('is-split')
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
        expect(wrapper.findAll('.overview-link').map(link => link.text())).toEqual(['Calls'])

        await wrapper.get('[role="tab"]').trigger('click')
        await flushPromises()

        expect(wrapper.findAll('.overview-link').map(link => link.text())).toEqual(['Overview'])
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

  // The log tabs of a service: the log on the left, the request on the right. Each row of the table "Step by step"
  // of the plan (specs/dashboard-list-detail-layout-2-logs.plan.md) has its test.
  describe('log tabs', () => {
    const props = { sideTabs: ['paths', 'requests'], logTabs: ['requests'], entryLog: true }
    const inPetstore = `${petstore}/paths/pet`
    const entryWithRequest = `${inPetstore}?request=r1`
    const chip = 'Path: POST /pet'
    const locationIs = (router: { currentRoute: { value: { fullPath: string } } }, path: string) => vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe(path))
    const row = (wrapper: VueWrapper, side: '.sides-left' | '.detail-scroll', id: string) => wrapper.get(`${side} [data-event-id="${id}"]`)
    const press = (key: string) => window.dispatchEvent(new KeyboardEvent('keydown', { key, cancelable: true }))
    const historyState = (router: { options: { history: { state: unknown } } }) => router.options.history.state as Record<string, unknown>

    describe('what a URL shows', () => {
      it('shows the whole log on the left and the overview on the right for the tab of the log', async () => {
        const { wrapper } = await mountFrame(`${petstore}#tab-requests`, props)

        expect(selectedTab(wrapper)).toBe('Requests')
        expect(wrapper.findAll('.sides-left [data-event-id]')).toHaveLength(3)
        expect(has(wrapper, '.sides-left .entry-chip')).toBe(false)
        expect(wrapper.get('.detail-side .overview').text()).toBe('overview of the service')
        expect(has(wrapper, '.log-detail-panel')).toBe(false)
        expect(wrapper.get('.two-sides').classes()).toContain('is-split')
      })

      it('shows the request on the right, in the place of the panel, while the overview stays behind it', async () => {
        const { wrapper } = await mountFrame(`${petstore}?request=r2#tab-requests`, props)

        expect(row(wrapper, '.sides-left', 'r2').attributes('aria-selected')).toBe('true')
        expect(wrapper.get('.detail-side .detail-panel-place .log-detail-panel').text()).toContain('request r2')
        expect(has(wrapper, '.detail-scroll .overview')).toBe(true)
        expect(has(wrapper, '.sides-left .log-detail-panel')).toBe(false)
      })

      it('shows the log filtered by the entry on the left and the request on the right for an entry with a selection', async () => {
        const { wrapper } = await mountFrame(entryWithRequest, { ...props, entryKey: '/pet', logEntry: chip })

        expect(selectedTab(wrapper)).toBe('Requests')
        expect(wrapper.get('.sides-left .entry-chip').text()).toBe(chip)
        expect(row(wrapper, '.sides-left', 'r1').attributes('aria-selected')).toBe('true')
        expect(wrapper.get('.detail-panel-place .log-detail-panel').text()).toContain('request r1')
        // the entry stays mounted behind the panel
        expect(has(wrapper, '.detail-scroll .entry')).toBe(true)
      })

      it('shows the list of the paths and the entry for an entry without a selection', async () => {
        const { wrapper } = await mountFrame(inPetstore, { ...props, entryKey: '/pet' })

        expect(selectedTab(wrapper)).toBe('Paths 3')
        expect(has(wrapper, '.sides-left .paths-list')).toBe(true)
        expect(has(wrapper, '.log-detail-panel')).toBe(false)
      })

      it('ignores a selection on a tab that has no log and no list: its content has the full width', async () => {
        const { wrapper } = await mountFrame(`${petstore}?request=r1#tab-servers`, props)

        expect(selectedTab(wrapper)).toBe('Servers')
        expect(has(wrapper, '.servers-table')).toBe(true)
        expect(has(wrapper, '.log-detail-panel')).toBe(false)
        expect(has(wrapper, '.detail-side')).toBe(false)
      })

      it('ignores a selection on a tab that is not a log of the frame', async () => {
        const { wrapper } = await mountFrame(`${petstore}/webhooks/updated/post?request=r1`, { ...props, entryKey: 'updated' })

        expect(selectedTab(wrapper)).toBe('Webhooks')
        expect(has(wrapper, '.log-detail-panel')).toBe(false)
      })
    })

    describe('roles', () => {
      it('makes the log on the left the owner of the selection and the log of the entry an opener', async () => {
        await mountFrame(inPetstore, { ...props, entryKey: '/pet', logEntry: undefined })
        expect(seenRoles).toEqual(['opener'])

        seenRoles.length = 0
        await mountFrame(entryWithRequest, { ...props, entryKey: '/pet', logEntry: chip })
        expect(seenRoles.sort()).toEqual(['opener', 'owner'])
      })
    })

    describe('step by step', () => {
      it('a click on a row in the log of the entry adds a step in the same dashboard tab', async () => {
        const { wrapper, router } = await mountFrame(inPetstore, { ...props, entryKey: '/pet' }, { before: petstore })

        await row(wrapper, '.detail-scroll', 'r2').trigger('click')
        await locationIs(router, `${inPetstore}?request=r2`)

        expect(historyState(router).dashboardTab).toBe(7)
        router.back()
        await locationIs(router, inPetstore)
      })

      it('a click on a row on the left replaces the step', async () => {
        const { wrapper, router } = await mountFrame(entryWithRequest, { ...props, entryKey: '/pet', logEntry: chip }, { before: inPetstore })

        await row(wrapper, '.sides-left', 'r3').trigger('click')
        await locationIs(router, `${inPetstore}?request=r3`)

        router.back()
        await locationIs(router, inPetstore)
      })

      it('an arrow key moves the selection by one row: only the log on the left listens', async () => {
        const { wrapper, router } = await mountFrame(entryWithRequest, { ...props, entryKey: '/pet', logEntry: chip }, { before: inPetstore })

        press('ArrowDown')
        await locationIs(router, `${inPetstore}?request=r2`)
        await flushPromises()
        press('ArrowDown')
        await locationIs(router, `${inPetstore}?request=r3`)

        expect(row(wrapper, '.sides-left', 'r3').attributes('aria-selected')).toBe('true')
      })

      it('Escape shows the entry again and Back leaves it, the entry is in the history once', async () => {
        const { router } = await mountFrame(inPetstore, { ...props, entryKey: '/pet' }, { before: petstore })
        const { wrapper } = { wrapper: mounted[mounted.length - 1]! }
        await row(wrapper, '.detail-scroll', 'r1').trigger('click')
        await locationIs(router, entryWithRequest)

        press('Escape')
        await locationIs(router, inPetstore)
        expect(has(wrapper, '.log-detail-panel')).toBe(false)
        expect(has(wrapper, '.detail-scroll .entry')).toBe(true)

        router.back()
        await locationIs(router, petstore)
      })

      it('the button back above the request leads to the entry like Escape', async () => {
        const { wrapper, router } = await mountFrame(inPetstore, { ...props, entryKey: '/pet', logEntry: chip }, { before: petstore })
        await row(wrapper, '.detail-scroll', 'r1').trigger('click')
        await locationIs(router, entryWithRequest)
        await flushPromises()

        const back = wrapper.get('.log-detail-panel .log-detail-back')
        expect(back.text()).toBe('/pet')
        expect(back.classes()).not.toContain('narrow-only')
        await back.trigger('click')

        await locationIs(router, inPetstore)
        router.back()
        await locationIs(router, petstore)
      })

      it('a log tab has the button back only for little room, and no x', async () => {
        const { wrapper } = await mountFrame(`${petstore}?request=r1#tab-requests`, props)

        expect(wrapper.get('.log-detail-panel .log-detail-back').text()).toBe('Requests')
        expect(wrapper.get('.log-detail-panel .log-detail-back').classes()).toContain('narrow-only')
      })

      it('x on the chip shows the whole log with the same request, in the same tab and without mounting the log again', async () => {
        const { wrapper, router } = await mountFrame(entryWithRequest, { ...props, entryKey: '/pet', logEntry: chip }, { before: inPetstore })
        const log = wrapper.get('.sides-left .event-log').element

        await wrapper.get('.entry-chip button').trigger('click')
        await locationIs(router, `${petstore}?request=r1#tab-requests`)
        await wrapper.setProps({ entryKey: undefined, logEntry: undefined })
        await flushPromises()

        expect(historyState(router).dashboardTab).toBe(7)
        expect(wrapper.get('.sides-left .event-log').element).toBe(log)
        expect(has(wrapper, '.sides-left .entry-chip')).toBe(false)
        expect(selectedTab(wrapper)).toBe('Requests')
        expect(wrapper.get('.detail-panel-place .log-detail-panel').text()).toContain('request r1')
      })

      it('after x Escape shows the overview and Back leads to the entry', async () => {
        const { wrapper, router } = await mountFrame(entryWithRequest, { ...props, entryKey: '/pet', logEntry: chip }, { before: inPetstore })
        await wrapper.get('.entry-chip button').trigger('click')
        await locationIs(router, `${petstore}?request=r1#tab-requests`)
        await wrapper.setProps({ entryKey: undefined, logEntry: undefined })

        press('Escape')
        await locationIs(router, `${petstore}#tab-requests`)
        await flushPromises()
        expect(has(wrapper, '.log-detail-panel')).toBe(false)
        expect(wrapper.get('.detail-side .overview').text()).toBe('overview of the service')

        router.back()
        await locationIs(router, inPetstore)
      })

      it('the name of the service closes the request, the log stays on the left and the overview is on the right', async () => {
        const { wrapper, router } = await mountFrame(`${petstore}?request=r1#tab-requests`, props)
        const log = wrapper.get('.sides-left .event-log').element

        await click(wrapper, '[data-testid="service-name"]')

        expect(router.currentRoute.value.fullPath).toBe(`${petstore}#tab-requests`)
        expect(wrapper.get('.sides-left .event-log').element).toBe(log)
        expect(has(wrapper, '.log-detail-panel')).toBe(false)
        expect(wrapper.get('.detail-side').attributes('aria-label')).toBe('Overview')
        expect(wrapper.get('.overview').text()).toBe('overview of the service')
      })

      it('the name of the service also leaves an entry that has a request open', async () => {
        const { wrapper, router } = await mountFrame(entryWithRequest, { ...props, entryKey: '/pet', logEntry: chip })

        await click(wrapper, '[data-testid="service-name"]')

        expect(router.currentRoute.value.fullPath).toBe(`${petstore}#tab-requests`)
        expect(has(wrapper, '.log-detail-panel')).toBe(false)
        expect(has(wrapper, '.entry')).toBe(false)
      })

      it('the tab Paths shows the list of the paths and the overview, and Back leads to the entry with its request again', async () => {
        const { wrapper, router } = await mountFrame(entryWithRequest, { ...props, entryKey: '/pet', logEntry: chip })

        await tab(wrapper, 'Paths').trigger('click')
        await flushPromises()

        expect(router.currentRoute.value.fullPath).toBe(`${petstore}#tab-paths`)
        expect(has(wrapper, '.sides-left .paths-list')).toBe(true)
        expect(has(wrapper, '.log-detail-panel')).toBe(false)
        expect(wrapper.get('.overview').text()).toBe('overview of the service')

        router.back()
        await locationIs(router, entryWithRequest)
        await flushPromises()

        expect(row(wrapper, '.sides-left', 'r1').attributes('aria-selected')).toBe('true')
        expect(wrapper.get('.detail-panel-place .log-detail-panel').text()).toContain('request r1')
      })

      it('a link of Failed last shows the whole log with the failure on the right', async () => {
        const { wrapper, router } = await mountFrame(`${petstore}#tab-paths`, props)

        await router.push(`${petstore}?request=r3#tab-requests`)
        await flushPromises()

        expect(selectedTab(wrapper)).toBe('Requests')
        expect(row(wrapper, '.sides-left', 'r3').attributes('aria-selected')).toBe('true')
        expect(wrapper.get('.detail-panel-place').text()).toContain('request r3')
        expect(has(wrapper, '.sides-left .entry-chip')).toBe(false)
      })
    })

    // The tab Webhooks is a list of the webhooks and a log of their calls. Its left side shows the calls only while one is selected, and
    // without a selection the same tab shows the list: the address `#tab-webhooks` names a log tab and has no selection.
    describe('the tab Webhooks, which is a list and a log', () => {
      const calls = { sideTabs: ['paths', 'webhooks'], logTabs: ['webhooks'], idleLabels: { webhooks: 'Calls' }, calls: true }
      const inWebhook = `${petstore}/webhooks/updated/post`

      it('shows the list of the webhooks on the left and the calls on the right, which only open a call', async () => {
        const { wrapper } = await mountFrame(`${petstore}#tab-webhooks`, calls)

        expect(selectedTab(wrapper)).toBe('Webhooks')
        expect(has(wrapper, '.sides-left .webhooks-list')).toBe(true)
        expect(has(wrapper, '.sides-left .event-log')).toBe(false)
        expect(has(wrapper, '.detail-side .idle .event-log')).toBe(true)
        expect(seenRoles).toEqual(['opener'])
      })

      it('shows the calls of all webhooks on the left without a chip and the call on the right, the calls stay behind it', async () => {
        const { wrapper } = await mountFrame(`${petstore}?request=r2#tab-webhooks`, calls)

        expect(selectedTab(wrapper)).toBe('Webhooks')
        expect(has(wrapper, '.sides-left .webhooks-list')).toBe(false)
        expect(has(wrapper, '.sides-left .entry-chip')).toBe(false)
        expect(row(wrapper, '.sides-left', 'r2').attributes('aria-selected')).toBe('true')
        expect(wrapper.get('.detail-panel-place .log-detail-panel').text()).toContain('request r2')
        expect(has(wrapper, '.detail-scroll .idle .event-log')).toBe(true)
        expect(seenRoles.sort()).toEqual(['opener', 'owner'])
      })

      it('has the button back above the call in every width, it names the webhooks', async () => {
        const { wrapper } = await mountFrame(`${petstore}?request=r2#tab-webhooks`, calls)

        const back = wrapper.get('.log-detail-panel .log-detail-back')
        expect(back.text()).toBe('Webhooks')
        expect(back.classes()).not.toContain('narrow-only')
      })

      it('shows the calls of the webhook on the left with its chip, the button back names the webhook', async () => {
        const { wrapper } = await mountFrame(`${inWebhook}?request=r1`, { ...calls, entryKey: 'updated', entryLog: true, logEntry: 'Webhook: POST updated' })

        expect(selectedTab(wrapper)).toBe('Webhooks')
        expect(wrapper.get('.sides-left .entry-chip').text()).toBe('Webhook: POST updated')
        expect(wrapper.get('.detail-panel-place .log-detail-back').text()).toBe('updated')
        expect(seenRoles.sort()).toEqual(['opener', 'owner'])
      })

      it('x on the chip of the webhook shows the calls of all webhooks with the same call, in the tab Webhooks', async () => {
        const { wrapper, router } = await mountFrame(`${inWebhook}?request=r1`, { ...calls, entryKey: 'updated', entryLog: true, logEntry: 'Webhook: POST updated' }, { before: inWebhook })
        const log = wrapper.get('.sides-left .event-log').element

        await wrapper.get('.entry-chip button').trigger('click')
        await locationIs(router, `${petstore}?request=r1#tab-webhooks`)
        await wrapper.setProps({ entryKey: undefined, logEntry: undefined, entryLog: false })
        await flushPromises()

        expect(wrapper.get('.sides-left .event-log').element).toBe(log)
        expect(has(wrapper, '.sides-left .entry-chip')).toBe(false)
        expect(selectedTab(wrapper)).toBe('Webhooks')
        expect(wrapper.get('.detail-panel-place .log-detail-back').text()).toBe('Webhooks')
      })

      it('a click on a call on the right shows the calls on the left, Escape and Back lead to the list again', async () => {
        const { wrapper, router } = await mountFrame(`${petstore}#tab-webhooks`, calls, { before: petstore })

        await row(wrapper, '.detail-scroll', 'r2').trigger('click')
        await locationIs(router, `${petstore}?request=r2#tab-webhooks`)
        expect(row(wrapper, '.sides-left', 'r2').attributes('aria-selected')).toBe('true')

        press('Escape')
        await locationIs(router, `${petstore}#tab-webhooks`)
        await flushPromises()

        expect(has(wrapper, '.sides-left .webhooks-list')).toBe(true)
        expect(has(wrapper, '.log-detail-panel')).toBe(false)
        expect(has(wrapper, '.detail-scroll .idle .event-log')).toBe(true)
        router.back()
        await locationIs(router, petstore)
      })

      it('the button back leads to the list of the webhooks with the place of its scroll position and focus', async () => {
        const { wrapper, router } = await mountFrame(`${petstore}#tab-webhooks`, calls, { before: petstore })
        const positions = () => wrapper.emitted('position')!.map(args => args[0] as ListPosition)
        positions()[0]!.scrollTop = 120
        positions()[0]!.focused = 'newPet'

        await row(wrapper, '.detail-scroll', 'r1').trigger('click')
        await locationIs(router, `${petstore}?request=r1#tab-webhooks`)
        await flushPromises()
        expect(has(wrapper, '.sides-left .webhooks-list')).toBe(false)
        await click(wrapper, '.detail-panel-place .log-detail-back')
        await locationIs(router, `${petstore}#tab-webhooks`)
        await flushPromises()

        expect(has(wrapper, '.sides-left .webhooks-list')).toBe(true)
        const latest = positions()[positions().length - 1]
        expect(latest).toBe(positions()[0])
        expect(latest).toEqual({ scrollTop: 120, focused: 'newPet' })
      })
    })

    describe('with room for one side', () => {
      beforeEach(() => { room = 700 })

      it('keeps the log on the left mounted but hidden while it shows the request, whose button back names the entry', async () => {
        const { wrapper } = await mountFrame(entryWithRequest, { ...props, entryKey: '/pet', logEntry: chip })

        expect(wrapper.get('.sides-left').attributes('style')).toContain('display: none')
        expect(row(wrapper, '.sides-left', 'r1').attributes('aria-selected')).toBe('true')
        expect(wrapper.get('.detail-panel-place .log-detail-back').text()).toBe('/pet')
      })

      it('shows the log and not the right side while no request is selected in a log tab', async () => {
        const { wrapper } = await mountFrame(`${petstore}#tab-requests`, props)

        expect(wrapper.get('.sides-left').attributes('style') ?? '').not.toContain('display: none')
        expect(has(wrapper, '.detail-side')).toBe(false)
      })

      it('shows the request in the full width with the button back that names the tab, and the log again after it', async () => {
        const { wrapper, router } = await mountFrame(`${petstore}?request=r1#tab-requests`, props, { before: `${petstore}#tab-requests` })

        expect(wrapper.get('.detail-panel-place .log-detail-back').text()).toBe('Requests')
        await click(wrapper, '.detail-panel-place .log-detail-back')
        await locationIs(router, `${petstore}#tab-requests`)
        await flushPromises()

        expect(has(wrapper, '.detail-side')).toBe(false)
        expect(wrapper.get('.sides-left').attributes('style') ?? '').not.toContain('display: none')
      })

      it('shows the entry with its log when the request is closed, the log on the left is gone', async () => {
        const { wrapper, router } = await mountFrame(entryWithRequest, { ...props, entryKey: '/pet', logEntry: chip }, { before: inPetstore })

        await click(wrapper, '.detail-panel-place .log-detail-back')
        await locationIs(router, inPetstore)
        await flushPromises()

        expect(has(wrapper, '.sides-left')).toBe(false)
        expect(has(wrapper, '.detail-scroll .entry')).toBe(true)
      })
    })
  })
})
