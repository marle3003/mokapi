import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let apps: typeof import('@/test-support/http-dashboard-api').apps
let HttpOperationView: typeof import('./HttpOperationView.vue').default

// POST /pet of the mock: parameters, security, a request body and a response with and one without a body
function operationOf(path: string, method: string, app = 'Swagger Petstore') {
  return apps.find(a => a.name === app)!.paths.find(p => p.path === path)!.operations.find(o => o.method === method) as unknown as HttpOperation
}

function mountView(operation: HttpOperation, slots: Record<string, string> = {}) {
  return mount(HttpOperationView, { props: { operation, path: '/pet' }, slots })
}

type View = ReturnType<typeof mountView>
const sectionNames = (view: View) => view.findAll('h2').map(h => h.text())
const bare = (extra: Partial<HttpOperation> = {}) => ({ method: 'get', summary: '', description: '', operationId: '', deprecated: false, status: 'valid', responses: [], ...extra }) as unknown as HttpOperation

describe('HttpOperationView', () => {
  beforeEach(async () => {
    apps = (await loadHttpDashboard()).apps
    HttpOperationView = (await import('./HttpOperationView.vue')).default
  })

  afterEach(resetDashboard)

  describe('description', () => {
    it('shows the summary, the description as Markdown and the operation ID', () => {
      const view = mountView(bare({ summary: 'Finds pets', description: 'Several **status** values', operationId: 'findPets' }))

      expect(view.get('[data-testid="summary"]').text()).toBe('Finds pets')
      expect(view.get('[data-testid="description"] strong').text()).toBe('status')
      expect(view.get('[data-testid="operation-id"]').text()).toBe('findPets')
    })

    it('shows only what the operation has', () => {
      const view = mountView(bare())

      expect(view.find('[data-testid="summary"]').exists()).toBe(false)
      expect(view.find('[data-testid="description"]').exists()).toBe(false)
      expect(view.find('.operation-meta').exists()).toBe(false)
    })

    it('marks a deprecated operation', () => {
      const view = mountView(bare({ deprecated: true }))

      expect(view.get('[data-testid="warning"]').text()).toContain('deprecated')
    })

    it('marks an operation with an override', () => {
      const view = mountView(bare({ override: { statusCode: 503 } as HttpOverride }))

      expect(view.get('[data-testid="override-badge"]').text()).toBe('override')
    })

    it('shows the webhook of a webhook operation before the description', () => {
      const view = mountView(bare({ summary: 'Notify' }), { target: '<span data-testid="webhook">newPet</span>' })

      expect(view.get('.path-header [data-testid="webhook"]').text()).toBe('newPet')
      expect(view.get('[data-testid="operation"]').text()).toBe('GET')
    })
  })

  describe('sections', () => {
    it('are Parameters, Security, Request body and Response in this order', () => {
      const view = mountView(operationOf('/pet', 'post'))

      expect(sectionNames(view).slice(0, 4)).toEqual(['Parameters', 'Security', 'Request body', 'Response'])
    })

    it('has the request body and the response side by side in one grid', () => {
      const view = mountView(operationOf('/pet', 'post'))

      const grid = view.get('.io-grid')
      expect(grid.findAll(':scope > section').map(s => s.get('h2').text())).toEqual(['Request body', 'Response'])
    })

    it('lists the parameters of the operation in a table', () => {
      const view = mountView(operationOf('/pet', 'post'))

      const section = view.get('section[aria-labelledby]')
      expect(section.get('h2').text()).toBe('Parameters')
      expect(section.get('table[aria-label="Parameters"] tbody').text()).toContain('$format')
    })

    it('says that an operation has no parameters', () => {
      const view = mountView(bare())

      expect(view.get('.io-block').get('h2').text()).toBe('Parameters')
      expect(view.get('.io-block .io-note').text()).toBe('This method has no parameters.')
      expect(view.find('table[aria-label="Parameters"]').exists()).toBe(false)
    })

    it('shows Security only for an operation that defines it', () => {
      expect(sectionNames(mountView(operationOf('/pet', 'post')))).toContain('Security')
      expect(sectionNames(mountView(bare()))).not.toContain('Security')
      expect(sectionNames(mountView(bare({ security: [] })))).not.toContain('Security')
    })

    it('lists the security schemes of the operation', () => {
      const view = mountView(operationOf('/pet', 'post'))

      const security = view.findAll('.io-block').find(b => b.get('h2').text() === 'Security')!
      expect(security.text()).toContain('foo (apiKey)')
      expect(security.text()).toContain('bearerAuth (http)')
    })
  })

  describe('request body and response', () => {
    it('say that a method has no request body and keep the response in its column', () => {
      const view = mountView(operationOf('/pet/{petId}', 'get'))

      const [request, response] = view.get('.io-grid').findAll(':scope > section')
      expect(request!.get('.io-note').text()).toBe('This method has no request body.')
      expect(response!.get('h2').text()).toBe('Response')
      expect(response!.find('pre').exists()).toBe(true)
    })

    it('say that a response has no body', async () => {
      const view = mountView(operationOf('/pet', 'post'))

      await view.get('.io-grid').findAll('.io-buttons button').find(b => b.text().startsWith('400'))!.trigger('click')

      const response = view.get('.io-grid').findAll(':scope > section')[1]!
      expect(response.get('.io-note').text()).toBe('This response has no body.')
      expect(response.find('.io-schema pre').exists()).toBe(false)
    })

    it('show the headers of a response below its schema', async () => {
      const view = mountView(operationOf('/pet', 'post'))

      await view.get('.io-grid').findAll('.io-buttons button').find(b => b.text().startsWith('400'))!.trigger('click')

      expect(view.get('.io-extra h3').text()).toBe('Headers')
      expect(view.get('.io-extra').text()).toContain('petId')
    })

    it('show no headers section for a response without headers', () => {
      const view = mountView(operationOf('/pet', 'post'))

      expect(view.find('.io-extra').exists()).toBe(false)
    })
  })

  it('shows what the operation is given in its slot below the response', () => {
    const view = mountView(bare(), { default: '<p data-testid="below">requests</p>' })

    const below = view.get('[data-testid="below"]')
    expect(below.element.compareDocumentPosition(view.get('.io-grid').element) & Node.DOCUMENT_POSITION_PRECEDING).toBeTruthy()
  })
})
