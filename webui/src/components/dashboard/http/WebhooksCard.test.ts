import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/http-dashboard-api')
let WebhooksCard: typeof import('./WebhooksCard.vue').default

const petstore = () => api.apps.find(a => a.name === 'Swagger Petstore') as unknown as HttpService

async function mountCard() {
  const { wrapper, router } = await api.mountAt(WebhooksCard, { service: petstore() }, '/http/services/Swagger Petstore')
  const rows = [...wrapper.element.querySelectorAll('tbody tr')]
  return { wrapper, router, rows }
}

describe('WebhooksCard', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    WebhooksCard = (await import('./WebhooksCard.vue')).default
  })

  afterEach(resetDashboard)

  it('lies flat on the background, named by its tab and not by a title', async () => {
    const { wrapper } = await mountCard()

    expect(wrapper.find('.card').exists()).toBe(false)
    expect(wrapper.find('h2').exists()).toBe(false)
    expect(wrapper.get('table').attributes('aria-label')).toBe('Webhooks')
  })

  it('lists the webhooks by name with their methods in a fixed order and summary', async () => {
    const { wrapper } = await mountCard()

    const table = wrapper.get('table[data-testid="webhooks"]').element as HTMLTableElement
    expect(tableRows(table)).toEqual([
      ['POST', 'inventoryLow', ''],
      ['POST', 'newPet', 'A new pet is in the store'],
      ['POST PUT', 'petUpdated', 'A pet changed in the store'],
    ])
  })

  it('shows the summary of the only operation when the webhook has none', async () => {
    const service = { ...petstore(), webhooks: [{ name: 'newPet', operations: [{ method: 'post', summary: 'Notify', deprecated: false }] }] }
    const { wrapper } = await api.mountAt(WebhooksCard, { service }, '/http/services/Swagger Petstore')

    expect(text(wrapper.get('tbody tr td:last-child').element)).toBe('Notify')
  })

  it('links every method and the name to the webhook operation', async () => {
    const { rows, router } = await mountCard()

    const petUpdated = rows[2]
    const links = [...petUpdated.querySelectorAll('a')]
    const href = (method: string) => router.resolve({ name: 'httpWebhook', params: { service: 'Swagger Petstore', webhook: 'petUpdated', method } }).href
    expect(links.map(l => [text(l), l.getAttribute('href')])).toEqual([
      ['POST', href('post')],
      ['PUT', href('put')],
      ['petUpdated', href('post')],
    ])
  })

  it('marks a deprecated method and strikes through a webhook that is only deprecated', async () => {
    const { rows } = await mountCard()

    expect(rows[2].querySelectorAll('.badge .bi-exclamation-triangle-fill')).toHaveLength(1)
    expect(rows[2].querySelector('a.deprecated')).toBeNull()

    const service = { ...petstore(), webhooks: [{ name: 'old', operations: [{ method: 'post', deprecated: true }] }] }
    const { wrapper } = await api.mountAt(WebhooksCard, { service }, '/http/services/Swagger Petstore')
    expect(wrapper.find('a.deprecated').attributes('title')).toBe('deprecated')
  })
})
