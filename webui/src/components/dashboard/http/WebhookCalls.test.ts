import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of a selected row needs source view and ace for its Event Handlers
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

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

describe('WebhookCalls', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    WebhookCalls = (await import('./WebhookCalls.vue')).default
  })

  afterEach(resetDashboard)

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
})
