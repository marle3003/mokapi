import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { answerBefore } from '@/test-support/dashboard-api'
import { loadSearchDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'
import type { SearchResultItem } from '@/test-support/search-dashboard-api'
import { searchKey, searchKeyOf, type SearchTarget } from '@/composables/search-key'

// The right side of the search over the mock of the search API (e2e/mocks/search.ts): one case for every row of the table
// "Right side" of the spec and for every kind of event. The views of the dashboard that it shows are tested where they are, here
// they are stubs that keep what the search gave them. The left side is tested in SearchList.test.ts.

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/connection', async () => {
  const { ref } = await import('vue')
  return {
    useConnection: () => ({
      isConnected: ref(true),
      isMonitoring: () => false,
      onReconnect: () => undefined,
      monitoredFetch: (...args: Parameters<typeof fetch>) => globalThis.fetch(...args),
    }),
  }
})
const tabs = vi.hoisted(() => ({ openInNewTab: undefined as unknown as ReturnType<typeof vi.fn> }))
vi.mock('@/composables/use-tabs', async () => {
  const { ref } = await import('vue')
  tabs.openInNewTab = vi.fn()
  return { useTabs: () => ({ activeId: ref(1), tabs: ref([{ id: 1 }]), searchFocus: ref(0), openInNewTab: tabs.openInNewTab }) }
})
vi.mock('../log/EventPanel.vue', async () => (await import('@/test-support/view-stub')).viewStub('event-panel'))
vi.mock('../http/HttpPath.vue', async () => (await import('@/test-support/view-stub')).viewStub('http-path'))
vi.mock('../kafka/KafkaTopic.vue', async () => (await import('@/test-support/view-stub')).viewStub('kafka-topic'))
vi.mock('../mqtt/MqttTopic.vue', async () => (await import('@/test-support/view-stub')).viewStub('mqtt-topic'))
vi.mock('../websocket/WebsocketChannel.vue', async () => (await import('@/test-support/view-stub')).viewStub('websocket-channel'))
vi.mock('../mail/Mailbox.vue', async () => (await import('@/test-support/view-stub')).viewStub('mailbox'))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
vi.mock('../service/ServiceOverview.vue', async () => (await import('@/test-support/view-stub')).viewStub('service-overview'))

let api: typeof import('@/test-support/search-dashboard-api')
let SearchDetail: typeof import('./SearchDetail.vue').default
let useSearch: typeof import('@/composables/use-search').useSearch

let wrapper: VueWrapper | undefined

const encode = encodeURIComponent
const keyOf = (item: SearchResultItem) => searchKey(item)!

// the address that selects a result, with the text that the list was searched for. The key is built like the list builds it.
const selecting = (target: SearchTarget, q = 'pet') => `?q=${q}&selected=${encode(searchKeyOf(target))}`
const service = (protocol: 'http' | 'kafka' | 'mqtt' | 'websocket' | 'mail' | 'ldap', name: string): SearchTarget => ({ kind: 'service', protocol, service: name })
const path = (name: string, path: string, method?: string): SearchTarget => ({ kind: 'path', service: name, path, method })
const entry = (protocol: 'kafka' | 'mqtt' | 'websocket' | 'mail' | 'ldap', name: string, entryName: string): SearchTarget =>
  ({ kind: 'entry', protocol, service: name, name: entryName })

// What the search found in a group, all of it
function found(group: string, q = ''): SearchResultItem[] {
  return (api.search({ q, group, limit: 1000 }).body as { results: SearchResultItem[] | null }).results ?? []
}
const kindOf = (item: SearchResultItem) => `${item.event!.traits.namespace ?? ''}:${item.event!.traits.type ?? item.event!.traits.operation ?? ''}`

