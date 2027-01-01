import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadTimelineDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'
import { scriptLabel, type TimelineChain, type TimelineRow } from '@/composables/timeline'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/timeline-dashboard-api')
let ChainView: typeof import('./ChainView.vue').default
let buildTimeline: typeof import('@/composables/timeline').buildTimeline

const books = 'dd000011-0000-4000-8000-000000000011'
const kafkaEffect = 'cff487df-1fe0-4e1b-b0f6-e599bc61283c'
const orphan = '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a05'

// The chains of the mock events (e2e/mocks/): the books request has a Kafka message 4 ms after it, which has an MQTT
// message 10 ms later, and an MQTT message 2 s after the request. `with` changes events before the chains are built.
function chainOf(rootId: string, change: Record<string, Partial<ServiceEvent>> = {}): TimelineChain {
  const events = api.events.map(event => ({ ...event, ...change[event.id] }) as ServiceEvent)
  return buildTimeline(events).find(chain => chain.root.event.id === rootId)!
}

type Props = { chain: TimelineChain, selectedId?: string, neighbours?: { newer: boolean, older: boolean }, scriptOf?: (row: TimelineRow) => string | undefined }

async function mountChain({ chain, selectedId, neighbours = { newer: true, older: true }, scriptOf = row => scriptLabel(row.script, []) }: Props) {
  const { wrapper, router } = await api.mountAt(ChainView, { chain, selectedId, neighbours, scriptOf })
  const rows = () => wrapper.findAll('li')
  return { wrapper, router, rows }
}

