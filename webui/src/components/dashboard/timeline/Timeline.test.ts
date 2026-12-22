import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import dayjs from 'dayjs'
import { flushPromises } from '@vue/test-utils'
import { loadTimelineDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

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
const books = { id: 'dd000011-0000-4000-8000-000000000011', time: '2023-02-14T10:11:00.000000+01:00' }
const jobRun = '7001'
const orphan = '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a05'

const depthOf = (row: Element) => row.getAttribute('data-depth')

// `pageSize` 1000 puts every root on one page, so a test finds its rows
async function mountTimeline(query = '', pageSize = 1000) {
  localStorage.setItem('page_size', String(pageSize))
  const { wrapper: timeline, router } = await api.mountAt(Timeline, {}, `/timeline${query}`)

  const rows = () => [...timeline.element.querySelectorAll('tbody tr')]
  const roots = () => rows().filter(row => depthOf(row) === '0')
  const cells = (row: Element) => [...row.querySelectorAll('td')].map(td => text(td))
  // the root row and the rows of its effects, found by the link to the root's full view
  const chainOf = (rootId: string) => {
    const all = rows()
    const start = all.findIndex(row => row.querySelector(`a[href$="/${rootId}"]`))
    const effects: Element[] = []
    for (let i = start + 1; i < all.length && depthOf(all[i]) !== '0'; i++) {
      effects.push(all[i])
    }
    return { root: all[start], effects }
  }
  return { timeline, router, rows, roots, cells, chainOf }
}

describe('Timeline', () => {
  beforeEach(async () => {
    api = await loadTimelineDashboard()
    Timeline = (await import('./Timeline.vue')).default
  })

  afterEach(() => {
    delete (Element.prototype as Partial<Element>).scrollIntoView
    resetDashboard()
  })

  it('asks for the newest 1000 events once', async () => {
    await mountTimeline()

    const urls = vi.mocked(fetch).mock.calls.map(([url]) => String(url)).filter(url => url.startsWith('/api/events'))
    expect(urls).toHaveLength(1)
    expect(urls[0]).toContain('size=1000')
  })

  it('has the columns Time, Protocol, Event, Status, Source and Chain', async () => {
    const { timeline } = await mountTimeline()

    expect([...timeline.element.querySelectorAll('th')].map(th => text(th)))
      .toEqual(['Time', 'Protocol', 'Event', 'Status', 'Source', 'Chain'])
  })

  it('shows a root with its time to the millisecond, protocol, title, status, service and event count', async () => {
    const { chainOf, cells } = await mountTimeline()

    const { root } = chainOf(books.id)
    expect(cells(root)).toEqual([
      dayjs(books.time).format('YYYY-MM-DD HH:mm:ss.SSS'), 'HTTP', 'POST /books', '201', 'Books API', '4 events',
    ])
  })

  it('shows the effects below their root, indented one level per cause, with the offset to the root', async () => {
    const { chainOf, cells } = await mountTimeline()

    const { effects } = chainOf(books.id)
    expect(effects.map(row => depthOf(row))).toEqual(['1', '2', '1'])
    expect(effects.map(row => cells(row)[0])).toEqual(['+4 ms', '+14 ms', '+2.0 s'])
    expect(effects.map(row => cells(row)[1])).toEqual(['Kafka', 'MQTT', 'MQTT'])
    expect(cells(effects[0])[2]).toBe('mokapi.shop.avro')
    expect(effects[1].querySelector('td:nth-child(3) div')!.getAttribute('style')).toContain('padding-left: 2.5rem')
  })

  it('shows the script of an effect and no event count', async () => {
    const { chainOf, cells } = await mountTimeline()

    const { effects } = chainOf(jobRun)
    expect(effects.map(row => cells(row))).toEqual([
      ['+1 ms', 'MQTT', 'home/livingroom/temperature', '', 'mqtt-sensor.js', ''],
      ['+2 ms', 'MQTT', 'sensors/123/data', '', '', ''],
    ])
  })

  it('shows the file name of the config that the script of an effect names', async () => {
    api.stubDashboardFetch(api.events, [{ id: 'mqtt-sensor-config', url: 'file:///mocks/sensor-bridge.js', provider: 'file', time: '', refs: [] }])
    const mqtt = api.events.find(event => event.id === '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a06')!
    mqtt.data = { ...mqtt.data, script: 'mqtt-sensor-config' }
    const { chainOf, cells } = await mountTimeline()

    expect(cells(chainOf(jobRun).effects[0])[4]).toBe('sensor-bridge.js')
  })

  it('shows a job run as a root with its schedule and the number of its events', async () => {
    const { chainOf, cells } = await mountTimeline()

    const { root } = chainOf(jobRun)
    expect(cells(root).slice(1)).toEqual(['Job', 'every (every 1m)', 'Success', '', '3 events'])
  })

  it('shows an event whose cause is not kept as a root with a note', async () => {
    const { chainOf } = await mountTimeline()

    const { root } = chainOf(orphan)
    expect(depthOf(root)).toBe('0')
    expect(text(root)).toContain('caused by an event that is no longer kept')
  })

  it('links a row to the full view of its event', async () => {
    const { chainOf, router } = await mountTimeline()

    const { root, effects } = chainOf(books.id)
    expect(root.querySelector('a')!.getAttribute('href')).toBe(router.resolve({ name: 'httpRequest', params: { id: books.id } }).href)
    expect(effects[0].querySelector('a')!.getAttribute('href'))
      .toBe(router.resolve({ name: 'kafkaMessage', params: { id: 'cff487df-1fe0-4e1b-b0f6-e599bc61283c' } }).href)
  })

  it('hides roots without effects with Only chains', async () => {
    const { timeline, roots, cells } = await mountTimeline()

    await timeline.get('#timeline-only-chains').setValue(true)

    expect(roots().map(row => cells(row)[2])).toEqual(expect.arrayContaining(['POST /books', 'every (every 1m)']))
    expect(roots()).toHaveLength(2)
  })

  it('filters the roots by protocol and keeps their effects', async () => {
    const { timeline, rows, roots, cells } = await mountTimeline()

    await timeline.get('button[aria-haspopup]').trigger('click')
    const jobs = [...timeline.findAll('.dropdown-item')].find(item => text(item.element) === 'Jobs')!
    await jobs.get('input').setValue(true)

    expect(roots().length).toBeGreaterThan(0)
    expect(roots().every(row => cells(row)[1] === 'Job')).toBe(true)
    expect(rows().some(row => cells(row)[1] === 'MQTT')).toBe(true)
  })

  it('shows all roots again when a protocol is taken out of the filter', async () => {
    const { timeline, roots } = await mountTimeline()
    const all = roots().length
    await timeline.get('button[aria-haspopup]').trigger('click')
    const jobs = timeline.findAll('.dropdown-item').find(item => text(item.element) === 'Jobs')!

    await jobs.get('input').setValue(true)
    expect(roots().length).toBeLessThan(all)
    await jobs.get('input').setValue(false)

    expect(roots()).toHaveLength(all)
    expect(text(timeline.get('button[aria-haspopup]').element)).toBe('Protocols')
  })

  it('goes back to the first page when the filter changes', async () => {
    const { timeline, roots } = await mountTimeline('', 10)
    await timeline.get('[aria-label="Next"]').trigger('click')
    expect(timeline.get('.page-item.active').text()).toBe('2')

    await timeline.get('#timeline-only-chains').setValue(true)

    expect(roots()).toHaveLength(2)
    expect(text(timeline.get('.row .small.text-muted').element)).toBe('Showing 2 of 2 root events')
  })

  it('lists the protocols of the filter', async () => {
    const { timeline } = await mountTimeline()

    expect([...timeline.element.querySelectorAll('.dropdown-item')].map(item => text(item)))
      .toEqual(['HTTP', 'Kafka', 'MQTT', 'WebSocket', 'LDAP', 'Mail', 'Jobs'])
  })

  it('opens the detail panel of a clicked row and puts the event in the address', async () => {
    const { timeline, chainOf, router } = await mountTimeline()

    chainOf(books.id).root.querySelector('td')!.dispatchEvent(new MouseEvent('click', { bubbles: true, button: 0 }))
    await flushPromises()

    expect(router.currentRoute.value.query.event).toBe(books.id)
    expect(text(timeline.get('.panel-stub').element)).toBe(books.id)
    expect(chainOf(books.id).root.getAttribute('aria-selected')).toBe('true')
  })

  it('steps through the rows with the arrow keys and closes the protocols menu before the panel with Escape', async () => {
    // jsdom has no scrollIntoView, which follows the selection
    Element.prototype.scrollIntoView = vi.fn()
    const { timeline, router, chainOf } = await mountTimeline(`?event=${books.id}`)
    const key = async (name: string) => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true }))
      await flushPromises()
    }

    await key('ArrowDown')
    expect(router.currentRoute.value.query.event).toBe('cff487df-1fe0-4e1b-b0f6-e599bc61283c')
    expect(chainOf(books.id).effects[0].getAttribute('aria-selected')).toBe('true')

    await key('ArrowUp')
    expect(router.currentRoute.value.query.event).toBe(books.id)

    await timeline.get('button[aria-haspopup]').trigger('click')
    await key('Escape')
    expect(timeline.get('.dropdown-menu').classes()).not.toContain('show')
    expect(router.currentRoute.value.query.event).toBe(books.id)

    await key('Escape')
    expect(router.currentRoute.value.query.event).toBeUndefined()
  })

  it('opens the panel of an event from the address', async () => {
    const { timeline } = await mountTimeline(`?event=${jobRun}`)

    expect(text(timeline.get('.panel-stub').element)).toBe(jobRun)
  })

  it('tells the panel that the event is missing when it is not among the loaded ones', async () => {
    const { timeline } = await mountTimeline('?event=gone')

    expect(text(timeline.get('.panel-stub').element)).toBe('missing')
  })

  it('pages over the roots', async () => {
    const all = await mountTimeline()
    const total = all.roots().length
    all.timeline.unmount()

    const { timeline, roots } = await mountTimeline('', 10)

    expect(roots()).toHaveLength(10)
    expect(text(timeline.get('.row .small.text-muted').element)).toBe(`Showing 10 of ${total} root events`)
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
  })
})