// the services that the views of paths, topics, channels and mailboxes are shown in
const petstoreName = 'Swagger Petstore'
const petstore = {
  name: 'Swagger Petstore',
  paths: [
    { path: '/pet', operations: [{ method: 'put' }, { method: 'post' }, { method: 'get' }] },
    { path: '/store/order', operations: [{ method: 'post' }] },
  ],
}
const services = {
  'http/Swagger Petstore': petstore,
  'kafka/Kafka World': { name: 'Kafka World', topics: [] },
  'mqtt/MQTT Home': { name: 'MQTT Home', topics: [] },
  'websocket/WebSocket Chat API': { name: 'WebSocket Chat API', channels: [] },
  'mail/Mail Testserver': { name: 'Mail Testserver', mailboxes: [] },
  'ldap/LDAP Testserver': { name: 'LDAP Testserver' },
}

// The search view beside the right side, as Search.vue puts them together
async function mountDetail(query: string, options: { single?: boolean } = {}) {
  let search!: ReturnType<typeof useSearch>
  const host = defineComponent({
    setup() {
      search = useSearch()
      return () => h(SearchDetail, { search, single: options.single ?? false })
    },
  })
  const mounted = await api.mountAt(host, {}, `/search${query}`)
  wrapper = mounted.wrapper
  const { router } = mounted
  const el = wrapper.element as HTMLElement
  const stub = (name: string) => wrapper!.findComponent({ name })
  const attrs = (name: string) => stub(name).vm.$attrs as Record<string, unknown>
  const button = (name: string) => [...el.querySelectorAll('button')].find(b => text(b) === name)!
  const openAsTab = () => [...el.querySelectorAll('a')].find(a => text(a) === 'Open as tab')
  const click = async (element: Element) => {
    element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }))
    await flushPromises()
  }
  return { el, router, search, stub, attrs, button, openAsTab, click }
}

const events = () => vi.mocked(globalThis.fetch).mock.calls.map(([url]) => String(url)).filter(url => url.startsWith('/api/events/'))

