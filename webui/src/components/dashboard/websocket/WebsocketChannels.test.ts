import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { loadWebsocketDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text, tableRows } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/websocket-dashboard-api')
let WebsocketChannels: typeof import('./WebsocketChannels.vue').default

const quiet = { messages_total: 0, messages_error_total: 0, message_timestamp: 0 }

function channel(name: string, extra: Partial<WebsocketChannel> = {}): WebsocketChannel {
  return { name, summary: '', messages: {}, tags: [], metrics: quiet, ...extra }
}

function service(channels: WebsocketChannel[]): WebsocketService {
  return { name: 'Chat', channels } as unknown as WebsocketService
}

const chat = () => service([
  channel('/chat', { summary: 'All chat messages', tags: [{ name: 'chat' } as Tag], metrics: { messages_total: 12, messages_error_total: 2, message_timestamp: 1_700_000_000 } }),
  channel('/status', { summary: 'Status of the server' }),
  channel('/chats/{chatId}', {
    parameters: ['chatId'],
    instances: [{ name: '/chats/a' }, { name: '/chats/b' }] as WebsocketChannelInstance[],
    metrics: { messages_total: 3, messages_error_total: 0, message_timestamp: 1_700_000_100 },
  }),
])

async function mountTable(props: { service: WebsocketService } = { service: chat() }) {
  return api.mountAt(WebsocketChannels, props, '/websocket/service/Chat')
}

const bodyRows = (wrapper: VueWrapper) => [...wrapper.element.querySelectorAll('tbody tr')]
const rowOf = (wrapper: VueWrapper, name: string) => bodyRows(wrapper).find(row => text(row.querySelector('td')) === name)!
const names = (wrapper: VueWrapper) => bodyRows(wrapper).map(row => text(row.querySelector('td')))

async function filterBy(wrapper: VueWrapper, value: string) {
  await wrapper.get('input[type="search"]').setValue(value)
  await flushPromises()
}

describe('WebsocketChannels', () => {
  beforeEach(async () => {
    api = await loadWebsocketDashboard()
    WebsocketChannels = (await import('./WebsocketChannels.vue')).default
  })

  afterEach(resetDashboard)

  it('has the columns Path, Summary, Messages, Failed and Last, named Channels like its tab', async () => {
    const { wrapper } = await mountTable()

    const table = wrapper.get('table')
    expect(table.attributes('aria-label')).toBe('Channels')
    expect(table.findAll('th').map(th => th.text())).toEqual(['Path', 'Summary', 'Messages', 'Failed', 'Last'])
    expect(table.findAll('th').find(th => th.text() === 'Last')!.attributes('title')).toBe('Time of the last message')
  })

  it('marks Summary and Last, so that a narrow view can leave them out', async () => {
    const { wrapper } = await mountTable()

    expect(wrapper.findAll('th.col-summary').map(th => th.text())).toEqual(['Summary'])
    expect(wrapper.findAll('th.col-last').map(th => th.text())).toEqual(['Last'])
    expect(wrapper.findAll('td.col-summary')).toHaveLength(3)
    expect(wrapper.findAll('td.col-last')).toHaveLength(3)
  })

  it('has no title and no card: the tab names the table', async () => {
    const { wrapper } = await mountTable()

    expect(wrapper.find('h2').exists()).toBe(false)
    expect(wrapper.find('.card').exists()).toBe(false)
  })

  it('lists the channels with their summary, messages, failures and the time of the last message', async () => {
    const { wrapper } = await mountTable()

    const rows = tableRows(wrapper.get('table').element)
    const time = expect.stringMatching(/\d{4}-\d{2}-\d{2}|\d{2}:\d{2}/)
    expect(rows.map(r => r.slice(1))).toEqual([
      ['All chat messages', '12', '2', time],
      ['', '3', '0', time],
      ['Status of the server', '0', '0', 'never'],
    ])
    // a template names its paths
    expect(rows[1][0]).toContain('/chats/{chatId}')
    expect(rows[1][0]).toContain('2 paths')
  })

  it('mutes a zero and never, marks failures in the error color and right-aligns the numbers', async () => {
    const { wrapper } = await mountTable()

    expect(wrapper.findAll('th.num').map(th => th.text())).toEqual(['Messages', 'Failed', 'Last'])
    const failing = rowOf(wrapper, '/chat')
    expect(failing.children[2].classList.contains('num-muted')).toBe(false)
    expect(failing.children[3].classList.contains('num-failure')).toBe(true)
    const status = rowOf(wrapper, '/status')
    expect(status.children[2].classList.contains('num-muted')).toBe(true)
    expect(status.children[3].classList.contains('num-muted')).toBe(true)
    expect(status.children[3].classList.contains('num-failure')).toBe(false)
    expect(status.children[4].classList.contains('num-muted')).toBe(true)
  })

  it('links the channel and pins it', async () => {
    const { wrapper, router } = await mountTable()

    const row = rowOf(wrapper, '/chat')
    expect(row.querySelector('a')!.getAttribute('href')).toBe(router.resolve({ name: 'websocketChannel', params: { service: 'Chat', channel: '/chat' } }).href)
    expect(row.querySelector('[aria-label="Pin /chat"]')).not.toBeNull()
  })

  it('says so when the service has no channels, and offers no filter', async () => {
    const { wrapper } = await mountTable({ service: service([]) })

    expect(wrapper.get('h3').text()).toBe('No channels')
    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.find('input[type="search"]').exists()).toBe(false)
  })

  // the API leaves an empty list out of the JSON
  it('says so when the API leaves out the channels', async () => {
    const { wrapper } = await mountTable({ service: { name: 'Chat' } as WebsocketService })

    expect(wrapper.get('h3').text()).toBe('No channels')
    expect(wrapper.find('table').exists()).toBe(false)
  })

  describe('text filter', () => {
    it('is in the toolbar of the tag filter and keeps the channels with the text in path or summary, in any case', async () => {
      const { wrapper } = await mountTable()
      const filter = wrapper.get('input[type="search"]')
      expect(filter.attributes('aria-label')).toBe('Filter channels')
      expect(filter.element.parentElement!.querySelector('[aria-label="Group rows"]')).not.toBeNull()

      await filterBy(wrapper, 'STATUS')
      expect(names(wrapper)).toEqual(['/status'])

      await filterBy(wrapper, 'all chat')
      expect(names(wrapper)).toEqual(['/chat'])
    })

    it('says that nothing matches, and Clear filter brings the table back', async () => {
      const { wrapper } = await mountTable()

      await filterBy(wrapper, 'zzz')

      expect(wrapper.get('h3').text()).toBe('No match for "zzz"')
      expect(wrapper.find('table').exists()).toBe(false)

      await wrapper.findAll('button').find(b => b.text() === 'Clear filter')!.trigger('click')

      expect((wrapper.get('input[type="search"]').element as HTMLInputElement).value).toBe('')
      expect(bodyRows(wrapper)).toHaveLength(3)
    })
  })

  it('shows the headings of a table grouped by tag over all five columns', async () => {
    const subject = service([channel('/a', { tags: [{ name: 'chat' } as Tag] }), channel('/b')])
    const { wrapper } = await mountTable({ service: subject })

    await wrapper.findAll('[aria-label="Group rows"] button')[1].trigger('click')
    await flushPromises()

    const headings = wrapper.findAll('.tag-group-heading th')
    expect(headings.map(h => h.text())).toEqual(['chat', 'Untagged'])
    expect(headings.every(h => h.attributes('colspan') === '5')).toBe(true)
  })
})
