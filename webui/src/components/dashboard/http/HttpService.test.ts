import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { answerBefore, refreshAll } from '@/test-support/dashboard-api'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { click, region, tabNames, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))
// the operation of a path is shown by SourceView, which pulls in ace
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/http-dashboard-api')
let HttpService: typeof import('./HttpService.vue').default

const books = '/http/services/Books%20API'
const petstore = '/http/services/Swagger%20Petstore'
const chat = '/http/services/Chat%20API'
// the oldest of the four streams of the Chat API (e2e/mocks/http.ts)
const sseChat = 'ff000001-0000-4000-8000-000000000001'

const mounted: VueWrapper[] = []

// The room of the frame in px: wide, or 700 px (below 760 px one side is shown)
let room = 1400

// The view of a service with its real children (list, log, path, overview), attached to the document: the panel of the log on the
// left is teleported to the right side.
async function mountService(location: string) {
  const { wrapper, router } = await api.mountAt(HttpService, {}, location, true)
  mounted.push(wrapper)
  const entries = () => [...wrapper.element.querySelectorAll('.entry-list a.entry-link')]
  const entry = (name: string) => entries().find(link => link.getAttribute('data-entry') === name)!
  const path = () => wrapper.find('[data-testid="http-path"]')
  const logRows = (place: '.sides-left' | '.detail-scroll') => [...wrapper.element.querySelectorAll(`${place} tbody tr`)]
  const selectedRows = () => logRows('.sides-left').filter(row => row.getAttribute('aria-selected') === 'true').map(row => row.getAttribute('data-event-id'))
  const panel = () => wrapper.find('.detail-panel-place .log-detail-panel')
  // the right side: its name, the calls or the overview in it
  const right = () => wrapper.get('.detail-side')
  const rightRows = () => [...right().element.querySelectorAll('tbody tr')]
  const version = () => wrapper.find('[data-testid="service-version"]')
  const webhook = () => wrapper.find('[data-testid="webhook"]')
  const operationId = () => text(wrapper.get('[data-testid="operation-id"]').element)
  const methodButtons = () => [...wrapper.element.querySelectorAll('[role="group"][aria-label="Method"] [role="button"]')]
  const openOverview = () => click(wrapper.get('[data-testid="service-name"]').element)
  const tab = (name: string) => wrapper.findAll('[role="tab"]').find(t => t.text().startsWith(name))!
  const clickTab = async (name: string) => {
    await tab(name).trigger('click')
    await flushPromises()
  }
  return { wrapper, router, entries, entry, path, logRows, selectedRows, panel, clickTab, right, rightRows, version, webhook, operationId, methodButtons, openOverview }
}

