import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { answerBefore } from '@/test-support/dashboard-api'
import { loadTimelineDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of the protocols is tested in TimelineDetailPanel.test.ts
vi.mock('./TimelineDetailPanel.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      props: { event: { type: Object, default: undefined } },
      setup: (props) => () => h('div', { class: 'panel-stub' }, (props.event as { id?: string } | undefined)?.id ?? 'missing'),
    }),
  }
})

let api: typeof import('@/test-support/timeline-dashboard-api')
let Timeline: typeof import('./Timeline.vue').default

// The chains of the mock events (e2e/mocks/): the books request POST /books has a Kafka message
// 4 ms after it, which has an MQTT message 10 ms later, and an MQTT message 2 s after the request.
// Job run 7001 has two MQTT messages. One MQTT message has a cause that is not kept.
const books = 'dd000011-0000-4000-8000-000000000011'
const kafkaEffect = 'cff487df-1fe0-4e1b-b0f6-e599bc61283c'
const mqttEffect = '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a09'
const jobRun = '7001'
const failedJob = '7002'
const plainJob = '7003'
const orphan = '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a05'

// The room of the frame is the body of the dashboard. jsdom has no layout, so the test says how wide it is.
let room = 1200

// `pageSize` 1000 puts every chain on one page, so a test finds its entries
async function mountTimeline(query = '', pageSize = 1000) {
  localStorage.setItem('page_size', String(pageSize))
  const { wrapper: timeline, router } = await api.mountAt(Timeline, {}, `/timeline${query}`)

  const entries = () => [...timeline.element.querySelectorAll('.sides-left tbody tr')]
  // the entry of a chain, found by the link to the full view of its root
  const entry = (rootId: string) => entries().find(row => row.querySelector(`a[href$="/${rootId}"]`))!
  const secondLine = (rootId: string) => text(entry(rootId).querySelector('.log-reason, .log-detail'))
  const steps = () => [...timeline.element.querySelectorAll('.chain-steps li')]
  const stepTitles = () => steps().map(step => text(step.querySelector('.chain-name')))
  const currentStep = () => text(timeline.element.querySelector('.chain-steps [aria-current="true"]'))
  const left = () => timeline.find('.sides-left')
  const right = () => timeline.find('.detail-side')
  const key = async (name: string, target: EventTarget = window) => {
    target.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true }))
    await flushPromises()
  }
  const click = async (element: Element) => {
    element.dispatchEvent(new MouseEvent('click', { bubbles: true, button: 0 }))
    await flushPromises()
  }
  const button = (name: string | RegExp) => [...timeline.element.querySelectorAll('button')]
    .find(b => typeof name === 'string' ? text(b) === name : name.test(text(b) ?? ''))!
  return { timeline, router, entries, entry, secondLine, steps, stepTitles, currentStep, left, right, key, click, button }
}

