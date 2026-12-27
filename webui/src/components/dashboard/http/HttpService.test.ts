import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { answerBefore } from '@/test-support/dashboard-api'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { click, region, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))
// the operation of a path is shown by SourceView, which pulls in ace
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/http-dashboard-api')
let HttpService: typeof import('./HttpService.vue').default

const books = '/http/services/Books%20API'
const petstore = '/http/services/Swagger%20Petstore'

const mounted: VueWrapper[] = []

// The view of a service with its real children (list, log, path, overview), attached to the document: the panel of the log on the
// left is teleported to the right side.
async function mountService(location: string) {
  const { wrapper, router } = await api.mountAt(HttpService, {}, location, true)
  mounted.push(wrapper)
  const entries = () => [...wrapper.element.querySelectorAll('.entry-list a.entry-link')]
  const entry = (name: string) => entries().find(link => link.getAttribute('data-entry') === name)!
  const path = () => wrapper.find('[data-testid="http-path"]')
  const logRows = (place: '.sides-left' | '.detail-scroll') => [...wrapper.element.querySelectorAll(`${place} tbody tr`)]
  return { wrapper, router, entries, entry, path, logRows }
}

describe('HttpService', () => {
  beforeEach(async () => {
    // jsdom has no layout: the room of the frame is wide
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => 1400)
    Element.prototype.scrollIntoView = vi.fn()
    api = await loadHttpDashboard()
    HttpService = (await import('./HttpService.vue')).default
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    delete (Element.prototype as Partial<Element>).scrollIntoView
    vi.restoreAllMocks()
    resetDashboard()
  })

  describe('the chip of the path in the log on the left', () => {
    it('names the method that the path view shows when the URL has none', async () => {
      const { wrapper, router, path, logRows } = await mountService(`${books}/paths/books`)
      const post = [...path().element.querySelectorAll('.method-button')].find(button => text(button)?.startsWith('POST'))
      await click(post)
      expect(router.currentRoute.value.path).toBe(`${books}/paths/books/post`)
      router.back()
      await flushPromises()
      expect(router.currentRoute.value.path).toBe(`${books}/paths/books`)
      expect(logRows('.detail-scroll')).toHaveLength(6)

      await click(logRows('.detail-scroll')[0])

      expect(router.currentRoute.value.query.request).toBeDefined()
      expect(text(wrapper.get('.sides-left .entry-chip').element)).toBe('Path: GET /books')
    })
  })

  describe('a request of a path', () => {
    it('shows the log filtered by the path on the left and the request on the right, for the address of an operation too', async () => {
      const getRequest = 'dd000008-0000-4000-8000-000000000008'
      const { wrapper, logRows } = await mountService(`${books}/paths/books/get?request=${getRequest}`)

      expect(text(wrapper.get('[role="tab"][aria-selected="true"]').element)).toBe('Requests')
      expect(text(wrapper.get('.sides-left .entry-chip').element)).toBe('Path: GET /books')
      expect(logRows('.sides-left')).toHaveLength(6)
      expect(logRows('.sides-left').filter(row => row.getAttribute('aria-selected') === 'true').map(row => row.getAttribute('data-event-id'))).toEqual([getRequest])
      expect(wrapper.find('.detail-panel-place .log-detail-panel').exists()).toBe(true)
    })
  })

  describe('a path that is not there', () => {
    it('says so on the right while the list still works', async () => {
      const { wrapper, entries, entry, path } = await mountService(`${petstore}/paths/does/not/exist`)

      expect(text(wrapper.get('.detail-side h3').element)).toBe("Path 'does/not/exist' not found")
      expect(entries()).toHaveLength(4)
      expect(wrapper.find('.entry-list [aria-current]').exists()).toBe(false)
      expect(path().exists()).toBe(false)

      await click(entry('/pet/{petId}'))

      expect(text(path().get('[data-testid="path"]').element)).toBe('/pet/{petId}')
    })
  })

  describe('the overview', () => {
    it('shows the errors of the specification above the last failures', async () => {
      const service = await (await fetch('/api/services/http/Swagger%20Petstore')).json()
      service.paths[0].status = 'invalid'
      service.paths[0].errors = [{ message: 'schema of /pet is invalid' }]
      answerBefore(url => url.pathname === '/api/services/http/Swagger%20Petstore'
        ? new Response(JSON.stringify(service), { headers: { 'content-type': 'application/json' } })
        : undefined)
      const { wrapper } = await mountService(petstore)

      const errors = region(wrapper.element, 'Errors')
      const failedLast = region(wrapper.element, 'Failed last')
      expect(text(errors)).toContain('schema of /pet is invalid')
      expect(errors.compareDocumentPosition(failedLast) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    })
  })
})