describe('SearchDetail', () => {
  beforeEach(async () => {
    api = await loadSearchDashboard()
    api.stubDashboardFetch(services)
    SearchDetail = (await import('./SearchDetail.vue')).default
    ;({ useSearch } = await import('@/composables/use-search'))
  })

  afterEach(() => {
    wrapper?.unmount()
    wrapper = undefined
    document.body.innerHTML = ''
    resetDashboard()
  })

  describe('without a result', () => {
    it('says that a result opens here once the list has some', async () => {
      const { el } = await mountDetail('?q=pet')

      expect(text(el)).toContain('Select a result')
      expect(text(el)).toContain('It opens here, the list stays.')
      expect(el.querySelector('.search-detail-actions')).toBeNull()
    })

    it('is empty while there is no list to select from', async () => {
      for (const query of ['', '?q=zzz', '?q=%22open', '?q=crash']) {
        const { el } = await mountDetail(query)

        expect(text(el), query).toBe('')
        wrapper!.unmount()
      }
    })

    it('says that a key that was edited names no result', async () => {
      const { el } = await mountDetail('?q=pet&selected=nonsense')

      expect(text(el)).toContain('No such result')
      expect(el.querySelector('.search-detail-actions')).toBeNull()
    })
  })

  describe('an event', () => {
    const kinds: [string, RegExp][] = [
      ['http:request', /^\/http\/requests\/[\w-]+$/],
      ['kafka:message', /^\/kafka\/messages\/[\w-]+$/],
      ['kafka:request', /^\/kafka\/service\/Kafka%20World\/requests\/[\w-]+$/],
      ['mqtt:message', /^\/mqtt\/messages\/[\w-]+$/],
      ['mqtt:request', /^\/mqtt\/service\/[\w%]+\/requests\/[\w-]+$/],
      ['websocket:message', /^\/websocket\/messages\/[\w-]+$/],
      ['websocket:connection', /^\/websocket\/service\/WebSocket%20Chat%20API\/events\/[\w-]+$/],
      ['ldap:search', /^\/ldap\/requests\/[\w-]+$/],
      ['mail:', /^\/mail\/mails\/[\w@.%-]+$/],
      ['job:', /^\/jobs\/[\w-]+$/],
    ]

    // a link to a result that is not on the page: the event is loaded by its id
    it.each(kinds)('shows the panel of a %s event and opens its page', async (kind, page) => {
      const item = found('recorded').find(i => kindOf(i) === kind && !i.event!.failure)!
      const { attrs, openAsTab } = await mountDetail(`?q=zzz&selected=${encode(keyOf(item))}`)

      expect((attrs('event-panel').event as ServiceEvent).id).toBe(item.event!.id)
      expect(attrs('event-panel').embedded).toBe('')
      expect(attrs('event-panel')['hide-full-details']).toBe('')
      expect(openAsTab()!.getAttribute('href')).toMatch(page)
    })

    // a result that is clicked is in the list: the answer carried its event, which shows the panel before its own request is back
    it('shows the event of the list at once, while the event is loading', async () => {
      const [item] = found('recorded', 'quarterly')
      const { attrs, search } = await mountDetail('?q=quarterly')
      const answered = vi.mocked(globalThis.fetch).getMockImplementation()!
      vi.mocked(globalThis.fetch).mockImplementation((input, init) => String(input).startsWith('/api/events/') ? new Promise(() => undefined) : answered(input, init))

      await search.select(keyOf(item!))

      expect(attrs('event-panel').event).toEqual(item!.event)
    })

    it('asks for the event of the list once, the panel shares the request', async () => {
      const [item] = found('recorded', 'quarterly')
      const { search } = await mountDetail('?q=quarterly')

      await search.select(keyOf(item!))

      expect(events()).toEqual([`/api/events/${item!.event!.id}`])
    })

    it('has no Open as tab for a listed event that the store has lost since, and the panel says so', async () => {
      const [item] = found('recorded', 'quarterly')
      answerBefore(url => url.pathname === `/api/events/${item!.event!.id}` ? new Response('', { status: 404 }) : undefined)
      const { search, openAsTab, stub } = await mountDetail('?q=quarterly')

      await search.select(keyOf(item!))
      await flushPromises()

      expect(stub('event-panel').exists()).toBe(true)
      expect(openAsTab()).toBeUndefined()
    })

    it('shows the panel of a failed event, which has its failure', async () => {
      const item = found('recorded').find(i => kindOf(i) === 'http:request' && i.event!.failure)!

      const { attrs } = await mountDetail(`?q=zzz&selected=${encode(keyOf(item))}`)

      expect((attrs('event-panel').event as ServiceEvent).failure).toEqual(item.event!.failure)
    })

    it('shows the panel of a job run and opens the job', async () => {
      const item = found('recorded', 'job')[0]!

      const { attrs, openAsTab } = await mountDetail(`?q=job&selected=${encode(keyOf(item))}`)

      expect((attrs('event-panel').event as ServiceEvent).traits.namespace).toBe('job')
      expect(openAsTab()!.getAttribute('href')).toBe(`/jobs/${item.event!.id}`)
    })

    it('shows the panel of a rejected mail, which has no page and so no Open as tab', async () => {
      const item = found('recorded').find(i => i.event!.traits.namespace === 'mail' && i.event!.failure?.status === 'Rejected')!

      const { attrs, openAsTab, el } = await mountDetail(`?q=zzz&selected=${encode(keyOf(item))}`)

      expect((attrs('event-panel').event as ServiceEvent).failure?.status).toBe('Rejected')
      expect(openAsTab()).toBeUndefined()
      expect(el.querySelector('.search-detail-actions')).not.toBeNull()
    })

    describe('a log entry', () => {
      const logItem = () => found('recorded', 'ReferenceError')[0]!

      it('shows the whole text with its level and time instead of a panel, and has no Open as tab', async () => {
        const item = logItem()

        const { el, openAsTab, button } = await mountDetail(`?q=ReferenceError&selected=${encode(keyOf(item))}`)

        expect(el.querySelector('.stub-event-panel')).toBeNull()
        expect(button('Previous')).toBeDefined()
        expect(text(el.querySelector('.log-entry-view'))).toContain('ERROR')
        expect(text(el.querySelector('.log-entry-view'))).toContain('Swagger Petstore')
        expect(text(el.querySelector('.log-entry-message'))).toBe('script examples/mokapi/pets.js failed: ReferenceError: foo is not defined')
        expect(openAsTab()).toBeUndefined()
      })

      it('loads it by its id when the result is not on the page', async () => {
        const item = logItem()

        const { el } = await mountDetail(`?q=zzz&selected=${encode(keyOf(item))}`)

        expect(events()).toEqual([`/api/events/${item.event!.id}`])
        expect(text(el.querySelector('.log-entry-message'))).toContain('ReferenceError: foo is not defined')
      })

      it('says Log entry not found when the store no longer keeps it, without Open as tab', async () => {
        const item = logItem()
        // the answer of the search without the events, as for events that are gone since they were indexed
        const stubbed = vi.mocked(globalThis.fetch)
        const answered = stubbed.getMockImplementation()!
        stubbed.mockImplementation(async (input, init) => {
          const response = await answered(input, init)
          if (!String(input).startsWith('/api/search')) {
            return response
          }
          const body = await response.json()
          return new Response(JSON.stringify({ ...body, results: body.results?.map(({ event, ...rest }: { event: unknown }) => { void event; return rest }) ?? null }), { status: response.status })
        })
        answerBefore(url => url.pathname === `/api/events/${item.event!.id}` ? new Response('', { status: 404 }) : undefined)

        const { el, openAsTab } = await mountDetail(`?q=ReferenceError&selected=${encode(keyOf(item))}`)

        expect(text(el)).toContain('Log entry not found')
        expect(text(el)).toContain('Mokapi keeps only the latest events')
        expect(openAsTab()).toBeUndefined()
      })
    })

    describe('that cannot be shown', () => {
      const key = searchKeyOf({ kind: 'event', namespace: 'http', id: 'no-such-event' })

      it('says it loads while the request is on its way', async () => {
        vi.mocked(globalThis.fetch).mockImplementation(() => new Promise(() => undefined))

        const { el, stub } = await mountDetail(`?q=zzz&selected=${encode(key)}`)

        expect(text(el.querySelector('.spinner-border'))).toBe('Loading...')
        expect(stub('event-panel').exists()).toBe(false)
      })

      it('says HTTP request not found, with the note on the event store and no Open as tab', async () => {
        const { el, openAsTab } = await mountDetail(`?q=zzz&selected=${encode(key)}`)

        expect(text(el.querySelector('.state-message h3'))).toBe('HTTP request not found')
        expect(text(el)).toContain('Mokapi keeps only the latest events and loses them when it restarts.')
        expect(text(el)).toContain('Event store size')
        expect(openAsTab()).toBeUndefined()
      })

      it.each([
        ['kafka', 'Kafka event not found'], ['mqtt', 'MQTT event not found'], ['websocket', 'WebSocket event not found'],
        ['ldap', 'LDAP request not found'], ['mail', 'Mail not found'], ['job', 'Run not found'],
      ])('names a %s event that is gone: %s', async (namespace, title) => {
        const { el } = await mountDetail(`?q=zzz&selected=${encode(searchKeyOf({ kind: 'event', namespace, id: 'no-such-event' }))}`)

        expect(text(el.querySelector('.state-message h3'))).toBe(title)
      })

      it('says that it could not be loaded, with the reason, and shows the event when Try again works', async () => {
        const item = found('recorded').find(i => kindOf(i) === 'http:request' && i.event!.failure)!
        let failing = true
        answerBefore(url => failing && url.pathname === `/api/events/${item.event!.id}` ? new Response('boom', { status: 500, statusText: 'Internal Server Error' }) : undefined)
        const { el, button, click, stub, openAsTab } = await mountDetail(`?q=zzz&selected=${encode(keyOf(item))}`)

        expect(text(el.querySelector('.state-message h3'))).toBe('HTTP request could not be loaded')
        expect(text(el)).toContain('boom')
        expect(stub('event-panel').exists()).toBe(false)

        failing = false
        await click(button('Try again'))

        expect(stub('event-panel').exists()).toBe(true)
        expect(openAsTab()).toBeDefined()
      })
    })
  })

  describe('a definition', () => {
    it('shows the overview of a service with its header and the errors of an HTTP service', async () => {
      const { el, attrs } = await mountDetail(selecting(service('http', petstoreName)))

      expect(text(el.querySelector('.detail-header'))).toContain('Swagger Petstore')
      expect(text(el.querySelector('.detail-header'))).toContain('HTTP')
      expect(attrs('service-overview').type).toBe('http')
      expect((attrs('service-overview').service as { name: string }).name).toBe('Swagger Petstore')
      expect(attrs('service-overview').errors).toEqual([])
    })

    it.each([
      ['kafka', 'Kafka World', 'Kafka'], ['mqtt', 'MQTT Home', 'MQTT'], ['websocket', 'WebSocket Chat API', 'WebSocket'],
      ['mail', 'Mail Testserver', 'Mail'], ['ldap', 'LDAP Testserver', 'LDAP'],
    ])('shows the overview of a %s service, which opens its page', async (protocol, name, label) => {
      const { el, attrs, openAsTab } = await mountDetail(selecting(service(protocol as 'kafka', name)))

      expect(attrs('service-overview').type).toBe(protocol)
      expect(attrs('service-overview').errors).toBeUndefined()
      expect(text(el.querySelector('.detail-header'))).toContain(label)
      expect(openAsTab()!.getAttribute('href')).toBe(`/${protocol}/service/${encode(name)}`)
    })

    it('shows the path view with the first method of a path and opens the path', async () => {
      const { attrs, openAsTab } = await mountDetail(selecting(path(petstoreName, '/pet')))

      expect(attrs('http-path').methods).toEqual(['get', 'post', 'put'])
      expect(attrs('http-path').selected).toBe('get')
      expect((attrs('http-path').path as { path: string }).path).toBe('/pet')
      expect(openAsTab()!.getAttribute('href')).toBe('/http/services/Swagger%20Petstore/paths/pet')
    })

    it('shows the method of the key and opens that operation', async () => {
      const { attrs, openAsTab } = await mountDetail(selecting(path(petstoreName, '/pet', 'PUT')))

      expect(attrs('http-path').selected).toBe('put')
      expect(openAsTab()!.getAttribute('href')).toBe('/http/services/Swagger%20Petstore/paths/pet/put')
    })

    it('has method buttons that lead to the key of another method inside of the search', async () => {
      const { attrs, router } = await mountDetail(selecting(path(petstoreName, '/pet', 'GET')))

      const to = (attrs('http-path')['method-target'] as (method: string) => { query: Record<string, string> })('post')
      const location = router.resolve(to as never)

      expect(location.path).toBe('/search')
      expect(location.query).toEqual({ q: 'pet', selected: 'http:Swagger%20Petstore:POST:%2Fpet' })
    })

    it('says that a path or an operation of the key is not in the service', async () => {
      const missingPath = await mountDetail(selecting(path(petstoreName, '/gone')))
      expect(text(missingPath.el.querySelector('.state-message h3'))).toBe("Path 'gone' not found")
      wrapper!.unmount()

      const missingMethod = await mountDetail(selecting(path(petstoreName, '/pet', 'DELETE')))
      expect(text(missingMethod.el.querySelector('.state-message h3'))).toBe("Endpoint 'DELETE /pet' not found")
    })

    it('shows the view of a Kafka topic and opens its page', async () => {
      const { attrs, openAsTab } = await mountDetail(selecting(entry('kafka', 'Kafka World', 'orders.{region}')))

      expect(attrs('kafka-topic').name).toBe('orders.{region}')
      expect((attrs('kafka-topic').service as { name: string }).name).toBe('Kafka World')
      expect(openAsTab()!.getAttribute('href')).toBe('/kafka/service/Kafka%20World/topics/orders.%7Bregion%7D')
    })

    it('shows the view of an MQTT topic and opens its page', async () => {
      const { attrs, openAsTab } = await mountDetail(selecting(entry('mqtt', 'MQTT Home', 'sensors/a')))

      expect(attrs('mqtt-topic').name).toBe('sensors/a')
      expect(openAsTab()!.getAttribute('href')).toBe('/mqtt/service/MQTT%20Home/topics/sensors%2Fa')
    })

    it('shows the view of a WebSocket channel and opens its page', async () => {
      const { attrs, openAsTab } = await mountDetail(selecting(entry('websocket', 'WebSocket Chat API', '/chats/{roomId}')))

      expect(attrs('websocket-channel').name).toBe('/chats/{roomId}')
      expect(openAsTab()!.getAttribute('href')).toBe('/websocket/service/WebSocket%20Chat%20API/channels/%2Fchats%2F%7BroomId%7D')
    })

    it('shows the view of a mailbox and opens its page', async () => {
      const { attrs, openAsTab } = await mountDetail(selecting(entry('mail', 'Mail Testserver', 'alice@mokapi.io')))

      expect(attrs('mailbox')['mailbox-name']).toBe('alice@mokapi.io')
      expect(openAsTab()!.getAttribute('href')).toBe('/mail/service/Mail%20Testserver/maiboxes/alice@mokapi.io')
    })

    it('mounts the view of a topic again for another topic', async () => {
      const { stub, search } = await mountDetail(selecting(entry('kafka', 'Kafka World', 'a')))
      const first = stub('kafka-topic').vm

      await search.select(searchKeyOf(entry('kafka', 'Kafka World', 'b')))

      expect(stub('kafka-topic').vm).not.toBe(first)
      expect(stub('kafka-topic').vm.$attrs.name).toBe('b')
    })

    it('shows the entry of a directory with its attributes, the password masked, and opens the service', async () => {
      const dn = 'cn=alice,cn=users,dc=mokapi,dc=io'

      const { el, openAsTab } = await mountDetail(selecting(entry('ldap', 'LDAP Testserver', dn), 'alice'))

      expect(text(el.querySelector('.detail-header'))).toContain(dn)
      const rows = [...el.querySelectorAll('tbody tr')].map(r => [text(r.children[0]), text(r.children[1])])
      expect(rows).toContainEqual(['userPassword', '********'])
      expect(rows).toContainEqual(['mail', 'alice@mokapi.io'])
      expect(text(el)).not.toContain('s3cret')
      expect(openAsTab()!.getAttribute('href')).toBe('/ldap/service/LDAP%20Testserver')
    })

    it('shows the root entry of a directory', async () => {
      const { el } = await mountDetail(selecting(entry('ldap', 'LDAP Testserver', '')))

      expect(text(el.querySelector('.detail-header'))).toContain('Root entry')
    })

    it('says that the service is not found, and shows no view of its path', async () => {
      const { el, stub } = await mountDetail(selecting(entry('kafka', 'Gone', 'orders')))

      expect(text(el.querySelector('.state-message h3'))).toBe('Service "Gone" not found')
      expect(stub('kafka-topic').exists()).toBe(false)
    })

    it('says that the service could not be loaded, and shows the view when Try again works', async () => {
      let failing = true
      answerBefore(url => failing && url.pathname === '/api/services/kafka/Kafka%20World' ? new Response('boom', { status: 500 }) : undefined)
      const { el, button, click, stub } = await mountDetail(selecting(entry('kafka', 'Kafka World', 'orders')))
      expect(text(el.querySelector('.state-message h3'))).toBe('Service "Kafka World" could not be loaded')

      failing = false
      await click(button('Try again'))

      expect(stub('kafka-topic').exists()).toBe(true)
    })
  })

  describe('a service that fails to reload', () => {
    it('keeps its view below the notice, which says that it shows the last load', async () => {
      const { el, stub } = await mountDetail(selecting(entry('kafka', 'Kafka World', 'orders')))
      answerBefore(url => url.pathname === '/api/services/kafka/Kafka%20World' ? new Response('boom', { status: 500 }) : undefined)

      const { useFetch } = await import('@/composables/fetch')
      useFetch('/api/services/kafka/Kafka World').refresh()
      await flushPromises()

      expect(text(el.querySelector('.state-message h3'))).toBe('Service "Kafka World" could not be loaded')
      expect(text(el)).toContain('The service below shows the data of the last successful load.')
      expect(stub('kafka-topic').exists()).toBe(true)
    })
  })

  describe('a file', () => {
    const file = () => found('files', 'chat')[0]!
    const query = () => `?q=chat&selected=${encode(keyOf(file()))}`

    it('shows the file with its source and opens it as a tab', async () => {
      const { el, openAsTab } = await mountDetail(query())

      expect(text(el.querySelector('.config-title'))).toBe(file().title.split('/').pop())
      expect(el.textContent).toContain('openapi: 3.0.0')
      expect(openAsTab()!.getAttribute('href')).toBe(`/config/${file().params.id}`)
    })

    it('says that it loads the files', async () => {
      vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})))
      const { el } = await mountDetail(query())

      expect(el.textContent).toContain('Loading configs...')
      expect(el.textContent).not.toContain('Config not found')
    })

    it('says that the files could not be loaded and tries again', async () => {
      const stubbed = globalThis.fetch
      answerBefore(url => url.pathname === '/api/configs' ? new Response('boom', { status: 500 }) : undefined)
      const { el, button, click } = await mountDetail(query())
      expect(el.textContent).toContain('Configs could not be loaded')
      expect(el.textContent).not.toContain('Config not found')

      vi.stubGlobal('fetch', stubbed)
      await click(button('Try again'))

      expect(el.querySelector('.config-title')).not.toBeNull()
    })

    it('says that an unknown file is not found', async () => {
      const { el } = await mountDetail(selecting({ kind: 'config', id: 'gone' }, 'chat'))

      expect(el.textContent).toContain('Config not found')
    })

    // the hash is the place in the selected result, the query is the search
    it('changes only the hash of the address with its tabs', async () => {
      const { el, router, click } = await mountDetail(query())
      const before = router.currentRoute.value.query

      await click([...el.querySelectorAll('[role="tab"]')].find(t => text(t)!.startsWith('Used by'))!)

      expect(router.currentRoute.value.path).toBe('/search')
      expect(router.currentRoute.value.query).toEqual(before)
      expect(router.currentRoute.value.hash).toBe('#tab-usedby')
      expect(el.textContent).toContain('Not used by another file')
    })

    it('opens the Configs view for a file under Used by', async () => {
      const { id } = file().params
      const user = { id: 'user', url: 'file://user.ts', provider: 'file', time: '2023-02-15T08:49:25Z' }
      answerBefore(url => url.pathname === '/api/configs'
        ? new Response(JSON.stringify([{ ...user, refs: [{ ...user, id }] }, { ...user, id, url: 'file://chat.json' }]), { headers: { 'content-type': 'application/json' } })
        : undefined)
      const { el, router, click } = await mountDetail(query())
      await click([...el.querySelectorAll('[role="tab"]')].find(t => text(t)!.startsWith('Used by'))!)

      await click([...el.querySelectorAll('a')].find(a => text(a) === 'user.ts')!)

      expect(router.currentRoute.value.fullPath).toBe('/config/user')
    })
  })

  describe('Open as tab', () => {
    it('opens the page in a new dashboard tab, also if it is open already, and leaves the search as it is', async () => {
      const item = found('recorded', 'job')[0]!
      const { openAsTab, click, router } = await mountDetail(`?q=job&selected=${encode(keyOf(item))}`)
      const before = router.currentRoute.value.fullPath

      await click(openAsTab()!)

      expect(tabs.openInNewTab).toHaveBeenCalledWith(`/jobs/${item.event!.id}`)
      expect(router.currentRoute.value.fullPath).toBe(before)
    })

    it('leaves a Ctrl click to the link, which the layout opens in a tab', async () => {
      const item = found('recorded', 'job')[0]!
      const { openAsTab, router } = await mountDetail(`?q=job&selected=${encode(keyOf(item))}`)

      openAsTab()!.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0, ctrlKey: true }))

      expect(router.currentRoute.value.fullPath).toContain('/search')
    })
  })

  describe('Previous and Next', () => {
    it('go to the neighbour in the list, which replaces the selection', async () => {
      const keys = found('recorded', 'pet').slice(0, 3).map(keyOf)
      const { button, click, router } = await mountDetail(`?q=pet&selected=${encode(keys[1]!)}`)

      await click(button('Next'))
      expect(router.currentRoute.value.query.selected).toBe(keys[2])

      await click(button('Previous'))
      await click(button('Previous'))
      expect(router.currentRoute.value.query.selected).toBe(keys[0])
    })

    it('are disabled at the ends of the list, but keep the focus', async () => {
      const first = found('recorded', 'pet')[0]!
      const { button, click, router } = await mountDetail(`?q=pet&selected=${encode(keyOf(first))}`)

      expect(button('Previous').getAttribute('aria-disabled')).toBe('true')
      expect(button('Next').getAttribute('aria-disabled')).toBeNull()
      await click(button('Previous'))
      expect(router.currentRoute.value.query.selected).toBe(keyOf(first))
    })

    it('are disabled for a result that is not in the list', async () => {
      const { button } = await mountDetail(selecting(entry('kafka', 'Kafka World', 'orders'), 'zzz'))

      expect(button('Previous').getAttribute('aria-disabled')).toBe('true')
      expect(button('Next').getAttribute('aria-disabled')).toBe('true')
      wrapper!.unmount()

      const inPath = await mountDetail(selecting(path(petstoreName, '/pet', 'GET'), 'zzz'))

      expect(inPath.stub('http-path').exists()).toBe(true)
      expect(inPath.button('Previous').getAttribute('aria-disabled')).toBe('true')
      expect(inPath.button('Next').getAttribute('aria-disabled')).toBe('true')
    })

    it('stay mounted while the user steps, so they keep the focus', async () => {
      const keys = found('recorded', 'pet').slice(0, 2).map(keyOf)
      const { button, click } = await mountDetail(`?q=pet&selected=${encode(keys[0]!)}`)
      const next = button('Next')
      next.focus()

      await click(next)

      expect(button('Next')).toBe(next)
      expect(document.activeElement).toBe(next)
    })
  })

  describe('with little room', () => {
    it('has the button back to the results, which closes the result', async () => {
      const first = found('recorded', 'pet')[0]!
      const { button, click, router } = await mountDetail(`?q=pet&selected=${encode(keyOf(first))}`, { single: true })

      expect(text(button('Results'))).toBe('Results')
      await click(button('Results'))

      expect(router.currentRoute.value.query.selected).toBeUndefined()
    })

    it('has no button back where both sides are shown', async () => {
      const first = found('recorded', 'pet')[0]!
      const { el } = await mountDetail(`?q=pet&selected=${encode(keyOf(first))}`)

      expect(el.querySelector('.detail-back')).toBeNull()
    })
  })

  // A log in the view of a path or a topic has no panel and no keys of its own, a click opens the page of the request. The
  // frame of the services shows the same logs with other roles, see LogRole.
  describe('the logs inside of the views', () => {
    it.each([
      ['http-path', () => path(petstoreName, '/pet')],
      ['kafka-topic', () => entry('kafka', 'Kafka World', 'orders')],
      ['mqtt-topic', () => entry('mqtt', 'MQTT Home', 'a')],
      ['websocket-channel', () => entry('websocket', 'WebSocket Chat API', '/chat')],
      ['service-overview', () => service('kafka', 'Kafka World')],
      ['event-panel', (): SearchTarget => ({ kind: 'event', namespace: 'job', id: found('recorded', 'job')[0]!.event!.id })],
    ])('have the role link in %s', async (name, target) => {
      const { stub } = await mountDetail(selecting(target()))

      expect(stub(name).element.getAttribute('data-log-role')).toBe('link')
    })
  })
})
