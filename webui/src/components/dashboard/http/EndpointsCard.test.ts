import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text, tableRows } from '@/test-support/dom-queries'

// The links of the table come from the route helpers of the app, which the router mock leaves out.
vi.mock('@/router', async () => {
  const { httpPathRoute, httpOperationRoute } = await import('@/composables/breadcrumb')
  const mock = (await import('@/test-support/router-mock')).routerMock()
  return {
    ...mock,
    useRoute: () => ({
      httpPath: (service: Service, path: HttpPath) => httpPathRoute(service.name, path.path),
      httpOperation: (service: Service, path: HttpPath, operation: HttpOperationInfo) => httpOperationRoute(service.name, path.path, operation.method),
    }),
  }
})

let api: typeof import('@/test-support/http-dashboard-api')
let EndpointsCard: typeof import('./EndpointsCard.vue').default

const noTraffic = { requests_total: 0, requests_errors_total: 0, request_timestamp: 0 }

function operation(method: string, extra: Partial<HttpOperationInfo> = {}): HttpOperationInfo {
  return {
    method, summary: '', description: '', operationId: '', deprecated: false, tags: [], status: 'valid',
    metrics: noTraffic, ...extra,
  }
}

function path(name: string, operations: HttpOperationInfo[], extra: Partial<HttpPath> = {}): HttpPath {
  return { path: name, summary: '', description: '', status: 'valid', operations, ...extra }
}

function service(paths: HttpPath[], tags: HttpTag[] = []): HttpService {
  return { name: 'Shop', paths, tags, servers: [] } as unknown as HttpService
}

const shop = () => service([
  path('/orders', [
    operation('post', { tags: ['order'], metrics: { requests_total: 3, requests_errors_total: 1, request_timestamp: 1_700_000_000 } }),
    operation('get', { tags: ['order'], summary: 'List orders', metrics: { requests_total: 9, requests_errors_total: 0, request_timestamp: 1_700_000_100 } }),
  ], { summary: 'The orders of the shop' }),
  path('/pets/{petId}', [operation('get', { summary: 'Find a pet', tags: ['pet'] })]),
  path('/legacy', [operation('get', { deprecated: true })]),
], [{ name: 'order' }, { name: 'pet' }] as HttpTag[])

async function mountCard(props: { service: HttpService } = { service: shop() }) {
  const { wrapper, router } = await api.mountAt(EndpointsCard, props, '/http/services/Shop')
  return { wrapper, router }
}

const bodyRows = (wrapper: VueWrapper) => [...wrapper.element.querySelectorAll('tbody tr')]
// the cell of the path also holds the operations that a narrow view shows below it
const pathOf = (row: Element) => text(row.querySelector('[data-row-target]'))
const pathsOf = (wrapper: VueWrapper) => bodyRows(wrapper).map(pathOf)
const rowOf = (wrapper: VueWrapper, pathName: string) => bodyRows(wrapper).find(row => pathOf(row) === pathName)!

async function filterBy(wrapper: VueWrapper, value: string) {
  await wrapper.get('input[type="search"]').setValue(value)
  await flushPromises()
}

