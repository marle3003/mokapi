import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { loadSystemDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'
import type { SystemSelection } from '@/composables/system-sides'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

let api: typeof import('@/test-support/system-dashboard-api')
let StoreList: typeof import('./StoreList.vue').default
let storeEntries: typeof import('@/composables/system-memory').storeEntries

const mounted: VueWrapper[] = []

async function mountList(props: { memory?: SystemMemory, current?: SystemSelection, warning?: boolean, location?: string } = {}) {
  const memory = props.memory ?? api.systemMemory('noLimit')
  const { wrapper, router } = await api.mountAt(StoreList, {
    entries: storeEntries(memory),
    defaultSize: memory.eventStores.default.size,
    warning: props.warning ?? false,
    current: props.current ?? { kind: 'overview' },
  }, props.location ?? '/system')
  mounted.push(wrapper)
  const links = () => wrapper.findAll<HTMLAnchorElement>('a.entry-link')
  const link = (key: string) => wrapper.get<HTMLAnchorElement>(`a.entry-link[data-entry="${key}"]`)
  return { wrapper, router, links, link, keys: () => links().map(l => l.attributes('data-entry')) }
}

describe('StoreList', () => {
  beforeEach(async () => {
    api = await loadSystemDashboard()
    StoreList = (await import('./StoreList.vue')).default
    storeEntries = (await import('@/composables/system-memory')).storeEntries
  })

  afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    resetDashboard()
  })

  it('has Overview as the first entry, marked while nothing is selected', async () => {
    const { links, link } = await mountList()

    expect(text(links()[0].element)).toBe('Overview total and search index')
    expect(link('overview').attributes('aria-current')).toBe('page')
    expect(links().filter(l => l.attributes('aria-current')).length).toBe(1)
  })

  it('says 1 warning in Overview if the event stores don\'t fit into the limit', async () => {
    const { link } = await mountList({ warning: true })

    expect(text(link('overview').element)).toBe('Overview 1 warning')
  })

  it('groups the entries: APIs largest first, the stores without an API, and the default size last', async () => {
    const { wrapper, keys } = await mountList()

    expect(wrapper.findAll('h3').map(h => text(h.element))).toEqual(['APIs size of the events', 'Without an API', 'Default'])
    const keysOfApis = keys().slice(1, -1).filter(key => key!.includes('/'))
    expect(keysOfApis[0]).toBe('http/Swagger Petstore')
    expect(keysOfApis[keysOfApis.length - 1]).toBe('websocket/Chat')
    expect(keys()[keys().length - 1]).toBe('default')
    // by the size of the events: the log, the outgoing requests, the jobs, nothing
    expect(keys().slice(keysOfApis.length + 1, -1)).toEqual(['logs', 'http-client', 'jobs', 'other'])
  })

  it('shows the size of each entry and a thin bar relative to the largest', async () => {
    const { link } = await mountList()

    const petstore = link('http/Swagger Petstore')
    expect(text(petstore.element)).toMatch(/^Swagger Petstore 1\d\d MB$/)
    expect(petstore.get<HTMLElement>('.store-bar > span').element.style.width).toBe('100%')
    const crm = link('http/CRM API')
    expect(parseFloat(crm.get<HTMLElement>('.store-bar > span').element.style.width)).toBeGreaterThan(0)
    expect(parseFloat(crm.get<HTMLElement>('.store-bar > span').element.style.width)).toBeLessThan(10)
    expect(petstore.get('.store-bar').attributes('aria-hidden')).toBe('true')
  })

  it('has a bar for every store with events, also one far below the largest, and the CSS gives it a minimum width', async () => {
    const { link } = await mountList()

    expect(link('websocket/Chat').find('.store-bar > span').exists()).toBe(true)
    expect(link('logs').find('.store-bar > span').exists()).toBe(true)
  })

  it('says no events for a store without events, with no bar', async () => {
    const { link } = await mountList({ memory: api.systemMemory('noEvents') })

    expect(text(link('http/Swagger Petstore').element)).toBe('Swagger Petstore no events')
    expect(link('http/Swagger Petstore').find('.store-bar > span').exists()).toBe(false)
    expect(text(link('other').element)).toBe('Events without an API no events')
  })

  it('names the number of events of the default size', async () => {
    const { link } = await mountList()

    expect(text(link('default').element)).toBe('Default size 500 events')
  })

  it('tells the protocol only where two APIs have the same name', async () => {
    const { link } = await mountList()

    expect(text(link('http/Orders').element)).toMatch(/^Orders HTTP /)
    expect(text(link('kafka/Orders').element)).toMatch(/^Orders Kafka /)
    expect(text(link('http/CRM API').element)).toMatch(/^CRM API \d/)
  })

  it('lists only the stores without an API when there is no API, and no heading for an empty group', async () => {
    const { wrapper, keys } = await mountList({ memory: api.systemMemory('noApi') })

    expect(wrapper.findAll('h3').map(h => text(h.element))).toEqual(['Without an API', 'Default'])
    // without events by name
    expect(keys()).toEqual(['overview', 'logs', 'other', 'jobs', 'http-client', 'default'])
  })

  it('leads to the address of each entry', async () => {
    const { link } = await mountList()

    expect(link('overview').attributes('href')).toBe('/system')
    expect(link('http/Swagger Petstore').attributes('href')).toBe('/system/stores/http/Swagger%20Petstore')
    expect(link('jobs').attributes('href')).toBe('/system/stores/jobs')
    expect(link('default').attributes('href')).toBe('/system/stores/default')
  })

  it('keeps the refresh interval in the links', async () => {
    const { link } = await mountList({ location: '/system?refresh=20' })

    expect(link('kafka/Orders').attributes('href')).toBe('/system/stores/kafka/Orders?refresh=20')
  })

  it('marks the API and the stores that the right side shows, and only one entry', async () => {
    const { link, links } = await mountList({ current: { kind: 'api', type: 'kafka', name: 'Orders' } })

    expect(link('kafka/Orders').attributes('aria-current')).toBe('page')
    expect(link('kafka/Orders').element.closest('li')!.classList.contains('current')).toBe(true)
    expect(links().filter(l => l.attributes('aria-current')).length).toBe(1)
  })

  it('has one stop for the Tab key: the selected entry, or Overview if the selection is not in the list', async () => {
    const selected = await mountList({ current: { kind: 'store', store: 'logs' } })
    expect(selected.links().filter(l => l.attributes('tabindex') === '0').map(l => l.attributes('data-entry'))).toEqual(['logs'])

    const unknown = await mountList({ current: { kind: 'unknown' } })
    expect(unknown.links().filter(l => l.attributes('tabindex') === '0').map(l => l.attributes('data-entry'))).toEqual(['overview'])
  })

  it('tells that Overview was clicked, so that the right side can show it where there is room for one side', async () => {
    const { wrapper, link } = await mountList()

    link('overview').element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
    await flushPromises()

    expect(wrapper.emitted('overview')).toHaveLength(1)
  })

  it('moves the focus with the arrow keys, which stop at the ends, and follows the link with Enter', async () => {
    const { wrapper, link, keys, router } = await mountList()
    const press = async (key: string, on: HTMLElement) => {
      on.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
      await flushPromises()
    }
    // attached, so that focus() works
    document.body.append(wrapper.element)

    link('overview').element.focus()
    await press('ArrowUp', link('overview').element)
    expect(document.activeElement).toBe(link('overview').element)
    await press('ArrowDown', link('overview').element)
    expect(document.activeElement).toBe(link(keys()[1]!).element)
    await press('Enter', link(keys()[1]!).element)
    await flushPromises()

    expect(router.currentRoute.value.fullPath).toBe('/system/stores/http/Swagger%20Petstore')
    wrapper.element.remove()
  })
})