describe('HttpService', () => {
  beforeEach(async () => {
    // jsdom has no layout: the room of the frame is what the test says
    room = 1400
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => room)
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

  describe('the tabs', () => {
    it('has a Streaming tab between Requests and Servers for an API with streaming operations, one without has none', async () => {
      const withStreams = await mountService(chat)

      expect(tabNames(withStreams.wrapper)).toEqual(['Paths 4', 'Requests', 'Streaming', 'Servers', 'Configs'])

      const without = await mountService(books)

      expect(tabNames(without.wrapper).map(name => name.split(' ')[0])).toEqual(['Paths', 'Requests', 'Servers', 'Configs'])
    })
  })

  describe('the tab Streaming', () => {
    it('shows the log of the streams only while the tab is active', async () => {
      const { wrapper, logRows, clickTab } = await mountService(`${chat}#tab-streaming`)
      expect(logRows('.sides-left')).toHaveLength(4)

      await clickTab('Paths')

      expect(wrapper.find('.sides-left table').exists()).toBe(false)
      expect(logRows('.sides-left')).toHaveLength(0)
    })

    it('opens the panel of a stream for the address and closes it with another tab', async () => {
      const { logRows, selectedRows, panel, clickTab } = await mountService(`${chat}?request=${sseChat}#tab-streaming`)

      expect(panel().exists()).toBe(true)
      expect(selectedRows()).toEqual([sseChat])
      expect(logRows('.sides-left')).toHaveLength(4)

      await clickTab('Paths')

      expect(panel().exists()).toBe(false)
    })
  })

  describe('the tab Webhooks', () => {
    const petstoreTabs = ['Paths 4', 'Webhooks', 'Requests', 'Servers', 'Configs']
    const webhookCalls = ['PUT petUpdated', 'POST newPet', 'POST newPet']

    it('has a Webhooks tab after Paths for an API with webhooks, one without has none', async () => {
      const withWebhooks = await mountService(petstore)

      expect(tabNames(withWebhooks.wrapper)).toEqual(petstoreTabs)

      const without = await mountService(books)

      expect(tabNames(without.wrapper).map(name => name.split(' ')[0])).toEqual(['Paths', 'Requests', 'Servers', 'Configs'])
    })

    it('shows Paths 0 and says it has no paths for an API with only webhooks', async () => {
      // the API leaves the list of paths out of the JSON when the specification has none
      const service = await (await fetch('/api/services/http/Swagger%20Petstore')).json()
      delete service.paths
      answerBefore(url => url.pathname === '/api/services/http/Swagger%20Petstore'
        ? new Response(JSON.stringify(service), { headers: { 'content-type': 'application/json' } })
        : undefined)

      const { wrapper, entries } = await mountService(petstore)

      expect(tabNames(wrapper)).toEqual(['Paths 0', 'Webhooks', 'Requests', 'Servers', 'Configs'])
      expect(text(wrapper.get('.entry-list h3').element)).toBe('No paths')
      expect(entries()).toHaveLength(0)
    })

    it('lists the webhooks sorted by name, one line each, without method badges, the summary as tooltip', async () => {
      const { wrapper, router, entries, entry, clickTab } = await mountService(petstore)

      await clickTab('Webhooks')

      expect(router.currentRoute.value.fullPath).toBe(`${petstore}#tab-webhooks`)
      expect(entries().map(link => text(link))).toEqual(['inventoryLow', 'newPet', 'petUpdated'])
      expect(wrapper.find('.entry-list .badge, .entry-list table').exists()).toBe(false)
      expect(entry('newPet').closest('li')!.title).toBe('A new pet is in the store')
      expect(entry('petUpdated').closest('li')!.title).toBe('A pet changed in the store')
    })

    // `petSold: { summary: ... }` in the specification: the API leaves the list of operations out of the JSON
    // The test can change `webhooks` like a reload of the file does.
    async function serveWebhookWithoutOperations() {
      const service = await (await fetch('/api/services/http/Swagger%20Petstore')).json()
      service.webhooks.push({ name: 'petSold', summary: 'Planned, not described yet' })
      answerBefore(url => url.pathname === '/api/services/http/Swagger%20Petstore'
        ? new Response(JSON.stringify(service), { headers: { 'content-type': 'application/json' } })
        : undefined)
      return (name: string) => service.webhooks.find((w: HttpWebhook) => w.name === name) as HttpWebhook
    }

    it('lists a webhook without operations beside the others', async () => {
      await serveWebhookWithoutOperations()
      const { wrapper, router, entry, clickTab } = await mountService(petstore)

      await clickTab('Webhooks')

      expect([...wrapper.element.querySelectorAll('.entry-list .entry-name')].map(name => text(name)))
        .toEqual(['inventoryLow', 'newPet', 'petSold', 'petUpdated'])

      await click(entry('newPet'))
      expect(router.currentRoute.value.path).toBe(`${petstore}/webhooks/newPet/post`)
    })

    it('opens a webhook without operations from the list and says that it has none', async () => {
      await serveWebhookWithoutOperations()
      const { wrapper, router, entry, webhook, methodButtons } = await mountService(`${petstore}/webhooks/newPet/post`)

      await click(entry('petSold'))

      expect(router.currentRoute.value.path).toBe(`${petstore}/webhooks/petSold`)
      expect(text(webhook().element)).toBe('petSold')
      expect(text(wrapper.get('.path-empty').element)).toBe('This webhook has no operations.')
      expect(methodButtons()).toHaveLength(0)
      expect(entry('petSold').getAttribute('aria-current')).toBe('page')
      expect(wrapper.find('.detail-side [role="alert"], .detail-side [role="status"]').exists()).toBe(false)
    })

    it('says nothing else while the request for the operations of such a webhook fails', async () => {
      await serveWebhookWithoutOperations()
      answerBefore(url => url.pathname.endsWith('/webhooks') ? new Response('broken', { status: 500 }) : undefined)
      const { wrapper } = await mountService(`${petstore}/webhooks/petSold`)

      expect(text(wrapper.get('.path-empty').element)).toBe('This webhook has no operations.')
      expect(wrapper.find('.detail-side [role="alert"]').exists()).toBe(false)
    })

    it('follows the specification when a webhook gets its first operation while its view is open', async () => {
      const webhookOf = await serveWebhookWithoutOperations()
      const { wrapper, methodButtons } = await mountService(`${petstore}/webhooks/petSold?refresh=1`)
      expect(wrapper.find('.path-empty').exists()).toBe(true)

      webhookOf('petSold').operations = [{ method: 'post', deprecated: false }]
      await refreshAll()

      expect(wrapper.find('.path-empty').exists()).toBe(false)
      expect(methodButtons().map(button => text(button)?.toUpperCase())).toEqual(['POST'])
    })

    it('says so when a webhook loses its last operation while its view is open, the list still works', async () => {
      const webhookOf = await serveWebhookWithoutOperations()
      const { wrapper, router, entry, entries, operationId } = await mountService(`${petstore}/webhooks/newPet/post?refresh=1`)
      expect(operationId()).toBeTruthy()

      delete webhookOf('newPet').operations
      await refreshAll()

      expect(text(wrapper.get('.detail-side h3').element)).toBe("Webhook 'POST newPet' not found")
      expect(entries()).toHaveLength(4)
      await click(entry('newPet'))
      expect(router.currentRoute.value.path).toBe(`${petstore}/webhooks/newPet`)
      expect(text(wrapper.get('.path-empty').element)).toBe('This webhook has no operations.')
    })

    it('shows the first method for the address of a webhook without a method', async () => {
      const { operationId, methodButtons } = await mountService(`${petstore}/webhooks/newPet`)
      const { operationId: withMethod } = await mountService(`${petstore}/webhooks/newPet/post`)

      expect(operationId()).toBe(withMethod())
      expect(methodButtons().length).toBeGreaterThanOrEqual(1)
    })

    it('says that a method is not there for a webhook that has no operations any more', async () => {
      await serveWebhookWithoutOperations()
      const { wrapper } = await mountService(`${petstore}/webhooks/petSold/post`)

      expect(text(wrapper.get('.detail-side h3').element)).toBe("Webhook 'POST petSold' not found")
    })

    it('shows the latest webhook calls of the API on the right while no webhook is selected', async () => {
      const { right, rightRows, version, clickTab } = await mountService(petstore)

      await clickTab('Webhooks')

      expect(right().attributes('aria-label')).toBe('Calls')
      expect(rightRows().map(row => [...row.querySelectorAll('.log-entry > *')].map(part => text(part)).join(' '))).toEqual(webhookCalls)
      expect(version().exists()).toBe(false)
    })

    it('shows the overview of the service for its name, while a webhook is selected and while the calls are shown', async () => {
      const { right, rightRows, version, webhook, openOverview, clickTab } = await mountService(`${petstore}/webhooks/newPet/post`)
      expect(text(webhook().element)).toBe('newPet')

      await openOverview()

      expect(webhook().exists()).toBe(false)
      expect(right().attributes('aria-label')).toBe('Overview')
      expect(text(version().element)).toBe('1.0.6')
      expect(rightRows()).toHaveLength(0)

      await clickTab('Webhooks')
      expect(rightRows()).toHaveLength(3)

      await openOverview()

      expect(right().attributes('aria-label')).toBe('Overview')
      expect(text(version().element)).toBe('1.0.6')
      expect(rightRows()).toHaveLength(0)

      // the tab that is open leads from the overview back to the calls
      await clickTab('Webhooks')

      expect(right().attributes('aria-label')).toBe('Calls')
      expect(rightRows()).toHaveLength(3)
      expect(version().exists()).toBe(false)
    })

    it('opens the overview for the name of the service with room for one side only, with a button back to the list', async () => {
      room = 700
      const { wrapper, right, version, openOverview } = await mountService(`${petstore}#tab-webhooks`)

      await openOverview()

      expect(right().attributes('aria-label')).toBe('Overview')
      expect(text(version().element)).toBe('1.0.6')
      expect(text(wrapper.get('.detail-back').element)).toBe('Webhooks')
    })
  })

  describe('the view of a webhook', () => {
    const newPet = `${petstore}/webhooks/newPet/post`

    it('has a button for each method of a webhook with several, a click shows the other one in the same view', async () => {
      const { router, entry, rightRows, operationId, methodButtons, clickTab } = await mountService(petstore)
      await clickTab('Webhooks')
      await click(entry('petUpdated'))
      expect(methodButtons().map(button => text(button))).toEqual(['POST', 'PUT'])
      expect(operationId()).toBe('petUpdatedPost')

      await click(methodButtons()[1])

      expect(router.currentRoute.value.path).toBe(`${petstore}/webhooks/petUpdated/put`)
      expect(operationId()).toBe('petUpdatedPut')
      expect(methodButtons().filter(button => button.getAttribute('aria-pressed') === 'true').map(button => text(button))).toEqual(['PUT'])
      expect(entry('petUpdated').getAttribute('aria-current')).toBe('page')
      expect(rightRows()).toHaveLength(1)

      router.back()
      await flushPromises()

      expect(operationId()).toBe('petUpdatedPost')
    })

    it('shows the first method of another webhook after a click on it', async () => {
      const { router, entry } = await mountService(`${petstore}/webhooks/petUpdated/put`)

      await click(entry('newPet'))

      expect(router.currentRoute.value.path).toBe(newPet)
    })

    it('has no breadcrumb, the tab Webhooks leads back to the calls', async () => {
      const { wrapper, router, rightRows, clickTab } = await mountService(newPet)

      expect(wrapper.find('nav[aria-label="Breadcrumb"]').exists()).toBe(false)

      await clickTab('Webhooks')

      expect(router.currentRoute.value.fullPath).toBe(`${petstore}#tab-webhooks`)
      expect(rightRows()).toHaveLength(3)
    })

    it('says that a webhook is not there while the list still works', async () => {
      const { wrapper, router, entry, webhook } = await mountService(`${petstore}/webhooks/unknown/post`)

      expect(text(wrapper.get('.detail-side h3').element)).toBe("Webhook 'unknown' not found")

      await click(entry('newPet'))

      expect(router.currentRoute.value.path).toBe(newPet)
      expect(text(webhook().element)).toBe('newPet')
    })

    it('says that a method that the webhook does not have is not there', async () => {
      const { wrapper } = await mountService(`${petstore}/webhooks/newPet/put`)

      expect(text(wrapper.get('.detail-side h3').element)).toBe("Webhook 'PUT newPet' not found")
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
