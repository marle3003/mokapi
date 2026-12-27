import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, type Component } from 'vue'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the dashboard tab in which the user is
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))
// the detail panel of a selected row needs source view and ace for its Event Handlers
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/http-dashboard-api')
let StreamRequests: typeof import('./StreamRequests.vue').default

const sseChat = 'ff000001-0000-4000-8000-000000000001'

async function mountStreams(serviceName = 'Chat API', query = '') {
  const { wrapper, router } = await api.mountAt(StreamRequests, { serviceName }, `/http/services/${serviceName}${query}`)
  const table = wrapper.get('table').element as HTMLTableElement
  const headers = [...table.querySelectorAll('thead th')].map(th => text(th))
  // what a stream shows: the lines of its entry, the status and how long it ran. The time is formatted by the browser locale.
  const rows = [...table.querySelectorAll('tbody tr')].map(row => ({
    id: row.getAttribute('data-event-id'),
    // the parts of the first line are boxes of a flex row, there is no space between them in the text
    first: [...row.querySelectorAll('.log-entry > *')].map(part => text(part)).join(' '),
    second: text(row.querySelector('.log-detail, .log-reason')),
    status: text(row.querySelector('.log-status')),
    duration: text(row.querySelector('.log-duration')),
  }))
  return { wrapper, router, table, headers, rows }
}

// The log in a layout that has a place for the panel at the right edge of the view
async function mountDocked(props: { serviceName?: string }, query: string) {
  const { defineComponent, h, provide } = await import('vue')
  const { panelSlotId, panelSlotKey } = await import('@/composables/panel-slot')
  const slot = document.createElement('div')
  slot.id = panelSlotId
  document.body.append(slot)
  const Layout = defineComponent({
    setup: () => { provide(panelSlotKey, `#${panelSlotId}`); return () => h(StreamRequests, { serviceName: 'Chat API', ...props }) },
  })
  const { wrapper } = await api.mountAt(Layout, {}, `/http/services/Chat API${query}`)
  return { wrapper, slot }
}

describe('StreamRequests', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    // jsdom has no layout, stepping to a row scrolls it into view
    Element.prototype.scrollIntoView = vi.fn()
    StreamRequests = (await import('./StreamRequests.vue')).default
  })

  afterEach(() => {
    document.getElementById('dashboard-panel-slot')?.remove()
    resetDashboard()
  })

  it('lies flat on the background, the tab names it', async () => {
    const { wrapper, table } = await mountStreams()

    expect(wrapper.find('.card').exists()).toBe(false)
    const heading = wrapper.get('h2')
    expect(heading.classes()).toContain('visually-hidden')
    expect(table.getAttribute('aria-labelledby')).toBe(heading.attributes('id'))
  })

  it('lists the streams of an API, newest first, with status and duration', async () => {
    const { wrapper, headers, rows } = await mountStreams()

    expect(wrapper.get('h2').text()).toBe('Recent Streams')
    expect(headers).toEqual(['Time', 'Stream', 'Status', 'Duration'])
    expect(rows.map(row => [row.first, row.status, row.duration])).toEqual([
      ['GET /notifications', '200', ''],
      ['GET /chat/cut', '200', '305 ms'],
      ['GET /logs', '200', '305 ms'],
      ['GET /chat', '200', '305 ms'],
    ])
  })

  it('names the format and the number of events of a stream in the second line, and says that a feed is still open', async () => {
    const { rows } = await mountStreams()

    // the full number of messages sent, also when the oldest are no longer kept (the second stream)
    expect(rows.map(row => row.second)).toEqual(['SSE, 1 event, open', 'SSE, 1200 events', 'JSONL, 2 events', 'SSE, 3 events'])
  })

  it('says there is no stream yet instead of showing an empty table, and shows no request that is not a stream', async () => {
    const { wrapper } = await api.mountAt(StreamRequests, { serviceName: 'Books API' }, '/http/services/Books API')

    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.get('.state-message').text()).toContain('No streams yet')
  })

  it('shows the details of a selected stream in the panel slot of the layout, not in the list', async () => {
    const { wrapper, slot } = await mountDocked({ serviceName: 'Chat API' }, `?request=${sseChat}`)

    expect(slot.querySelector('[aria-label="Request details"]')).not.toBeNull()
    expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(false)
    expect(wrapper.get('.log-layout').classes()).toContain('has-panel')
  })

  it('leads back to the streams where the panel covers the view', async () => {
    const { slot } = await mountDocked({ serviceName: 'Chat API' }, `?request=${sseChat}`)

    expect(text(slot.querySelector('.log-detail-back')!)).toBe('Streams')
  })

  it('has no Only failed, a stream is not a request that fails', async () => {
    const { wrapper } = await mountStreams()

    expect(wrapper.find('.only-failed').exists()).toBe(false)
  })

  it('selects a row with a click and opens the panel', async () => {
    const { wrapper, router } = await mountStreams()

    await wrapper.findAll('tbody tr')[3].trigger('click')
    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBe(sseChat))
  })

  it('opens the details of a selected stream', async () => {
    const { wrapper } = await mountStreams('Chat API', `?request=${sseChat}`)

    expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(true)
    expect(wrapper.findAll('tbody tr')[3]!.attributes('aria-selected')).toBe('true')
  })

  it('links a row to the full view of the request', async () => {
    const { table, router } = await mountStreams()

    const link = [...table.querySelectorAll('a')].find(a => a.getAttribute('href')!.endsWith(sseChat))
    expect(link?.getAttribute('href')).toBe(router.resolve({ name: 'httpRequest', params: { id: sseChat } }).href)
  })

  it('keeps its own saved filter, apart from the request log', async () => {
    localStorage.setItem('http-requests-filter-Chat API', JSON.stringify({ url: { checkbox: true, value: '/nothing' } }))

    const { rows } = await mountStreams()

    expect(rows).toHaveLength(4)
  })

  it('steps through the streams with Newer and Older of the panel', async () => {
    const { wrapper, router } = await mountStreams('Chat API', `?request=${sseChat}`)
    const button = (name: string) => wrapper.findAll('[aria-label="Request details"] button').find(b => b.text() === name)!

    // the oldest stream is the last row
    expect(button('Older').attributes('aria-disabled')).toBe('true')
    await button('Newer').trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBe('ff000002-0000-4000-8000-000000000002'))
  })
})

