import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/http-dashboard-api')
let HttpWebhookOperation: typeof import('./HttpWebhookOperation.vue').default

const service = () => api.apps.find(a => a.name === 'Swagger Petstore') as unknown as HttpService

async function mountOperation(webhook = 'newPet', method = 'post') {
  const { wrapper } = await api.mountAt(HttpWebhookOperation, { service: service(), webhook, method }, '/http/services/Swagger Petstore')
  await flushPromises()
  return wrapper
}

type View = Awaited<ReturnType<typeof mountOperation>>
const buttons = (view: View) => view.findAll('[role="group"][aria-label="Method"] [role="button"]')
const labels = (view: View) => buttons(view).map(b => text(b.element))
const pressed = (view: View) => buttons(view).filter(b => b.attributes('aria-pressed') === 'true').map(b => text(b.element))

describe('HttpWebhookOperation', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    HttpWebhookOperation = (await import('./HttpWebhookOperation.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the operation of the webhook with its method, name and summary', async () => {
    const view = await mountOperation()

    const operation = view.get('[data-testid="http-operation"]')
    expect(pressed(view)).toEqual(['POST'])
    expect(text(view.get('[data-testid="webhook"]').element)).toBe('newPet')
    expect(text(operation.get('[data-testid="operation-id"]').element)).toBe('newPet')
    expect(text(operation.get('[data-testid="summary"]').element)).toBe('Notify about the new pet')
  })

  it('has a flat header: the webhook as title with a button for its method, and no card', async () => {
    const view = await mountOperation()

    const header = view.get('.path-header')
    expect(header.get('h1').text()).toBe('newPet')
    expect(pressed(view)).toEqual(['POST'])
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

  describe('methods', () => {
    it('has a button for the method of a webhook with one, which is the shown one', async () => {
      const view = await mountOperation('newPet', 'post')

      expect(view.get('[role="group"]').attributes('aria-label')).toBe('Method')
      expect(labels(view)).toEqual(['POST'])
      expect(pressed(view)).toEqual(['POST'])
    })

    it('has a button for each method of a webhook with several, in the order of the paths', async () => {
      const view = await mountOperation('petUpdated', 'put')

      expect(labels(view)).toEqual(['POST', 'PUT'])
      expect(pressed(view)).toEqual(['PUT'])
    })

    it('links each button to the webhook with that method', async () => {
      const { wrapper: view, router } = await api.mountAt(HttpWebhookOperation, { service: service(), webhook: 'petUpdated', method: 'put' }, '/http/services/Swagger Petstore')
      await flushPromises()

      const links = view.findAll('a[role="button"]').map(a => a.attributes('href'))
      expect(links).toEqual(['post', 'put'].map(method => router.resolve({ name: 'httpWebhook', params: { service: 'Swagger Petstore', webhook: 'petUpdated', method } }).href))
    })

    it('marks a deprecated method on its button', async () => {
      const view = await mountOperation('petUpdated', 'put')

      expect(buttons(view)[0].find('.bi-exclamation-triangle-fill').exists()).toBe(true)
      expect(buttons(view)[1].find('.bi-exclamation-triangle-fill').exists()).toBe(false)
    })

    it('shows the operation and the calls of the other method without loading the webhook again', async () => {
      const requests = vi.spyOn(globalThis, 'fetch')
      const view = await mountOperation('petUpdated', 'put')
      const loads = () => requests.mock.calls.filter(([input]) => /\/webhooks\?/.test(String(input))).length
      expect(text(view.get('[data-testid="operation-id"]').element)).toBe('petUpdatedPut')
      expect(loads()).toBe(1)

      await view.setProps({ method: 'post' })
      await flushPromises()

      expect(text(view.get('[data-testid="operation-id"]').element)).toBe('petUpdatedPost')
      expect(pressed(view)).toEqual(['POST'])
      expect(loads()).toBe(1)
    })

    it('shows the calls of the selected method only', async () => {
      const view = await mountOperation('newPet', 'post')

      const rows = [...view.element.querySelectorAll('table.log-table tbody tr')]
      expect(rows.map(r => r.getAttribute('data-event-id'))).toEqual(['ee000002-0000-4000-8000-000000000002', 'ee000001-0000-4000-8000-000000000001'])
    })
  })

  it('shows only the calls of this webhook', async () => {
    const view = await mountOperation('petUpdated', 'put')

    const rows = [...view.element.querySelectorAll('table.log-table tbody tr')]
    expect(rows.map(r => r.getAttribute('data-event-id'))).toEqual(['ee000003-0000-4000-8000-000000000003'])
    expect(text(rows[0]!.querySelector('.log-name'))).toBe('petUpdated')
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
