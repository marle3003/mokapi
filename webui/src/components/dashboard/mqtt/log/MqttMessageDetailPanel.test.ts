import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { formatDateTime } from '../../../../../e2e/tests/helpers/format'
import { loadMqttDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { content, hasElementWithText, labelled, openTab, selectedTab, tableRows, tabNames, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the Event Handlers label is part of the panel, the list below it needs source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/mqtt-dashboard-api')
let MqttMessageDetailPanel: typeof import('./MqttMessageDetailPanel.vue').default

// The message events of the MQTT mock (e2e/mocks/mqtt.ts): the first of the home topic, then the
// ones added for the log, newId(1) to newId(10), and the rejected messages of the adapter.
const newId = (n: number) => `3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a${n.toString(16).padStart(2, '0')}`
const homeFirst = '9f8bd24d-1480-4d2d-a1b4-f022aeddeaf8'
const retained = newId(1)
const instance456 = newId(2)
const withEventHandlers = newId(4)
const fromScript = newId(6)
const withProperties = newId(8)

async function mountPanel(messageId: string) {
  const service = api.clusters[0].name
  const { wrapper, router } = await api.mountAt(
    MqttMessageDetailPanel,
    { messageId },
    { name: 'mqttServiceLog', params: { service } },
  )
  return { panel: wrapper, router, service }
}

describe('MqttMessageDetailPanel', () => {
  beforeEach(async () => {
    api = await loadMqttDashboard()
    MqttMessageDetailPanel = (await import('./MqttMessageDetailPanel.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the topic with its link, the QoS and the time in the head, no retain badge', async () => {
    const { panel, router, service } = await mountPanel(instance456)

    const head = panel.element
    const topic = labelled(head, 'Topic')!
    expect(text(topic)).toBe('sensors/456/data')
    expect(topic.getAttribute('href')).toBe(
      router.resolve({ name: 'mqttTopic', params: { service, topic: 'sensors/{sensorId}/data' } }).href)
    expect(text(labelled(head, 'Time'))).toBe(formatDateTime('2026-02-15T08:01:00+01:00'))
    expect(labelled(head, 'Retain')).toBeUndefined()
  })

  it('shows the retain badge of a retained message', async () => {
    const { panel } = await mountPanel(retained)

    expect(text(labelled(panel.element, 'Retain'))).toBe('Retained')
  })

  it('shows the QoS of a message in the summary', async () => {
    const withQos1 = (await mountPanel(withProperties)).panel
    const withQos0 = (await mountPanel(instance456)).panel

    expect(text(labelled(withQos1.element, 'QoS'))).toBe('1')
    expect(text(labelled(withQos0.element, 'QoS'))).toBe('0')
  })

  it('has the sub tabs Value and Details, Value is selected', async () => {
    const { panel } = await mountPanel(homeFirst)

    expect(tabNames(panel)).toEqual(['Value', 'Details'])
    expect(selectedTab(panel)).toEqual(['Value'])
    expect(text(content(panel))).toContain('"sensorId"')

    await openTab(panel, 'Details')

    expect(selectedTab(panel)).toEqual(['Details'])
    expect(text(labelled(content(panel), 'Content Type'))).toBe('application/json')
  })

  it('shows the client with its link and the Event Handlers in Details', async () => {
    const { panel, router, service } = await mountPanel(withEventHandlers)

    await openTab(panel, 'Details')

    const client = labelled(content(panel), 'Client')!
    expect(text(client)).toBe('mqtt-client-1')
    expect(client.querySelector('a')!.getAttribute('href')).toBe(
      router.resolve({ name: 'mqttClient', params: { service, clientId: 'mqtt-client-1' } }).href)
    expect(hasElementWithText(content(panel), 'Event Handlers')).toBe(true)
  })

  it('shows no Event Handlers in Details for a message without', async () => {
    const { panel } = await mountPanel(homeFirst)

    await openTab(panel, 'Details')

    expect(hasElementWithText(content(panel), 'Event Handlers')).toBe(false)
  })

  it('lists the MQTT 5 properties that are set in Details', async () => {
    const { panel } = await mountPanel(withProperties)

    await openTab(panel, 'Details')

    expect(tableRows(labelled(content(panel), 'Properties')!)).toEqual([
      ['contentType', 'application/json'],
      ['correlationData', 'req-7'],
      ['messageExpiryInterval', '60'],
      ['payloadFormatIndicator', '1'],
      ['responseTopic', 'home/livingroom/temperature/ack'],
    ])
  })

  it('has no Properties table in Details for a message without', async () => {
    const { panel } = await mountPanel(homeFirst)

    await openTab(panel, 'Details')

    expect(labelled(content(panel), 'Properties')).toBeUndefined()
  })

  it('links the client of a message from a script to the script', async () => {
    const { panel, router } = await mountPanel(fromScript)

    await openTab(panel, 'Details')

    const client = labelled(content(panel), 'Client')!
    expect(text(client)).toBe('mokapi-script')
    expect(client.querySelector('a')!.getAttribute('href')).toBe(
      router.resolve({ name: 'config', params: { id: 'examples/mqtt-sensor.js' } }).href)
  })

  describe('rejected messages', () => {
    beforeEach(() => {
      api.stubDashboardFetch([api.rejected, api.rejectedWithoutMessage, ...api.events])
    })

    it('starts with status and reason of a rejected message and shows its value', async () => {
      const { panel } = await mountPanel(api.rejected.id)

      const why = panel.element.querySelector('.problem-why')!
      expect(text(why.querySelector('strong'))).toBe('Rejected')
      expect(text(why.querySelector('p'))).toBe(api.rejected.failure.reason)
      // above the head of the message, and no second error below it
      expect(why.nextElementSibling!.querySelector('#message-topic')).not.toBeNull()
      expect(labelled(panel.element, 'Error')).toBeUndefined()
      expect(text(content(panel))).toContain('"sensorId"')
    })

    it('shows the value as sent for a rejected message without configuration', async () => {
      const { panel } = await mountPanel(api.rejectedWithoutMessage.id)

      expect(text(panel.element.querySelector('.problem-why'))).toContain('invalid message: not json')
      expect(text(content(panel))).toContain('not json')
    })

    it('shows the value and the unknown topic of a rejected message as text', async () => {
      const unknown = {
        ...api.rejectedWithoutMessage,
        traits: { ...api.rejectedWithoutMessage.traits, topic: 'home/unknown' },
        data: { ...api.rejectedWithoutMessage.data, topic: 'home/unknown', error: 'topic home/unknown not found' },
      }
      api.stubDashboardFetch([unknown])

      const { panel } = await mountPanel(unknown.id)

      const topic = labelled(panel.element, 'Topic')!
      expect(text(topic)).toBe('home/unknown')
      expect(topic.closest('a') ?? topic.querySelector('a')).toBeNull()
      expect(text(content(panel))).toContain('not json')
    })

    it('shows no box for an accepted message', async () => {
      const { panel } = await mountPanel(homeFirst)

      expect(text(content(panel))).toContain('"sensorId"')
      expect(panel.find('.problem-why').exists()).toBe(false)
    })
  })

  it('shows the box of a script error above an accepted message', async () => {
    const accepted = api.events.find(e => e.id === homeFirst)!
    api.stubDashboardFetch([{ ...accepted, failure: { status: 'Script error', reason: 'audit is not defined' } }])

    const { panel } = await mountPanel(homeFirst)

    expect(text(panel.element.querySelector('.problem-why'))).toContain('audit is not defined')
    expect(text(labelled(panel.element, 'Topic'))).toBe('home/livingroom/temperature')
  })

  describe('a message rejected by its schema', () => {
    const invalid = newId(11)

    it('says how many errors it has in the box and opens on them', async () => {
      const { panel } = await mountPanel(invalid)

      const why = panel.element.querySelector('.problem-why')!
      expect([...why.children].map(e => text(e))).toEqual(['Rejected', '2 validation errors'])
      expect(tabNames(panel)).toEqual(['Value', 'Details', 'Errors 2'])
      expect(selectedTab(panel)).toEqual(['Errors 2'])
      expect(tableRows(content(panel).querySelector('table')!).map(cells => cells[0])).toEqual(['/temp', '/timestamp'])
    })

    it('keeps the tab the user picked, and the usual one for a valid message', async () => {
      const { panel } = await mountPanel(invalid)

      await panel.setProps({ messageId: homeFirst })
      await flushPromises()
      expect(selectedTab(panel)).toEqual(['Value'])

      await openTab(panel, 'Details')
      await panel.setProps({ messageId: invalid })
      await flushPromises()

      expect(selectedTab(panel)).toEqual(['Details'])
    })
  })
})