describe('Timeline', () => {
  beforeEach(async () => {
    room = 1200
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => room)
    // jsdom has no scrollIntoView, which follows the selection
    Element.prototype.scrollIntoView = vi.fn()
    api = await loadTimelineDashboard()
    Timeline = (await import('./Timeline.vue')).default
  })

  afterEach(() => {
    delete (Element.prototype as Partial<Element>).scrollIntoView
    vi.restoreAllMocks()
    resetDashboard()
  })

  it('asks for the newest 1000 events once', async () => {
    await mountTimeline()

    const urls = vi.mocked(fetch).mock.calls.map(([url]) => String(url)).filter(url => url.startsWith('/api/events'))
    expect(urls).toHaveLength(1)
    expect(urls[0]).toContain('size=1000')
  })

  describe('the regions', () => {
    it('are the list Timeline with the table Chains, and the chain on the right', async () => {
      const { timeline } = await mountTimeline(`?event=${books}`)

      expect(labelled(timeline.element, 'Timeline')).toBeDefined()
      expect(labelled(timeline.element, 'Chains')).toBeDefined()
      expect(labelled(timeline.element, 'Chain')).toBeDefined()
      expect(labelled(timeline.element, 'Events of the chain')).toBeDefined()
    })

    it('have the columns Time, Chain and Status', async () => {
      const { timeline } = await mountTimeline()

      expect([...timeline.element.querySelectorAll('th')].map(th => text(th))).toEqual(['Time', 'Chain', 'Status'])
    })
  })

  describe('states', () => {
    it('shows the loading text in the full width while the events load, also for a link to an event', async () => {
      vi.stubGlobal('fetch', () => new Promise(() => {}))

      const { timeline, right } = await mountTimeline(`?event=${books}`)

      expect(text(timeline.get('[role="status"]').element)).toBe('Loading chains...')
      expect(right().exists()).toBe(false)
      expect(timeline.text()).not.toContain('Event not found')
      expect(timeline.find('.panel-stub').exists()).toBe(false)
    })

    it('says No events yet and what fills the Timeline, in the full width', async () => {
      api.stubDashboardFetch([])

      const { timeline, right } = await mountTimeline()

      expect(text(timeline.get('h3').element)).toBe('No events yet')
      expect(timeline.text()).toContain('Requests, messages, mails and job runs appear here')
      expect(right().exists()).toBe(false)
    })

    it('says that the Timeline could not be loaded, with the reason and Try again, instead of No events', async () => {
      answerBefore(url => url.pathname === '/api/events' ? new Response('upstream connect error', { status: 502, statusText: 'Bad Gateway' }) : undefined)

      const { timeline, right, button } = await mountTimeline()

      expect(text(timeline.get('[role="alert"] h3').element)).toBe('Timeline could not be loaded')
      expect(text(timeline.get('[role="alert"]').element)).toContain('Bad Gateway: upstream connect error')
      expect(timeline.text()).not.toContain('No events yet')
      expect(right().exists()).toBe(false)

      api.stubDashboardFetch()
      button('Try again').dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()

      expect(timeline.find('[role="alert"]').exists()).toBe(false)
      expect(timeline.findAll('tbody tr').length).toBeGreaterThan(0)
    })

    it('says Select an entry on the right while no chain is open', async () => {
      const { right } = await mountTimeline()

      expect(text(right().get('h3').element)).toBe('Select an entry')
      expect(right().text()).toContain('what started it, what your scripts did next, and what failed')
    })

    it('says that an event is not found on the right, the list stays', async () => {
      const { timeline, entries, right } = await mountTimeline('?event=gone')

      expect(text(right().get('.panel-stub').element)).toBe('missing')
      expect(timeline.find('.chain-steps').exists()).toBe(false)
      expect(entries().length).toBeGreaterThan(0)
      expect(timeline.find('tr[aria-selected="true"]').exists()).toBe(false)
    })

    it('says Nothing failed with Show all chains when Only failed is the only filter and nothing failed', async () => {
      api.stubDashboardFetch(api.events.filter(event => !event.failure))
      const { timeline, entries, button } = await mountTimeline()

      await button(/^Only failed/).dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()

      expect(text(timeline.get('.state-message h3').element)).toBe('Nothing failed')
      button('Show all chains').dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()
      expect(entries().length).toBeGreaterThan(0)
      expect(button(/^Only failed/).getAttribute('aria-pressed')).toBe('false')
    })

    it('says that no chain matches the filter, with Clear filter, and keeps both sides', async () => {
      const { timeline, entries, steps, button, click } = await mountTimeline(`?event=${jobRun}`)

      await click(button(/^Protocols/))
      await timeline.findAll('.dropdown-item').find(item => text(item.element) === 'Mail')!.get('input').setValue(true)
      await click(button('With effects'))

      expect(text(timeline.get('.sides-left .state-message h3').element)).toBe('No chain matches the filter')
      expect(steps()).toHaveLength(3)

      await click(button('Clear filter'))

      expect(entries().length).toBeGreaterThan(0)
      expect(button('With effects').getAttribute('aria-pressed')).toBe('false')
      expect(text(timeline.get('button[aria-haspopup]').element)).toBe('Protocols')
    })
  })

  describe('the entries', () => {
    it('show time, protocol, title and status of the root', async () => {
      const { entry } = await mountTimeline()

      const row = entry(books)
      expect(text(row.querySelector('.log-time'))).toMatch(/^\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
      expect(text(row.querySelector('.badge'))).toBe('HTTP')
      expect(text(row.querySelector('.log-name'))).toBe('POST /books')
      expect(text(row.querySelector('.log-status'))).toBe('201')
    })

    it('have a second line: the effects by protocol, the service, the cause that is no longer kept', async () => {
      const { secondLine } = await mountTimeline()

      expect(secondLine(books)).toBe('→ Kafka, MQTT 2')
      expect(secondLine('dd000008-0000-4000-8000-000000000008')).toBe('Books API')
      expect(secondLine(orphan)).toBe('caused by an event that is no longer kept')
    })

    it('have no second line for a job without effects, which has no service', async () => {
      const { secondLine } = await mountTimeline()

      expect(secondLine(plainJob)).toBe('')
    })

    it('are the chains, not their events', async () => {
      const { entry } = await mountTimeline()

      expect(entry(kafkaEffect)).toBeUndefined()
      expect(entry(books)).toBeDefined()
    })

    it('show the reason of a failed root in the error color and the status of a failed root colored', async () => {
      const { entry } = await mountTimeline()

      const row = entry(failedJob)
      expect(row.querySelector('.log-reason')!.classList.contains('error')).toBe(true)
      expect(text(row.querySelector('.log-reason'))).toBe('connection refused')
      expect(row.querySelector('.log-status')!.classList.contains('error')).toBe(true)
    })

    it('name the protocol of a failed effect before the reason and leave the status of the root uncolored', async () => {
      api.events.find(event => event.id === kafkaEffect)!.failure = { status: 'Rejected', reason: 'orderId is missing' }

      const { entry, secondLine } = await mountTimeline()

      expect(secondLine(books)).toBe('Kafka: orderId is missing')
      expect(entry(books).querySelector('.log-reason')!.classList.contains('error')).toBe(true)
      expect(entry(books).querySelector('.log-status')!.classList.contains('error')).toBe(false)
    })

    it('are orange for a failure that is a mistake of the client', async () => {
      api.events.find(event => event.id === mqttEffect)!.failure = { status: '404 Not Found', reason: 'no such room' }

      const { entry } = await mountTimeline()

      expect(entry(books).querySelector('.log-reason')!.classList.contains('warning')).toBe(true)
    })

    it('show the status of a failure without a reason in the second line of an effect', async () => {
      api.events.find(event => event.id === mqttEffect)!.failure = { status: 'Busy', reason: '' }

      const { secondLine } = await mountTimeline()

      expect(secondLine(books)).toBe('MQTT: Busy')
    })

    it('do not color a status that a script returned on purpose', async () => {
      const { entry } = await mountTimeline()

      // a 500 without a failure
      expect(entry('dd000005-0000-4000-8000-000000000005').querySelector('.log-status')!.className).toBe('log-status')
    })

    it('link the full view of the root', async () => {
      const { entry, router } = await mountTimeline()

      expect(entry(books).querySelector('a')!.getAttribute('href')).toBe(router.resolve({ name: 'httpRequest', params: { id: books } }).href)
    })
  })

  describe('selection', () => {
    it('opens the chain of a clicked entry and puts its first event in the address', async () => {
      const { timeline, entry, steps, stepTitles, currentStep, router, click } = await mountTimeline()

      await click(entry(books).querySelector('td')!)

      expect(router.currentRoute.value.query.event).toBe(books)
      expect(stepTitles()).toEqual(['POST /books', 'mokapi.shop.avro', 'sensors/456/data', 'home/livingroom/temperature'])
      expect(steps()).toHaveLength(4)
      expect(currentStep()).toBe('POST /books')
      expect(text(timeline.get('.panel-stub').element)).toBe(books)
      expect(entry(books).getAttribute('aria-selected')).toBe('true')
    })

    it('selects the first failed event of a chain with a click, the marked entry is the root', async () => {
      api.events.find(event => event.id === kafkaEffect)!.failure = { status: 'Rejected', reason: 'x' }
      const { timeline, entry, currentStep, router, click } = await mountTimeline()

      await click(entry(books).querySelector('td')!)

      expect(router.currentRoute.value.query.event).toBe(kafkaEffect)
      expect(currentStep()).toBe('mokapi.shop.avro')
      expect(text(timeline.get('.panel-stub').element)).toBe(kafkaEffect)
      expect(entry(books).getAttribute('aria-selected')).toBe('true')
    })

    it('selects the first failed event again with a click on the chain that is open', async () => {
      api.events.find(event => event.id === kafkaEffect)!.failure = { status: 'Rejected', reason: 'x' }
      const { entry, router, click } = await mountTimeline(`?event=${books}`)

      await click(entry(books).querySelector('td')!)

      expect(router.currentRoute.value.query.event).toBe(kafkaEffect)
    })

    it('shows the details of another event of the chain with a click on its row', async () => {
      const { timeline, steps, currentStep, entry, router, click } = await mountTimeline(`?event=${books}`)

      await click(steps()[1].querySelector('.chain-offset')!)

      expect(router.currentRoute.value.query.event).toBe(kafkaEffect)
      expect(currentStep()).toBe('mokapi.shop.avro')
      expect(text(timeline.get('.panel-stub').element)).toBe(kafkaEffect)
      expect(steps()).toHaveLength(4)
      expect(entry(books).getAttribute('aria-selected')).toBe('true')
    })

    it('does not leave the Timeline with a click on a title', async () => {
      const { steps, router } = await mountTimeline(`?event=${books}`)
      const event = new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 })

      steps()[1].querySelector('a')!.dispatchEvent(event)
      await flushPromises()

      expect(event.defaultPrevented).toBe(true)
      expect(router.currentRoute.value.query.event).toBe(kafkaEffect)
    })

    it('opens the chain of an effect in the address with that event selected', async () => {
      const { currentStep, entry, stepTitles } = await mountTimeline(`?event=${mqttEffect}`)

      expect(currentStep()).toBe('sensors/456/data')
      expect(stepTitles()).toHaveLength(4)
      expect(entry(books).getAttribute('aria-selected')).toBe('true')
    })

    it('closes the chain with Escape, the Protocols menu first, also from a checkbox of it', async () => {
      const { timeline, router, key, button, click } = await mountTimeline(`?event=${books}`)
      await click(button(/^Protocols/))
      const checkbox = timeline.get('.dropdown-menu input').element

      await key('Escape', checkbox)
      expect(timeline.get('.dropdown-menu').classes()).not.toContain('show')
      expect(router.currentRoute.value.query.event).toBe(books)

      await key('Escape')
      expect(router.currentRoute.value.query.event).toBeUndefined()
    })

    it('closes the Protocols menu with Escape without a selected chain', async () => {
      const { timeline, key, button, click } = await mountTimeline()
      await click(button(/^Protocols/))
      expect(timeline.get('.dropdown-menu').classes()).toContain('show')

      await key('Escape', timeline.get('.dropdown-menu input').element)

      expect(timeline.get('.dropdown-menu').classes()).not.toContain('show')
    })

    it('steps through the chains with the arrow keys and with Newer and Older', async () => {
      const { entries, currentStep, router, key, button, click } = await mountTimeline(`?event=${books}`)
      const next = entries().findIndex(row => row.getAttribute('aria-selected') === 'true') + 1

      await key('ArrowDown')
      expect(router.currentRoute.value.query.event).toBe(entries()[next].querySelector('a')!.getAttribute('href')!.split('/').pop())
      expect(currentStep()).not.toBe('POST /books')

      await click(button('Newer'))
      expect(router.currentRoute.value.query.event).toBe(books)
    })

    it('has Newer and Older without action at the ends of the list', async () => {
      const { entries, button, click, router } = await mountTimeline()
      await click(entries()[0].querySelector('td')!)
      const first = router.currentRoute.value.query.event

      expect(button('Newer').getAttribute('aria-disabled')).toBe('true')
      await click(button('Newer'))

      expect(router.currentRoute.value.query.event).toBe(first)
      expect(button('Older').getAttribute('aria-disabled')).toBeNull()
    })

    it('keeps the selected chain on the right when a filter hides it, with no entry marked', async () => {
      const { timeline, steps, button, click } = await mountTimeline('?event=dd000008-0000-4000-8000-000000000008')
      expect(steps()).toHaveLength(1)

      await click(button('With effects'))

      expect(steps()).toHaveLength(1)
      expect(timeline.find('tr[aria-selected="true"]').exists()).toBe(false)
      expect(button('Newer').getAttribute('aria-disabled')).toBe('true')
      expect(button('Older').getAttribute('aria-disabled')).toBe('true')
    })

    it('scrolls the chain on the right to its top for another chain', async () => {
      const { timeline, key } = await mountTimeline(`?event=${books}`)
      const scroller = timeline.get('.detail-scroll').element
      scroller.scrollTop = 120

      await key('ArrowDown')

      expect(scroller.scrollTop).toBe(0)
    })
  })

  describe('filters', () => {
    it('Only failed shows the failed chains and counts chains', async () => {
      const { entries, button, click } = await mountTimeline()
      const all = entries().length
      const count = Number(text(button(/^Only failed/).querySelector('b')))

      await click(button(/^Only failed/))

      expect(count).toBeGreaterThan(0)
      expect(entries()).toHaveLength(count)
      expect(count).toBeLessThan(all)
      expect(button(/^Only failed/).getAttribute('aria-pressed')).toBe('true')
    })

    it('With effects hides the chains of a single event', async () => {
      const { entries, entry, button, click } = await mountTimeline()

      await click(button('With effects'))

      expect(entries()).toHaveLength(2)
      expect(entry(books)).toBeDefined()
      expect(entry(jobRun)).toBeDefined()
    })

    it('Protocols shows the chains with an event of the protocol, the chain stays whole', async () => {
      const { timeline, entries, entry, steps, click } = await mountTimeline()
      await click(timeline.get('button[aria-haspopup]').element)

      await timeline.findAll('.dropdown-item').find(item => text(item.element) === 'Kafka')!.get('input').setValue(true)

      // the books request has a Kafka message as an effect
      expect(entry(books)).toBeDefined()
      expect(entry(jobRun)).toBeUndefined()
      expect(entries().length).toBeGreaterThan(1)
      expect(text(timeline.get('button[aria-haspopup]').element)).toBe('Protocols (1)')
      await click(entry(books).querySelector('td')!)
      expect(steps()).toHaveLength(4)
    })

    it('lists the protocols of the filter', async () => {
      const { timeline } = await mountTimeline()

      expect([...timeline.element.querySelectorAll('.dropdown-item')].map(item => text(item)))
        .toEqual(['HTTP', 'Kafka', 'MQTT', 'WebSocket', 'LDAP', 'Mail', 'Jobs'])
    })

    it('goes back to the first page when a filter changes', async () => {
      const { timeline, entries, button, click } = await mountTimeline('', 10)
      await click(timeline.get('[aria-label="Next"]').element)
      expect(timeline.get('.page-item.active').text()).toBe('2')

      await click(button('With effects'))

      expect(entries()).toHaveLength(2)
      expect(text(timeline.get('.small.text-muted').element)).toBe('Showing 2 of 2 chains')
    })
  })

  it('pages over the chains', async () => {
    const all = await mountTimeline()
    const total = all.entries().length
    all.timeline.unmount()

    const { timeline, entries } = await mountTimeline('', 10)

    expect(entries()).toHaveLength(10)
    expect(text(timeline.get('.small.text-muted').element)).toBe(`Showing 10 of ${total} chains`)
  })

  it('opens the page of the chain of an address', async () => {
    const { timeline, entry } = await mountTimeline(`?event=${books}`, 10)

    expect(entry(books)).toBeDefined()
    expect(timeline.get('.page-item.active').text()).not.toBe('1')
  })

  describe('with little room', () => {
    beforeEach(() => { room = 759 })

    it('shows the list while no chain is open', async () => {
      const { left, right } = await mountTimeline()

      expect(left().isVisible()).toBe(true)
      expect(right().exists()).toBe(false)
    })

    it('shows the chain instead of the list with a button back, which leads to the list', async () => {
      const { timeline, left, right, router, click } = await mountTimeline(`?event=${books}`)

      expect(left().element.getAttribute('style')).toContain('display: none')
      expect(text(right().get('.detail-back').element)).toBe('Timeline')

      await click(right().get('.detail-back').element)

      expect(router.currentRoute.value.query.event).toBeUndefined()
      expect(left().element.getAttribute('style') ?? '').not.toContain('display: none')
      expect(timeline.find('.detail-side').exists()).toBe(false)
    })
  })

  it('has no button back where both sides are shown', async () => {
    const { right } = await mountTimeline(`?event=${books}`)

    expect(right().find('.detail-back').exists()).toBe(false)
  })

  describe('Pause', () => {
    it('is offered while the page reloads', async () => {
      const { timeline } = await mountTimeline('?refresh=5')

      const pause = timeline.get('.log-pause button')
      expect(text(pause.element)).toBe('Pause')
      await pause.trigger('click')
      expect(text(timeline.get('.log-pause').element)).toContain('Paused')
      expect(text(timeline.get('.log-pause button').element)).toBe('Resume')
    })

    it('is not offered without a reload interval', async () => {
      const { timeline } = await mountTimeline()

      expect(timeline.find('.log-pause').exists()).toBe(false)
    })

    it('stays on when a filter changes', async () => {
      const { timeline, button, click } = await mountTimeline('?refresh=5')
      await timeline.get('.log-pause button').trigger('click')

      await click(button('With effects'))

      expect(text(timeline.get('.log-pause').element)).toContain('Paused')
    })
  })
})
