import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import Event from './Event.vue'

const event = (title: string, params: { [name: string]: string }): SearchItem =>
  ({ type: 'Event', title, domain: 'Service', fragments: [], params: { type: 'event', id: '1', ...params } })

function card(item: SearchItem) {
  return mount(Event, { props: { item }, global: { stubs: { RouterLink: { template: '<a class="card-body"><slot /></a>' } } } })
}

describe('search card of an event', () => {
  const cases: { name: string, item: SearchItem, label: string, badge?: string }[] = [
    { name: 'a Kafka message', label: 'Message received', badge: 'Kafka', item: event('KEY', { 'traits.namespace': 'kafka', 'traits.type': 'message', 'traits.partition': '0' }) },
    { name: 'a Kafka request', label: 'Request received', badge: 'Kafka', item: event('Fetch', { 'traits.namespace': 'kafka', 'traits.type': 'request' }) },
    { name: 'an MQTT message', label: 'Message', badge: 'MQTT', item: event('home/temperature', { 'traits.namespace': 'mqtt', 'traits.type': 'message' }) },
    { name: 'an MQTT request', label: 'Request received', badge: 'MQTT', item: event('Connect', { 'traits.namespace': 'mqtt', 'traits.type': 'request' }) },
    { name: 'a Websocket message', label: 'Message', badge: 'Websocket', item: event('/chats/general', { 'traits.namespace': 'websocket', 'traits.type': 'message' }) },
    { name: 'a Websocket connection', label: 'Connection', badge: 'Websocket', item: event('Close /chats/general', { 'traits.namespace': 'websocket', 'traits.type': 'connection' }) },
  ]

  for (const { name, item, label, badge } of cases) {
    it(`labels ${name}`, () => {
      const wrapper = card(item)

      expect(wrapper.find('.fw-semibold').text()).toBe(label)
      expect(wrapper.find('.badge').text()).toBe(badge)
    })
  }

  it('shows a partition only for a Kafka message', () => {
    expect(card(cases[0].item).text()).toContain('Partition 0')
    expect(card(cases[1].item).text()).not.toContain('Partition')
  })

  it('links the Websocket connection to its event view', () => {
    const wrapper = mount(Event, {
      props: { item: cases[5].item },
      global: { stubs: { RouterLink: { props: ['to'], template: '<a :data-to="JSON.stringify(to)"><slot /></a>' } } },
    })

    expect(JSON.parse(wrapper.find('a').attributes('data-to')!).name).toBe('websocketEvent')
  })
})
