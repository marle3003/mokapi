import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { loadKafkaDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { click, text } from '@/test-support/dom-queries'
import { newId } from '@/test-support/new-event-id'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/composables/use-tabs', () => ({
  useTabs: () => ({ activeId: ref(7), dashboardPathOf: (link: HTMLAnchorElement) => link.getAttribute('href') ?? undefined }),
}))
// the panel of a message needs source view and ace
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/kafka-dashboard-api')
let KafkaService: typeof import('./KafkaService.vue').default

const service = '/kafka/service/Kafka%20World'
const topicPath = (name: string) => `${service}/topics/${encodeURIComponent(name)}`
const products = 'mokapi.shop.products'

const mounted: VueWrapper[] = []

// The view of a service with its real children (list, log, topic), attached to the document: the panel of the log on the left is
// teleported to the right side.
async function mountService(location: string) {
  const { wrapper, router } = await api.mountAt(KafkaService, {}, location, true)
  mounted.push(wrapper)
  const tab = (name: string) => [...wrapper.element.querySelectorAll('[role="tab"]')].find(t => text(t)?.startsWith(name))!
  const selectedTabs = (place: ParentNode = wrapper.element) =>
    [...place.querySelectorAll('[role="tab"][aria-selected="true"]')].map(t => text(t))
  // the log on the left, and the log in the view of the topic on the right (the view has tables of its own)
  const logRows = () => [...wrapper.element.querySelectorAll('.sides-left tbody tr[data-event-id]')]
  const topicLogRows = () => [...wrapper.element.querySelectorAll('.detail-scroll tbody tr[data-event-id]')]
  const selectedRows = () => logRows().filter(row => row.getAttribute('aria-selected') === 'true').map(row => row.getAttribute('data-event-id'))
  const topics = () => [...wrapper.element.querySelectorAll('.entry-list a.entry-link')].map(link => link.getAttribute('data-entry'))
  const chips = () => [...wrapper.element.querySelectorAll('.entry-chip')].map(chip => text(chip))
  const panel = () => wrapper.element.querySelector('.detail-panel-place .log-detail-panel')
  return { wrapper, router, tab, selectedTabs, logRows, topicLogRows, selectedRows, topics, chips, panel }
}

describe('KafkaService', () => {
  beforeEach(async () => {
    // jsdom has no layout: the room of the frame is wide
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => 1400)
    Element.prototype.scrollIntoView = vi.fn()
    api = await loadKafkaDashboard()
    KafkaService = (await import('./KafkaService.vue')).default
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    delete (Element.prototype as Partial<Element>).scrollIntoView
    vi.restoreAllMocks()
    resetDashboard()
  })

  describe('the sub tabs', () => {
    it('drops the selected message when another tab is shown', async () => {
      const { router, tab, logRows } = await mountService(`${service}?message=${newId(1)}#tab-messages`)
      expect(logRows()).toHaveLength(13)
      expect(router.currentRoute.value.query.message).toBe(newId(1))

      await click(tab('Topics'))

      expect(router.currentRoute.value.query.message).toBeUndefined()
      expect(router.currentRoute.value.hash).toBe('#tab-topics')
    })

    it('keeps the refresh interval when another tab is shown', async () => {
      const { router, tab } = await mountService(`${service}?refresh=5#tab-messages`)

      await click(tab('Groups'))

      expect(router.currentRoute.value.query.refresh).toBe('5')
      expect(router.currentRoute.value.hash).toBe('#tab-groups')
    })

    it('filters only the topics by the tags of the Topics tab, not the messages', async () => {
      localStorage.setItem('kafka-Kafka World-tags', JSON.stringify(['users']))
      const { tab, topics, logRows } = await mountService(service)
      expect(topics()).toEqual(['mokapi.shop.userSignedUp'])

      await click(tab('Messages'))

      expect(logRows()).toHaveLength(13)
    })
  })

  describe('a message of a topic', () => {
    it.each([
      ['the template of topics', 'orders.{region}.{eventType}'],
      ['an instance of a template', 'orders.us.created'],
    ])('opens the log on the left, filtered by %s, and the message on the right', async (_, topic) => {
      const { wrapper, router, selectedTabs, logRows, topicLogRows, selectedRows, chips, panel } = await mountService(topicPath(topic))
      const first = topicLogRows()[0]
      const id = first.getAttribute('data-event-id')!
      expect(topicLogRows()).toHaveLength(3)

      await click(first.querySelector('.log-time'))

      expect(router.currentRoute.value.path).toBe(topicPath(topic))
      expect(router.currentRoute.value.query.message).toBe(id)
      expect(selectedTabs(wrapper.element.querySelector('.sides-left')!)).toEqual(['Messages'])
      expect(chips()).toEqual([`Topic: ${topic}`])
      expect(logRows()).toHaveLength(3)
      expect(selectedRows()).toEqual([id])
      expect(panel()).not.toBeNull()
      expect(text(panel()!.querySelector('.log-detail-back'))).toBe(topic)
    })

    it('keeps the sub tab of the topic on the way there and back', async () => {
      const { wrapper, router, selectedTabs, topicLogRows } = await mountService(`${topicPath(products)}#tab-messages`)
      expect(topicLogRows()).toHaveLength(8)

      await click(topicLogRows()[0].querySelector('.log-time'))
      expect(router.currentRoute.value.query.message).toBeDefined()
      expect(router.currentRoute.value.hash).toBe('#tab-messages')
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe(`${topicPath(products)}#tab-messages`)
      expect(selectedTabs(wrapper.get('.detail-side').element)).toEqual(['Messages'])
      expect(topicLogRows()).toHaveLength(8)
    })

    it('shows the log of the whole cluster when the chip is removed, the message stays', async () => {
      const { wrapper, router, logRows, topicLogRows, selectedRows, chips, panel } = await mountService(`${topicPath(products)}#tab-messages`)
      await click(topicLogRows()[0].querySelector('.log-time'))
      const id = router.currentRoute.value.query.message as string
      expect(logRows()).toHaveLength(8)
      expect(selectedRows()).toEqual([id])

      await click(wrapper.element.querySelector('.entry-chip button'))

      await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe(`${service}?message=${id}#tab-messages`))
      expect(chips()).toEqual([])
      expect(logRows()).toHaveLength(13)
      expect(selectedRows()).toEqual([id])
      expect(panel()).not.toBeNull()
    })
  })
})