describe('ChainView', () => {
  beforeEach(async () => {
    api = await loadTimelineDashboard()
    ChainView = (await import('./ChainView.vue')).default
    buildTimeline = (await import('@/composables/timeline')).buildTimeline
  })

  afterEach(resetDashboard)

  it('has the time of the root, its service and the number of effects above the title of the root', async () => {
    const { wrapper } = await mountChain({ chain: chainOf(books) })

    expect(text(wrapper.get('.chain-facts').element)).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\.000 · Books API · 3 effects$/)
    expect(text(wrapper.get('h2').element)).toBe('POST /books')
  })

  it('leaves out the effects of a chain that has none', async () => {
    const { wrapper } = await mountChain({ chain: chainOf('7001') })
    const single = await mountChain({ chain: chainOf(orphan) })

    expect(text(wrapper.get('.chain-facts').element)).toMatch(/ · 2 effects$/)
    expect(text(single.wrapper.get('.chain-facts').element)).not.toMatch(/effect/)
  })

  it('says 1 effect for a single one', async () => {
    const chain = chainOf(books)
    chain.effects = [chain.effects[0]]

    const { wrapper } = await mountChain({ chain })

    expect(text(wrapper.get('.chain-facts').element)).toMatch(/ · 1 effect$/)
  })

  it('has one row per event: start for the root and the offset to the root for the effects', async () => {
    const { rows } = await mountChain({ chain: chainOf(books) })

    expect(rows().map(row => text(row.get('.chain-offset').element))).toEqual(['start', '+4 ms', '+14 ms', '+2.0 s'])
    expect(rows().map(row => text(row.get('.badge').element))).toEqual(['HTTP', 'Kafka', 'MQTT', 'MQTT'])
    expect(rows().map(row => text(row.get('.chain-name').element))).toEqual(['POST /books', 'mokapi.shop.avro', 'sensors/456/data', 'home/livingroom/temperature'])
  })

  it('indents an effect of an effect one level more', async () => {
    const { rows } = await mountChain({ chain: chainOf(books) })

    expect(rows().map(row => row.attributes('style'))).toEqual(['--depth: 0;', '--depth: 1;', '--depth: 2;', '--depth: 1;'])
  })

  it('has an arrow in front of every effect, so that the indent reads as caused by, and none in front of the root', async () => {
    const { rows } = await mountChain({ chain: chainOf(books) })

    expect(rows().map(row => row.find('.chain-cause').exists())).toEqual([false, true, true, true])
    // the offset and the order say the same to a screen reader
    expect(rows()[1].get('.chain-cause').attributes('aria-hidden')).toBe('true')
  })

  it('shows the status of an event, uncolored while nothing failed', async () => {
    const { rows } = await mountChain({ chain: chainOf(books) })

    const status = rows()[0].get('.chain-status')
    expect(text(status.element)).toBe('201')
    expect(status.classes()).toEqual(['chain-status'])
  })

  it('names the service of the root and the script of an effect, a job and an event without a script have none', async () => {
    const books4 = await mountChain({ chain: chainOf(books) })
    const job = await mountChain({ chain: chainOf('7001') })

    const second = (rows: () => { find: (selector: string) => { exists: () => boolean, text: () => string } }[]) =>
      rows().map(row => row.find('.log-detail').exists() ? row.find('.log-detail').text() : undefined)
    expect(second(books4.rows)[0]).toBe('Books API')
    expect(second(job.rows)).toEqual([undefined, 'mqtt-sensor.js', undefined])
  })

  describe('a failure', () => {
    const failure = (status: string, reason: string) => ({ failure: { status, reason } })

    it('has the first violation of a failed validation as its reason', async () => {
      const data = { validationErrors: [{ path: '/a', message: 'invalid type' }] } as unknown as ServiceEvent['data']
      const chain = chainOf(books, { [kafkaEffect]: { ...failure('Rejected', '1 validation error: ...'), data: { ...api.events.find(e => e.id === kafkaEffect)!.data, ...data } } })

      const { rows } = await mountChain({ chain })

      expect(text(rows()[1].get('.log-reason').element)).toBe('/a: invalid type')
    })

    it('has a square in the error color and its reason, the status of an event with a failure is colored', async () => {
      const chain = chainOf(books, { [kafkaEffect]: failure('Rejected', 'validation error: orderId is missing') })

      const { rows } = await mountChain({ chain })

      const row = rows()[1]
      expect(row.get('.chain-dot').classes()).toContain('error')
      expect(row.get('.log-reason').classes()).toContain('error')
      expect(text(row.get('.log-reason').element)).toBe('validation error: orderId is missing')
      expect(rows()[0].get('.chain-dot').classes()).not.toContain('error')
    })

    it('keeps the script of a failed effect below its reason, the script is what the user looks for', async () => {
      const chain = chainOf('7001', { '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a06': failure('Script error', 'x is not defined') })

      const { rows } = await mountChain({ chain })

      const row = rows()[1]
      expect(text(row.get('.log-reason').element)).toBe('Script error: x is not defined')
      expect(text(row.get('.log-detail').element)).toBe('mqtt-sensor.js')
      expect(row.findAll('.log-reason, .log-detail').map(line => text(line.element))).toEqual(['Script error: x is not defined', 'mqtt-sensor.js'])
    })

    it('keeps the service of a failed root below its reason', async () => {
      const chain = chainOf(books, { [books]: failure('404 Not Found', 'no matching endpoint') })

      const { rows } = await mountChain({ chain })

      expect(text(rows()[0].get('.log-detail').element)).toBe('Books API')
    })

    it('keeps the note of a failed root whose cause is gone below its reason', async () => {
      const chain = chainOf(orphan, { [orphan]: failure('Script error', 'x is not defined') })

      const { rows } = await mountChain({ chain })

      expect(text(rows()[0].get('.log-detail').element)).toBe('caused by an event that is no longer kept')
    })

    it('has the whole reason as its tooltip, the line may be cut off', async () => {
      const chain = chainOf(books, { [kafkaEffect]: failure('Script error', 'x is not defined') })

      const { rows } = await mountChain({ chain })

      expect(rows()[1].get('.log-reason').attributes('title')).toBe('Script error: x is not defined')
    })

    it('is orange for a 4xx and red for everything else', async () => {
      const chain = chainOf(books, {
        [books]: failure('404 Not Found', 'no matching endpoint'),
        [kafkaEffect]: failure('Script error', 'x is not defined'),
      })

      const { rows } = await mountChain({ chain })

      expect(rows()[0].get('.chain-dot').classes()).toContain('warning')
      expect(rows()[0].get('.log-reason').classes()).toContain('warning')
      expect(rows()[1].get('.chain-dot').classes()).toContain('error')
      expect(text(rows()[1].get('.log-reason').element)).toBe('Script error: x is not defined')
    })

    it('shows a failure without a reason by its colored status, nothing is hidden', async () => {
      const chain = chainOf(books, { [books]: failure('500', '') })

      const { rows } = await mountChain({ chain })

      expect(rows()[0].find('.log-reason').exists()).toBe(false)
      expect(rows()[0].get('.chain-dot').classes()).toContain('error')
      expect(rows()[0].get('.chain-status').classes()).toContain('error')
    })

    it('has no color for a status that a script returned on purpose', async () => {
      const original = api.events.find(event => event.id === books)!.data as HttpEventData
      const chain = chainOf(books, { [books]: { data: { ...original, response: { ...original.response!, statusCode: 500 } } } })

      const { rows } = await mountChain({ chain })

      expect(text(rows()[0].get('.chain-status').element)).toBe('500')
      expect(rows()[0].get('.chain-status').classes()).toEqual(['chain-status'])
      expect(rows()[0].get('.chain-dot').classes()).toEqual(['chain-dot'])
    })
  })

  it('says that the cause of a root is no longer kept', async () => {
    const { rows } = await mountChain({ chain: chainOf(orphan) })

    expect(text(rows()[0].get('.log-detail').element)).toBe('caused by an event that is no longer kept')
  })

  describe('selection', () => {
    it('marks the selected event for assistive technology and the eye', async () => {
      const { rows } = await mountChain({ chain: chainOf(books), selectedId: kafkaEffect })

      expect(rows().map(row => row.get('.chain-name').attributes('aria-current'))).toEqual([undefined, 'true', undefined, undefined])
      expect(rows().map(row => row.classes().includes('is-selected'))).toEqual([false, true, false, false])
    })

    it('selects the event of a clicked row', async () => {
      const { wrapper, rows } = await mountChain({ chain: chainOf(books) })

      await rows()[1].get('.chain-offset').trigger('click')

      expect(wrapper.emitted('select')!.map(([, id]) => id)).toEqual([kafkaEffect])
    })

    it('leaves a click on the title to the parent, which keeps the address of the link', async () => {
      const { wrapper, rows } = await mountChain({ chain: chainOf(books) })

      await rows()[1].get('a').trigger('click')

      expect(wrapper.emitted('link')).toHaveLength(1)
      expect(wrapper.emitted('select')!.map(([, id]) => id)).toEqual([kafkaEffect])
    })
  })

  describe('title', () => {
    it('is the link to the full view of its event', async () => {
      const { rows, router } = await mountChain({ chain: chainOf(books) })

      expect(rows().map(row => row.get('a').attributes('href'))).toEqual([
        router.resolve({ name: 'httpRequest', params: { id: books } }).href,
        router.resolve({ name: 'kafkaMessage', params: { id: kafkaEffect } }).href,
        expect.stringMatching(/\/mqtt\/messages\//),
        expect.stringMatching(/\/mqtt\/messages\//),
      ])
    })

    it('has its whole text as tooltip, a long title is cut off', async () => {
      const { rows } = await mountChain({ chain: chainOf(books) })

      expect(rows().map(row => row.get('.chain-name').attributes('title'))).toEqual(['POST /books', 'mokapi.shop.avro', 'sensors/456/data', 'home/livingroom/temperature'])
    })

    it('is a button for a mail that was rejected, it has no full view', async () => {
      const chain = chainOf(books)
      chain.root = { ...chain.root, event: { ...chain.root.event, traits: { ...chain.root.event.traits, namespace: 'mail' }, data: { messageId: '', error: 'rejected' } as unknown as ServiceEvent['data'] } }

      const { rows } = await mountChain({ chain })

      expect(rows()[0].find('a').exists()).toBe(false)
      expect(text(rows()[0].get('button.chain-name').element)).toBe('POST /books')
    })
  })

  describe('Newer and Older', () => {
    it('step to the neighbours', async () => {
      const { wrapper } = await mountChain({ chain: chainOf(books) })

      await wrapper.findAll('button').find(b => b.text() === 'Older')!.trigger('click')

      expect(wrapper.emitted('neighbour')).toEqual([['older']])
    })

    it.each([['Newer', { newer: false, older: true }], ['Older', { newer: true, older: false }]])('%s is disabled at its end', async (name, neighbours) => {
      const { wrapper } = await mountChain({ chain: chainOf(books), neighbours })

      const button = wrapper.findAll('button').find(b => b.text() === name)!
      await button.trigger('click')

      expect(button.attributes('aria-disabled')).toBe('true')
      expect(wrapper.emitted('neighbour')).toBeUndefined()
    })

    it('are both disabled for a chain that is hidden by a filter', async () => {
      const { wrapper } = await mountChain({ chain: chainOf(books), neighbours: { newer: false, older: false } })

      expect(wrapper.findAll('[aria-disabled="true"]').map(b => b.text())).toEqual(['Newer', 'Older'])
    })
  })
})
