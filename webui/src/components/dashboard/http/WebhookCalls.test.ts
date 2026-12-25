import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of a selected row needs source view and ace for its Event Handlers
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
// the response body is shown through SourceView, which pulls in ace
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/http-dashboard-api')
let WebhookCalls: typeof import('./WebhookCalls.vue').default

const unreachable = 'ee000002-0000-4000-8000-000000000002'

async function mountCalls(props: Record<string, unknown> = {}, query = '') {
  const { wrapper, router } = await api.mountAt(WebhookCalls, { serviceName: 'Swagger Petstore', ...props }, `/http/services/Swagger Petstore${query}`)
  const table = wrapper.get('table[data-testid="webhook-calls"]').element as HTMLTableElement
  const headers = [...table.querySelectorAll('thead th')].map(th => text(th))
  // time and duration are formatted by the browser locale, the other columns are what the test asserts
  const rows = tableRows(table).map(cells => cells.slice(0, -2))
  return { wrapper, router, table, headers, rows }
}

// The log in a layout that has a place for the panel at the right edge of the view
async function mountDocked(query: string) {
  const { defineComponent, h, provide } = await import('vue')
  const { panelSlotId, panelSlotKey } = await import('@/composables/panel-slot')
  const slot = document.createElement('div')
  slot.id = panelSlotId
  document.body.append(slot)
  const Layout = defineComponent({
    setup: () => { provide(panelSlotKey, `#${panelSlotId}`); return () => h(WebhookCalls, { serviceName: 'Swagger Petstore' }) },
  })
  const { wrapper } = await api.mountAt(Layout, {}, `/http/services/Swagger Petstore${query}`)
  return { wrapper, slot }
}

describe('WebhookCalls', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    // jsdom has no layout, stepping to a row scrolls it into view
    Element.prototype.scrollIntoView = vi.fn()
    WebhookCalls = (await import('./WebhookCalls.vue')).default
  })

  afterEach(() => {
    document.getElementById('dashboard-panel-slot')?.remove()
    resetDashboard()
  })

  it('lies flat on the background, with a heading that names the table where the view has more than the calls', async () => {
    const { wrapper, table } = await mountCalls()

    expect(wrapper.find('.card').exists()).toBe(false)
    const heading = wrapper.get('h2')
    expect(heading.text()).toBe('Recent Webhook Calls')
    expect(heading.classes()).toContain('log-heading')
    expect(table.getAttribute('aria-labelledby')).toBe(heading.attributes('id'))
  })

  // with little room the Time column goes and the URL gets its time below it, see `plain-time-below` in dashboard.css
  it('hands the time of a call to its URL cell, which shows it below the URL where the table has little room', async () => {
    const { table } = await mountCalls()

    const rows = [...table.querySelectorAll('tbody tr')]
    expect(rows.length).toBeGreaterThan(0)
    for (const row of rows) {
      expect(row.querySelector('td.plain-url')!.getAttribute('data-time')).toBe(text(row.querySelector('td.plain-time-below')!))
    }
    expect(table.querySelector('th.plain-time-below')!.textContent).toBe('Time')
  })

  it('says there is no call yet instead of showing an empty table', async () => {
    const { wrapper } = await api.mountAt(WebhookCalls, { serviceName: 'Books API' }, '/http/services/Books API')

    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.get('.state-message').text()).toContain('No calls yet')
  })

  it('shows the details of a selected call in the panel slot of the layout, not in the list', async () => {
    const { wrapper, slot } = await mountDocked(`?request=${unreachable}`)

    expect(slot.querySelector('[aria-label="Request details"]')).not.toBeNull()
    expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(false)
  })

  it('leads back to the calls where the panel covers the view', async () => {
    const { slot } = await mountDocked(`?request=${unreachable}`)

    expect(text(slot.querySelector('.log-detail-back')!)).toBe('Calls')
  })

  it('lists the webhook calls of an API, newest first, and no incoming requests', async () => {
    const { headers, rows } = await mountCalls()

    expect(headers).toEqual(['Webhook', 'Method', 'URL', 'Status Code', 'Time', 'Duration'])
    expect(rows).toEqual([
      ['petUpdated', 'PUT', 'http://127.0.0.1:18081/pets/updated', '500 Internal Server Error'],
      ['newPet', 'POST', 'http://127.0.0.1:18082/pets?source=mokapi', 'failed'],
      ['newPet', 'POST', 'http://127.0.0.1:18081/pets?source=mokapi', '200 OK'],
    ])
  })

  it('leaves out the webhook column and other webhooks for one webhook operation', async () => {
    const { headers, rows } = await mountCalls({ webhook: 'newPet', method: 'post' })

    expect(headers).toEqual(['Method', 'URL', 'Status Code', 'Time', 'Duration'])
    expect(rows).toEqual([
      ['POST', 'http://127.0.0.1:18082/pets?source=mokapi', 'failed'],
      ['POST', 'http://127.0.0.1:18081/pets?source=mokapi', '200 OK'],
    ])
  })

  it('shows a call without response as failed with its error as title', async () => {
    const { table } = await mountCalls()

    const failed = [...table.querySelectorAll('td span.text-danger')]
    expect(failed.map(f => [text(f), f.getAttribute('title')])).toEqual([
      ['failed', expect.stringContaining('connection refused')],
    ])
  })

  it('links a row to the full view of the call', async () => {
    const { table, router } = await mountCalls()

    const link = [...table.querySelectorAll('a')].find(a => a.getAttribute('href')!.endsWith(unreachable))
    expect(link?.getAttribute('href')).toBe(router.resolve({ name: 'httpRequest', params: { id: unreachable } }).href)
  })

  it('opens the details of a selected call, also one without response', async () => {
    const { wrapper } = await mountCalls({}, `?request=${unreachable}`)

    const panel = wrapper.get('[aria-label="Request details"]')
    expect(panel.text()).toContain('connection refused')
    expect(panel.text()).toContain('No response was received.')
  })

  const box = (wrapper: Awaited<ReturnType<typeof mountCalls>>['wrapper']) => {
    const why = wrapper.get('[aria-label="Request details"] .problem-why')
    return [why.get('strong').text(), why.get('p').text()]
  }

  it('shows why a call was not delivered first in the panel', async () => {
    const { wrapper } = await mountCalls({}, `?request=${unreachable}`)

    expect(box(wrapper)).toEqual(['Not delivered', expect.stringContaining('connection refused')])
  })

  it('shows why a response does not match the specification', async () => {
    const { wrapper } = await mountCalls({}, '?request=ee000003-0000-4000-8000-000000000003')

    expect(box(wrapper)).toEqual(['500 Internal Server Error', 'response status code 500 is not defined in the webhook petUpdated'])
  })

  it('steps through the calls with Newer and Older of the panel', async () => {
    const { wrapper, router } = await mountCalls({}, `?request=${unreachable}`)
    const button = wrapper.findAll('[aria-label="Request details"] button').find(b => b.text() === 'Older')!

    await button.trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBe('ee000001-0000-4000-8000-000000000001'))
  })

  it('keeps the picked tab after the panel was closed', async () => {
    const { wrapper } = await mountCalls({}, `?request=${unreachable}`)
    await wrapper.findAll('[role="tab"]').find(t => t.text() === 'Headers')!.trigger('click')

    await wrapper.get('[aria-label="Request details"] .btn-close').trigger('click')
    await vi.waitFor(() => expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(false))
    await wrapper.get('table[data-testid="webhook-calls"] tbody tr').trigger('click')

    await vi.waitFor(() => expect(wrapper.find('[role="tab"][aria-selected="true"]').text()).toBe('Headers'))
  })
})