describe('EndpointsCard', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    EndpointsCard = (await import('./EndpointsCard.vue')).default
  })

  afterEach(resetDashboard)

  describe('table', () => {
    it('has the columns Path, Operations, Summary, Requests, Failed and Last, named Paths', async () => {
      const { wrapper } = await mountCard()

      const table = wrapper.get('table')
      expect(table.attributes('aria-label')).toBe('Paths')
      expect(table.findAll('th').map(th => th.text())).toEqual(['Path', 'Operations', 'Summary', 'Requests', 'Failed', 'Last'])
      expect(table.findAll('th').find(th => th.text() === 'Last')!.attributes('title')).toBe('Time of the last request')
    })

    it('has no title and no card: the tab names the table', async () => {
      const { wrapper } = await mountCard()

      expect(wrapper.find('h2').exists()).toBe(false)
      expect(wrapper.find('.card').exists()).toBe(false)
    })

    it('lists the paths from A to Z with their operations, summary, requests and failures', async () => {
      const { wrapper } = await mountCard()

      const rows = tableRows(wrapper.get('table').element)
      expect(pathsOf(wrapper)).toEqual(['/legacy deprecated', '/orders', '/pets/{petId}'])
      expect(rows.map(r => r.slice(1).map(c => c.replace(/\s+/g, ' ')))).toEqual([
        ['GET', '', '0', '0', 'never'],
        ['GET POST', 'The orders of the shop', '12', '1', expect.stringMatching(/\d{4}-\d{2}-\d{2}|\d{2}:\d{2}/)],
        ['GET', 'Find a pet', '0', '0', 'never'],
      ])
    })

    it('shows the summary of the only operation when the path has none', async () => {
      const { wrapper } = await mountCard()

      expect(text(rowOf(wrapper, '/pets/{petId}').children[2])).toBe('Find a pet')
    })

    it('mutes a zero and marks failures in the error color', async () => {
      const { wrapper } = await mountCard()

      const orders = rowOf(wrapper, '/orders')
      expect(orders.children[3].classList.contains('num-muted')).toBe(false)
      expect(orders.children[4].classList.contains('num-failure')).toBe(true)
      const pets = rowOf(wrapper, '/pets/{petId}')
      expect(pets.children[3].classList.contains('num-muted')).toBe(true)
      expect(pets.children[4].classList.contains('num-muted')).toBe(true)
      expect(pets.children[4].classList.contains('num-failure')).toBe(false)
    })

    it('shows a service without traffic with zeros and never, the table stays', async () => {
      const { wrapper } = await mountCard({ service: service([path('/a', [operation('get')]), path('/b', [operation('get')])]) })

      expect(wrapper.find('table').exists()).toBe(true)
      expect(tableRows(wrapper.get('table').element).map(r => r.slice(3))).toEqual([['0', '0', 'never'], ['0', '0', 'never']])
    })

    it('says so when the service has no paths, and offers no filter', async () => {
      const { wrapper } = await mountCard({ service: service([]) })

      expect(wrapper.get('h3').text()).toBe('No paths')
      expect(wrapper.find('table').exists()).toBe(false)
      expect(wrapper.find('input[type="search"]').exists()).toBe(false)
    })

    // the API leaves an empty list out of the JSON
    it('says so when the API leaves out the paths', async () => {
      const { wrapper } = await mountCard({ service: { name: 'Shop', servers: [] } as unknown as HttpService })

      expect(wrapper.get('h3').text()).toBe('No paths')
      expect(wrapper.find('table').exists()).toBe(false)
    })

    it('shows a path without operations as a row with zeros and never', async () => {
      const withoutOperations = { path: '/empty', status: 'valid' } as HttpPath
      const { wrapper } = await mountCard({ service: service([withoutOperations]) })

      expect(tableRows(wrapper.get('table').element).map(r => r.slice(3))).toEqual([['0', '0', 'never']])
      expect(pathsOf(wrapper)).toEqual(['/empty'])
    })

    it('keeps the badge of an override, the mark of a deprecated and of an invalid operation', async () => {
      const paths = [path('/p', [
        operation('get', { override: { since: '2026-01-01T00:00:00Z' } }),
        operation('post', { deprecated: true }),
        operation('delete', { status: 'invalid', errors: [{ message: 'broken' } as Error] }),
      ])]
      const { wrapper } = await mountCard({ service: service(paths) })

      const cell = wrapper.get('tbody tr').findAll('td')[1]
      expect(cell.findAll('.badge').map(b => text(b.element))).toEqual(['GET', 'override', 'POST', 'DELETE'])
      expect(cell.findAll('.bi-exclamation-triangle-fill')).toHaveLength(1)
      expect(cell.find('[title="broken"]').classes()).toContain('border-danger')
    })

    it('links the path and every operation, with a pin for the path', async () => {
      const { wrapper, router } = await mountCard()

      const [pathCell, operationsCell] = [...rowOf(wrapper, '/orders').children]
      const links = (cell: Element) => [...cell.querySelectorAll('a')].map(a => [text(a), a.getAttribute('href')])
      const operation = (method: string) => router.resolve({ name: 'httpEndpoint', params: { service: 'Shop', endpoint: ['orders', method] } }).href
      expect(links(operationsCell)).toEqual([['GET', operation('get')], ['POST', operation('post')]])
      expect(links(pathCell)[0]).toEqual(['/orders', router.resolve({ name: 'httpEndpoint', params: { service: 'Shop', endpoint: ['orders'] } }).href])
      expect(pathCell.querySelector('[aria-label="Pin /orders"]')).not.toBeNull()
    })

    it('offers the operations below the path too, for a view that is too narrow for their column', async () => {
      const { wrapper } = await mountCard()

      const [pathCell, operationsCell] = [...rowOf(wrapper, '/orders').children]
      const below = pathCell.querySelector('.operations-below')!
      expect([...below.querySelectorAll('.badge')].map(b => text(b))).toEqual(['GET', 'POST'])
      expect(operationsCell.classList.contains('col-operations')).toBe(true)
      expect(wrapper.get('th.col-operations').text()).toBe('Operations')
    })

    it('marks Summary and Last, so that a narrow view can leave them out', async () => {
      const { wrapper } = await mountCard()

      expect(wrapper.findAll('th.col-summary').map(th => th.text())).toEqual(['Summary'])
      expect(wrapper.findAll('th.col-last').map(th => th.text())).toEqual(['Last'])
      const row = rowOf(wrapper, '/orders')
      expect(row.children[2].classList.contains('col-summary')).toBe(true)
      expect(row.children[5].classList.contains('col-last')).toBe(true)
    })

    it('strikes through a path whose operations are all deprecated, with a text for screen readers', async () => {
      const { wrapper } = await mountCard()

      const link = rowOf(wrapper, '/legacy deprecated').querySelector('a.deprecated')!
      expect(link.getAttribute('title')).toBe('deprecated')
      expect(link.querySelector('.visually-hidden')?.textContent).toBe(' deprecated')
    })

    it('leaves the tags of the service as they are', async () => {
      const subject = shop()
      subject.tags = [{ name: 'order' }] as HttpTag[]

      await mountCard({ service: subject })

      // the tag "pet" comes from an operation: it is offered, but not added to the service
      expect(subject.tags).toEqual([{ name: 'order' }])
    })
  })

  describe('text filter', () => {
    it('is in the same row as the tag filter and the grouping', async () => {
      const { wrapper } = await mountCard()

      const filter = wrapper.get('input[type="search"]')
      expect(filter.attributes('aria-label')).toBe('Filter paths')
      const row = filter.element.parentElement!
      expect(row.querySelector('fieldset')).not.toBeNull()
      expect(row.querySelector('[aria-label="Group rows"]')).not.toBeNull()
    })

    it('keeps the paths that contain the text, in any case', async () => {
      const { wrapper } = await mountCard()

      await filterBy(wrapper, 'PETS')

      expect(pathsOf(wrapper)).toEqual(['/pets/{petId}'])
    })

    it('looks at the summary of the path and of its only operation', async () => {
      const { wrapper } = await mountCard()

      await filterBy(wrapper, 'shop')
      expect(pathsOf(wrapper)).toEqual(['/orders'])

      await filterBy(wrapper, 'find a pet')
      expect(pathsOf(wrapper)).toEqual(['/pets/{petId}'])
    })

    it('goes together with the tag filter', async () => {
      const { wrapper } = await mountCard()
      // unchecking "order" leaves the tag "pet"
      await wrapper.get('input[id="order"]').trigger('change')
      await flushPromises()
      expect(pathsOf(wrapper)).toEqual(['/pets/{petId}'])

      await filterBy(wrapper, 'orders')

      expect(wrapper.text()).toContain('No match for "orders"')
    })

    it('says that nothing matches, and Clear filter brings the table back', async () => {
      const { wrapper } = await mountCard()

      await filterBy(wrapper, 'zzz')

      expect(wrapper.get('h3').text()).toBe('No match for "zzz"')
      expect(wrapper.find('table').exists()).toBe(false)
      // the filter stays to correct the text
      expect(wrapper.find('input[type="search"]').exists()).toBe(true)

      await wrapper.findAll('button').find(b => b.text() === 'Clear filter')!.trigger('click')

      expect((wrapper.get('input[type="search"]').element as HTMLInputElement).value).toBe('')
      expect(bodyRows(wrapper)).toHaveLength(3)
    })

    it('is not saved: a table mounted later starts without it', async () => {
      const first = await mountCard()
      await filterBy(first.wrapper, 'pets')
      first.wrapper.unmount()

      const { wrapper } = await mountCard()

      expect((wrapper.get('input[type="search"]').element as HTMLInputElement).value).toBe('')
      expect(bodyRows(wrapper)).toHaveLength(3)
    })
  })

  describe('grouped by tag', () => {
    it('shows the headings over the rows of their tag, spanning all six columns', async () => {
      const { wrapper } = await mountCard()

      await wrapper.findAll('[aria-label="Group rows"] button')[1].trigger('click')
      await flushPromises()

      const headings = wrapper.findAll('.tag-group-heading th')
      expect(headings.map(h => h.text())).toEqual(['order', 'pet', 'Untagged'])
      expect(headings.every(h => h.attributes('colspan') === '6')).toBe(true)
    })

    it('filters the rows inside the groups', async () => {
      const { wrapper } = await mountCard()
      await wrapper.findAll('[aria-label="Group rows"] button')[1].trigger('click')

      await filterBy(wrapper, 'pets')

      expect(wrapper.findAll('.tag-group-heading th').map(h => h.text())).toEqual(['pet'])
    })
  })
})
