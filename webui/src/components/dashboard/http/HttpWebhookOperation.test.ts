import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { field, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/http-dashboard-api')
let host: typeof import('@/test-support/breadcrumb-host')
let HttpWebhookOperation: typeof import('./HttpWebhookOperation.vue').default

const service = () => api.apps.find(a => a.name === 'Swagger Petstore') as unknown as HttpService

async function mountOperation(webhook = 'newPet', method = 'post') {
  const { wrapper } = await api.mountAt(host.withBreadcrumb(HttpWebhookOperation), { service: service(), webhook, method }, '/http/services/Swagger Petstore')
  await flushPromises()
  return wrapper
}

describe('HttpWebhookOperation', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    host = await import('@/test-support/breadcrumb-host')
    HttpWebhookOperation = (await import('./HttpWebhookOperation.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the Webhooks tab, the webhook and its method in the breadcrumb', async () => {
    const view = await mountOperation()

    expect(host.tailTexts(view)).toEqual(['Webhooks', 'newPet', 'POST'])
    expect(host.tailOf(view)[0].to).toEqual({ name: 'httpService', params: { service: 'Swagger Petstore' }, hash: '#tab-webhooks' })
  })

  it('shows the operation of the webhook with its method, name and summary', async () => {
    const view = await mountOperation()

    const operation = view.get('[data-testid="http-operation"]')
    expect(text(operation.get('[data-testid="operation"]').element)).toBe('POST')
    expect(text(operation.get('[data-testid="webhook"]').element)).toBe('newPet')
    expect(text(field(operation.element, 'Operation ID'))).toBe('newPet')
    expect(text(field(operation.element, 'Summary'))).toBe('Notify about the new pet')
  })

  it('shows the operation of the asked method only', async () => {
    const view = await mountOperation('petUpdated', 'put')

    const operation = view.get('[data-testid="http-operation"]')
    expect(text(field(operation.element, 'Operation ID'))).toBe('petUpdatedPut')
  })

  it('shows only the calls of this webhook', async () => {
    const view = await mountOperation('petUpdated', 'put')

    const rows = [...view.element.querySelectorAll('table[data-testid="webhook-calls"] tbody tr')]
    expect(rows).toHaveLength(1)
    expect(text(rows[0])).toContain('http://127.0.0.1:18081/pets/updated')
  })

  it('shows nothing for a webhook that is not known', async () => {
    const view = await mountOperation('unknown')

    expect(view.find('[data-testid="http-operation"]').exists()).toBe(false)
  })
})
