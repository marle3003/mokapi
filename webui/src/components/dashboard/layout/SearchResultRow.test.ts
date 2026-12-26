import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import router from '@/router'
import SearchResultRow from './SearchResultRow.vue'

const item = (type: string, params: { [name: string]: string }): SearchItem =>
  ({ type, title: 'title', fragments: [], params: { type: type.toLowerCase(), ...params } })

// The row is marked when the active tab shows what it opens, with the real routes of the dashboard.
async function isOpenIn(path: string, result: SearchItem) {
  await router.push(path)
  const wrapper = mount(SearchResultRow, { props: { item: result, badge: result.type }, global: { plugins: [router] } })
  return wrapper.find('a').attributes('aria-current') === 'page'
}

describe('SearchResultRow: open result', () => {
  beforeEach(() => {
    // the router scrolls after a navigation
    vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined)
  })

  it('is an MQTT topic', async () => {
    const topic = item('MQTT', { service: 'MQTT API', topic: 'sensors/{id}/data' })

    expect(await isOpenIn('/dashboard/mqtt/service/MQTT%20API/topics/sensors%2F%7Bid%7D%2Fdata', topic)).toBe(true)
    expect(await isOpenIn('/dashboard/mqtt/service/MQTT%20API', topic)).toBe(false)
  })

  it('is a Websocket channel', async () => {
    const channel = item('Websocket', { service: 'Chat API', channel: '/chats/{id}' })

    expect(await isOpenIn('/dashboard/websocket/service/Chat%20API/channels/%2Fchats%2F%7Bid%7D', channel)).toBe(true)
    expect(await isOpenIn('/dashboard/websocket/service/Chat%20API', channel)).toBe(false)
  })

  it('is a Websocket service', async () => {
    const service = item('Websocket', { service: 'Chat API', channels: '2' })

    expect(await isOpenIn('/dashboard/websocket/service/Chat%20API#tab-channels', service)).toBe(true)
  })
})
