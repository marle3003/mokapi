import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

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
    expect(text(operation.get('[data-testid="operation-id"]').element)).toBe('newPet')
    expect(text(operation.get('[data-testid="summary"]').element)).toBe('Notify about the new pet')
  })

  it('has a flat header: the webhook as title beside its method, and no card', async () => {
    const view = await mountOperation()

    const header = view.get('.path-header')
    expect(header.get('h1').text()).toBe('newPet')
    expect(text(header.get('[data-testid="operation"]').element)).toBe('POST')
    // the dialogs of a parameter and of a header keep their content
    expect([...view.get('[data-testid="http-operation"]').element.querySelectorAll('.card')].filter(card => !card.closest('.modal'))).toHaveLength(0)
  })

  it('has the sections of every operation, then the calls', async () => {
    const view = await mountOperation()

    const sections = view.findAll('h2').map(h => h.text())
    expect(sections.slice(0, 3)).toEqual(['Parameters', 'Request body', 'Response'])
    expect(sections).toContain('Recent Webhook Calls')
  })

  it('shows the operation of the asked method only', async () => {
    const view = await mountOperation('petUpdated', 'put')

    const operation = view.get('[data-testid="http-operation"]')
    expect(text(operation.get('[data-testid="operation-id"]').element)).toBe('petUpdatedPut')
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

  describe('while its operations load, when loading fails and when the answer has none for the method', () => {
    // the operations of the webhook are answered by `answer`, everything else by the stub of the mock
    function answerWebhooksWith(answer: () => Promise<Response>) {
      const base = globalThis.fetch
      const stub = vi.fn((input: RequestInfo | URL, init?: RequestInit) => /\/webhooks\?/.test(String(input)) ? answer() : base(input, init))
      vi.stubGlobal('fetch', stub)
      return () => stub.mock.calls.filter(([input]) => /\/webhooks\?/.test(String(input))).length
    }

    it('says that the webhook is loading', async () => {
      answerWebhooksWith(() => new Promise(() => {}))

      const view = await mountOperation()

      expect(view.get('[role="status"]').text()).toBe('Loading the webhook "newPet"...')
      expect(view.find('[data-testid="http-operation"]').exists()).toBe(false)
    })

    it('says what could not be loaded and why, and loads again with Try again', async () => {
      const requests = answerWebhooksWith(() => Promise.resolve(new Response('boom', { status: 500, statusText: 'Internal Server Error' })))

      const view = await mountOperation()

      const alert = view.get('[role="alert"]')
      expect(alert.get('h3').text()).toBe('The webhook "newPet" could not be loaded')
      expect(alert.text()).toContain('Internal Server Error: boom')
      await alert.get('button').trigger('click')
      expect(requests()).toBe(2)
    })

    it('says so when the answer has no operation for the method', async () => {
      answerWebhooksWith(() => Promise.resolve(new Response('[]', { headers: { 'content-type': 'application/json' } })))

      const view = await mountOperation()

      expect(view.get('[role="alert"] h3').text()).toBe('POST newPet could not be shown')
      expect(view.find('[data-testid="http-operation"]').exists()).toBe(false)
    })
  })
})
