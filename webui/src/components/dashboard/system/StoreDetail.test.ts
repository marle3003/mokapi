import type { VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { loadSystemDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'
import type { StoreDetailSelection } from './StoreDetail.vue'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))

let api: typeof import('@/test-support/system-dashboard-api')
let StoreDetail: typeof import('./StoreDetail.vue').default

const mounted: VueWrapper[] = []

async function mountDetail(selection: StoreDetailSelection, memory: SystemMemory = api.systemMemory('warning'), props: Record<string, unknown> = {}) {
  const { wrapper } = await api.mountAt(StoreDetail, { memory, selection, ...props }, '/system', true)
  mounted.push(wrapper)
  const facts = () => wrapper.findAll('.system-facts > div').map(fact => [text(fact.get('dt').element), text(fact.get('dd').element)])
  return { wrapper, facts }
}

const apiOf = (type: string, name: string) => ({ kind: 'api', type, name }) as const
const storesOf = (store: 'default' | 'logs' | 'jobs' | 'http-client' | 'other') => ({ kind: 'store', store }) as const

describe('StoreDetail', () => {
  beforeEach(async () => {
    api = await loadSystemDashboard()
    StoreDetail = (await import('./StoreDetail.vue')).default
  })

  afterEach(() => {
    mounted.splice(0).forEach(w => w.unmount())
    resetDashboard()
  })

  describe('an API', () => {
    it('has the name and the protocol, and what its events use now and when full, how many there are and the maximum', async () => {
      const { wrapper, facts } = await mountDetail(apiOf('http', 'CRM API'))

      expect(wrapper.get('h2').text()).toBe('CRM API')
      expect(wrapper.get('.badge').text()).toBe('HTTP')
      expect(facts()).toEqual([
        ['Size', '≈ 2.7 MB'],
        ['When full', 'at least ≈ 7.6 MB'],
        ['Events', '716'],
        ['Maximum', '200 per path'],
      ])
    })

    it('says per topic for Kafka and MQTT, per channel for WebSocket, and nothing for a mail server', async () => {
      expect((await mountDetail(apiOf('kafka', 'Orders'))).facts()[3]).toEqual(['Maximum', '500 per topic'])
      expect((await mountDetail(apiOf('mqtt', 'Temperature Sensors'))).facts()[3]).toEqual(['Maximum', '500 per topic'])
      expect((await mountDetail(apiOf('websocket', 'Chat'))).facts()[3]).toEqual(['Maximum', '500 per channel'])
      expect((await mountDetail(apiOf('mail', 'Mail Testserver'))).facts()[3]).toEqual(['Maximum', '50'])
    })

    it('has Change size always open, below its numbers, and the table of its paths below that', async () => {
      const { wrapper } = await mountDetail(apiOf('http', 'CRM API'))

      expect(wrapper.findAll('.system-facts, .system-change-size, .system-stores').map(el => el.classes()[0])).toEqual(['system-facts', 'system-change-size', 'system-stores'])
      expect(wrapper.get('.system-change-size').attributes('aria-label')).toBe('Change size')
      expect(wrapper.find('details').exists()).toBe(false)
    })

    it('says where the size comes from: its own entry for CRM API, the default entry for the Petstore', async () => {
      const crm = await mountDetail(apiOf('http', 'CRM API'))
      const petstore = await mountDetail(apiOf('http', 'Swagger Petstore'))

      expect(text(crm.wrapper.get('.system-explain').element)).toContain('from its own entry event.store.CRM API.size, in the config file')
      expect(text(petstore.wrapper.get('.system-explain').element)).toContain('from the default entry event.store.default.size, set by the environment variable MOKAPI_EVENT_STORE_DEFAULT_SIZE')
    })

    it('says that the entry also applies to the API of another protocol with the same name', async () => {
      const http = await mountDetail(apiOf('http', 'Orders'))
      const kafka = await mountDetail(apiOf('kafka', 'Orders'))

      expect(http.wrapper.text()).toContain('The entry also applies to the Kafka API with this name.')
      expect(kafka.wrapper.text()).toContain('The entry also applies to the HTTP API with this name.')
      expect((await mountDetail(apiOf('http', 'CRM API'))).wrapper.text()).not.toContain('also applies')
    })

    it('keeps the estimate with the API that is shown, not with the one of the same name', async () => {
      const { wrapper } = await mountDetail(apiOf('http', 'Orders'), api.systemMemory('warning'), { size: '100' })

      expect(text(wrapper.get('[role="status"]').element)).toBe('500 → 100: at least ≈ 8.3 MB → ≈ 1.7 MB when full')
    })

    it('says that the size of the mail server only applies to its log', async () => {
      const { wrapper } = await mountDetail(apiOf('mail', 'Mail Testserver'))

      expect(wrapper.text()).toContain('The stored mails are limited by maxInboxMails.')
    })

    it('says the Kafka API has no stream size and the HTTP API has', async () => {
      expect((await mountDetail(apiOf('http', 'CRM API'))).wrapper.text()).toContain('streamSize')
      expect((await mountDetail(apiOf('kafka', 'Orders'))).wrapper.text()).not.toContain('streamSize')
    })

    it('shows the paths with their size, and the stream and the webhook of the Petstore as rows', async () => {
      const { wrapper } = await mountDetail(apiOf('http', 'Swagger Petstore'))

      const rows = wrapper.findAll('.system-store-table tbody tr').map(row => text(row.get('td').element))
      expect(rows[0]).toMatch(/^\/pet\/findByStatus/)
      expect(rows).toContain('newPet webhook 9 of 500 events')
      expect(wrapper.get('.system-empty-stores button').text()).toBe('6 paths without events')
    })

    it('cuts the 24 paths with events of a large API after 20 and offers the rest', async () => {
      const { wrapper } = await mountDetail(apiOf('http', 'Warehouse Management API v7 (internal, partner and public endpoints)'))

      expect(wrapper.findAll('.system-store-table tbody tr')).toHaveLength(20)
      expect(wrapper.get('.system-more button').text()).toBe('Show all 24')
    })

    it('has a protocol with a single store without a table (a mail server)', async () => {
      const { wrapper } = await mountDetail(apiOf('mail', 'Mail Testserver'))

      expect(wrapper.find('.system-stores').exists()).toBe(false)
    })
  })

  describe('an API without events', () => {
    it('has no size and no size when full, and no estimate for a new size', async () => {
      const { wrapper, facts } = await mountDetail(apiOf('http', 'CRM API'), api.systemMemory('noEvents'))

      expect(facts()).toEqual([
        ['Size', '0 B'],
        ['When full', 'unknown without events'],
        ['Events', '0'],
        ['Maximum', '200 per path'],
      ])
      expect(text(wrapper.get('[role="status"]').element)).toBe('No events yet, so there is no estimate.')
      expect(wrapper.find('.system-store-table').exists()).toBe(false)
      expect(wrapper.get('.system-stores .system-note').text()).toBe('No events yet, so the size when full is unknown.')
      expect(wrapper.get('.system-empty-stores button').text()).toBe('4 paths without events')
    })
  })

  describe('the default size', () => {
    it('has its own title and the same help for all stores without an entry of their own', async () => {
      const { wrapper } = await mountDetail(storesOf('default'))

      expect(wrapper.get('h2').text()).toBe('Default size')
      expect(wrapper.get('.system-explain').text()).toBe('For every API without its own entry, and for jobs, logs and outgoing HTTP requests.')
      const explain = text(wrapper.get('.system-change-size .system-explain').element)!
      expect(explain).toContain('Now 500 from the default entry event.store.default.size, set by the environment variable MOKAPI_EVENT_STORE_DEFAULT_SIZE.')
      expect(explain).toContain('It applies to every store without an entry of its own: 6 APIs, the jobs, the logs and the outgoing HTTP requests.')
      expect(wrapper.find('.system-facts').exists()).toBe(false)
    })

    it('estimates over everything that uses it, an API with an entry of its own not among them', async () => {
      const { wrapper } = await mountDetail(storesOf('default'), api.systemMemory('warning'), { size: '100' })

      expect(text(wrapper.get('[role="status"]').element)).toBe('500 → 100: at least ≈ 1.4 GB → ≈ 279 MB when full')
    })

    it('has the snippets for the default entry', async () => {
      const { wrapper } = await mountDetail(storesOf('default'), api.systemMemory('warning'), { size: '100' })

      expect(wrapper.get('pre').text()).toBe('event:\n  store:\n    default:\n      size: 100')
    })
  })

  describe('the stores without an API', () => {
    it.each([['logs', 'Logs'], ['http-client', 'Outgoing HTTP requests'], ['other', 'Events without an API']] as const)('lead from %s to the default size, which they use', async (store, title) => {
      const { wrapper, facts } = await mountDetail(storesOf(store))

      expect(wrapper.get('h2').text()).toBe(title)
      expect(wrapper.find('.badge').exists()).toBe(false)
      expect(text(wrapper.get('.system-explain').element)).toBe('This store uses the default size. Change default size')
      expect(wrapper.get('.system-explain a').attributes('href')).toBe('/system/stores/default')
      expect(wrapper.find('.system-change-size').exists()).toBe(false)
      expect(facts()).toHaveLength(4)
    })

    it('have a table of their stores if they have several, like the jobs', async () => {
      const { wrapper, facts } = await mountDetail(storesOf('jobs'))

      expect(wrapper.get('h2').text()).toBe('Jobs')
      expect(wrapper.get('h3').text()).toBe('Jobs')
      expect(wrapper.findAll('.system-store-table tbody tr').map(row => text(row.get('td').element))).toEqual(['stock sync 61 of 500 events', 'nightly report 3 of 500 events'])
      expect(facts()[3]).toEqual(['Maximum', '500 per job'])
      expect(wrapper.get('.system-explain a').attributes('href')).toBe('/system/stores/default')
    })

    it('have no table for a single store, the log', async () => {
      const { wrapper } = await mountDetail(storesOf('logs'))

      expect(wrapper.find('.system-stores').exists()).toBe(false)
    })
  })

  describe('an address that names nothing', () => {
    it.each([
      ['an API that Mokapi does not have (any more)', apiOf('http', 'Gone API')],
      ['the type of another protocol', apiOf('mqtt', 'CRM API')],
      ['an address under /stores that names none', { kind: 'unknown' } as const],
    ])('says that there is no event store for %s', async (_, selection) => {
      const { wrapper } = await mountDetail(selection)

      expect(wrapper.get('h3').text()).toBe('Event store not found')
      expect(wrapper.text()).toContain('Pick another one from the list.')
      expect(wrapper.find('.system-change-size').exists()).toBe(false)
    })

    it('says it for stores that Mokapi does not have, such as the outgoing requests of a Mokapi that has none', async () => {
      const answer = api.systemMemory('warning')
      answer.eventStores.groups = answer.eventStores.groups.filter(group => group.type !== 'httpClient')

      const { wrapper } = await mountDetail(storesOf('http-client'), answer)

      expect(wrapper.get('h3').text()).toBe('Event store not found')
    })
  })

  describe('the size that the user entered', () => {
    it('shows it in the field, and tells the view what was typed', async () => {
      const { wrapper } = await mountDetail(apiOf('http', 'CRM API'), api.systemMemory('warning'), { size: '40' })
      const field = wrapper.get<HTMLInputElement>('input')
      expect(field.element.value).toBe('40')

      await field.setValue('15')

      expect(wrapper.emitted('update:size')).toEqual([['15']])
    })

    it('starts with a tenth of the size of this API without it, so CRM API starts with 20', async () => {
      const { wrapper } = await mountDetail(apiOf('http', 'CRM API'))

      expect(wrapper.get<HTMLInputElement>('input').element.value).toBe('20')
    })

    it('puts the focus into New size for the button of the warning', async () => {
      const { wrapper } = await mountDetail(apiOf('http', 'CRM API'))

      ;(wrapper.vm as unknown as { focusNewSize(): void }).focusNewSize()

      expect(document.activeElement).toBe(wrapper.get('input').element)
    })

    it('does nothing for the focus where there is no field', async () => {
      const { wrapper } = await mountDetail(storesOf('logs'))

      expect(() => (wrapper.vm as unknown as { focusNewSize(): void }).focusNewSize()).not.toThrow()
    })
  })
})
