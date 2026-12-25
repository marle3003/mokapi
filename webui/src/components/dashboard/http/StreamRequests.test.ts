import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of a selected row needs source view and ace for its Event Handlers
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/http-dashboard-api')
let StreamRequests: typeof import('./StreamRequests.vue').default

const sseChat = 'ff000001-0000-4000-8000-000000000001'

async function mountStreams(serviceName = 'Chat API', query = '') {
  const { wrapper, router } = await api.mountAt(StreamRequests, { serviceName }, `/http/services/${serviceName}${query}`)
  const table = wrapper.get('table[data-testid="streams"]').element as HTMLTableElement
  const headers = [...table.querySelectorAll('thead th')].map(th => text(th))
  // time is formatted by the browser locale, the other columns are what the test asserts
  const rows = tableRows(table).map(cells => [...cells.slice(0, -2), cells[cells.length - 1]])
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

  it('lists the streams of an API, newest first, with format, events, size and duration', async () => {
    const { wrapper, headers, rows } = await mountStreams()

    expect(wrapper.get('h2').text()).toBe('Recent Streams')
    expect(headers).toEqual(['Method', 'URL', 'Format', 'Events', 'Size', 'Time', 'Duration'])
    expect(rows).toEqual([
      ['GET', 'http://127.0.0.1:18083/notifications', 'SSE', '1', '35 B', 'open'],
      ['GET', 'http://127.0.0.1:18083/chat/cut', 'SSE', '1200', '1.05 MB', '305 [ms]'],
      ['GET', 'http://127.0.0.1:18083/logs', 'JSONL', '2', '71 B', '305 [ms]'],
      ['GET', 'http://127.0.0.1:18083/chat', 'SSE', '3', '100 B', '305 [ms]'],
    ])
  })

  it('shows the full number of messages sent, also when the oldest are no longer kept', async () => {
    const { table } = await mountStreams()

    const counts = [...table.querySelectorAll('tbody tr')].map(tr => tr.querySelectorAll('td')[3])
    expect(counts.map(c => [text(c), c.getAttribute('title')])).toEqual([['1', null], ['1200', null], ['2', null], ['3', null]])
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
    expect(wrapper.findAll('tbody tr')[3].attributes('aria-selected')).toBe('true')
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