// The streams in the frame of a service (see `LogRole`): the log of the tab Streaming on the left owns the selection, its panel is
// on the right. Outside of the frame (the page behind Open as tab) the panel is docked.
describe('StreamRequests in the frame of a service', () => {
  let Role: Component
  // the right side of the service, where the panel of the log on the left is shown
  let place: HTMLElement

  beforeEach(async () => {
    place = document.createElement('div')
    place.id = 'detail-panel-slot'
    document.body.append(place)
    api = await loadHttpDashboard()
    Element.prototype.scrollIntoView = vi.fn()
    StreamRequests = (await import('./StreamRequests.vue')).default
    const { provideLogRole } = await import('@/composables/log-role')
    Role = defineComponent({
      props: { role: String },
      setup(props) {
        provideLogRole(props.role as 'owner')
        return () => h(StreamRequests, { serviceName: 'Chat API' })
      },
    })
  })

  afterEach(() => {
    resetDashboard()
    place.remove()
  })

  const mountOwner = (query = '') => api.mountAt(Role, { role: 'owner' }, `/http/services/Chat API${query}#tab-streaming`)

  it('has Open as tab as an icon beside Pause, the page of the tab itself has none', async () => {
    const { wrapper } = await mountOwner('?refresh=5')

    expect(wrapper.get('a[aria-label="Open as tab"]').attributes('href')).toBe('/http/log/Chat%20API/streams?refresh=5')
    expect((await mountStreams()).wrapper.find('a[aria-label="Open as tab"]').exists()).toBe(false)
  })

  it('shows no chip, the log is the whole log of the tab', async () => {
    const { wrapper } = await mountOwner()

    expect(wrapper.find('.entry-chip').exists()).toBe(false)
  })

  it('shows the panel in the right side, with a button back that is shown where there is room for one side only', async () => {
    const { wrapper } = await mountOwner(`?request=${sseChat}`)

    await vi.waitFor(() => expect(place.querySelector('[aria-label="Request details"]')).not.toBeNull())
    expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(false)
    expect(wrapper.get('.log-layout').classes()).not.toContain('has-panel')
    const back = place.querySelector('.log-detail-back')!
    expect(text(back)).toBe('Streaming')
    expect(back.classList).toContain('narrow-only')
  })

  it('closes the panel with its button back and leaves the log without a selection', async () => {
    const { wrapper, router } = await mountOwner(`?request=${sseChat}`)
    await vi.waitFor(() => expect(place.querySelector('.log-detail-back')).not.toBeNull())

    place.querySelector<HTMLElement>('.log-detail-back')!.click()

    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBeUndefined())
    expect(router.currentRoute.value.fullPath).toBe('/http/services/Chat%20API#tab-streaming')
    expect(place.querySelector('[aria-label="Request details"]')).toBeNull()
    expect(wrapper.findAll('tbody tr')).toHaveLength(4)
  })
})
