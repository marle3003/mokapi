import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { selectedTab, tabNames, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/http-dashboard-api')
let HttpResponseBody: typeof import('./HttpResponseBody.vue').default
let HttpBody: typeof import('./HttpBody.vue').default

// the streamed responses of the mock dashboard API (e2e/mocks/http.ts)
const chatStream = 'ff000001-0000-4000-8000-000000000001'
const ndjsonStream = 'ff000002-0000-4000-8000-000000000002'
// 1200 messages sent, the newest 30 are kept
const evictedStream = 'ff000003-0000-4000-8000-000000000003'

async function mountStream(id: string) {
  const event = api.events.find(e => e.id === id)!
  const response = (event.data as { response: HttpEventResponse }).response
  const { wrapper } = await api.mountAt(
    HttpResponseBody,
    { requestId: id, contentType: response.headers['Content-Type'], response },
    `/http/requests/${id}`,
  )
  return { wrapper, response }
}

function headers(wrapper: ReturnType<typeof mount>) {
  return [...wrapper.get('table').element.querySelectorAll('thead th')].map(th => text(th))
}

function rows(wrapper: ReturnType<typeof mount>) {
  return tableRows(wrapper.get('table').element)
}

describe('HttpResponseBody', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    HttpResponseBody = (await import('./HttpResponseBody.vue')).default
    HttpBody = (await import('./HttpBody.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the Events view first and Raw as second view', async () => {
    const { wrapper } = await mountStream(chatStream)

    expect(tabNames(wrapper)).toEqual(['Events', 'Raw'])
    expect(selectedTab(wrapper)).toEqual(['Events'])
  })

  it('lists the messages of an SSE stream newest first with number, offset, event, id and one line of data', async () => {
    const { wrapper } = await mountStream(chatStream)

    expect(headers(wrapper)).toEqual(['#', 'Offset', 'Event', 'Id', 'Data'])
    expect(rows(wrapper)).toEqual([
      ['3', '+205 ms', '', '', '[DONE]'],
      ['2', '+102 ms', '', '', '{"content":" world"}'],
      ['1', '+0 ms', 'chunk', '1', '{"content":"Hello"}'],
    ])
  })

  it('has no Event and Id columns for a stream that is not SSE', async () => {
    const { wrapper } = await mountStream(ndjsonStream)

    expect(headers(wrapper)).toEqual(['#', 'Offset', 'Data'])
    expect(rows(wrapper)[0]).toEqual(['2', '+51 ms', '{"level":"warn","message":"slow"}'])
  })

  it('decides on the Event and Id columns by the content type, not by the messages of the page', async () => {
    const { wrapper } = await mountStream(evictedStream)

    expect(headers(wrapper)).toEqual(['#', 'Offset', 'Event', 'Id', 'Data'])
  })

  it('shows the number of a message as stored, so gaps of evicted messages stay visible', async () => {
    const { wrapper } = await mountStream(evictedStream)

    const numbers = rows(wrapper).map(r => r[0])
    expect(numbers).toHaveLength(25)
    expect(numbers[0]).toBe('1200')
    expect(numbers[24]).toBe('1176')
  })

  it('pages the messages and counts them as events', async () => {
    const { wrapper } = await mountStream(evictedStream)

    expect(text(wrapper.get('.small.text-muted').element)).toBe('Showing 25 of 30 events')
  })

  it('says how many of the oldest messages are no longer kept', async () => {
    const { wrapper } = await mountStream(evictedStream)

    expect(wrapper.text()).toContain('1200 events sent, the oldest 1170 are no longer kept')
  })

  it('has no eviction line while every message is kept', async () => {
    const { wrapper } = await mountStream(chatStream)

    expect(wrapper.text()).not.toContain('no longer kept')
  })

  it('marks a message that was cut at 1 MiB', async () => {
    const { wrapper } = await mountStream(evictedStream)

    const marked = wrapper.findAll('tbody tr').filter(tr => tr.text().includes('truncated'))
    expect(marked).toHaveLength(1)
    expect(text(marked[0].element.querySelector('td'))).toBe('1185')
  })

  it('expands a row with pretty-printed JSON data and the retry of the event', async () => {
    const { wrapper } = await mountStream(chatStream)

    await wrapper.findAll('tbody tr')[2].trigger('click')

    const detail = wrapper.get('tbody tr:nth-child(4)')
    expect(detail.get('pre').element.textContent).toBe(JSON.stringify({ content: 'Hello' }, null, 2))
    expect(detail.text()).toContain('Retry')
    expect(detail.text()).toContain('3000')
  })

  it('shows data that is not JSON as it is and no retry if it is not set', async () => {
    const { wrapper } = await mountStream(chatStream)

    await wrapper.findAll('tbody tr')[0].trigger('click')

    const detail = wrapper.get('tbody tr:nth-child(2)')
    expect(detail.get('pre').element.textContent).toBe('[DONE]')
    expect(detail.text()).not.toContain('Retry')
  })

  it('collapses an expanded row with a second click', async () => {
    const { wrapper } = await mountStream(chatStream)
    const row = wrapper.findAll('tbody tr')[0]

    await row.trigger('click')
    await row.trigger('click')

    expect(wrapper.findAll('pre')).toHaveLength(0)
  })

  it('shows the body as sent in the Raw view', async () => {
    const { wrapper, response } = await mountStream(chatStream)

    await wrapper.findAll('[role="tab"]')[1].trigger('click')

    expect(selectedTab(wrapper)).toEqual(['Raw'])
    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.get('pre').element.textContent).toBe(response.body)
  })

  describe('order of the Events view', () => {
    const select = (wrapper: ReturnType<typeof mount>) => wrapper.get('select[aria-label="Order"]')
    const numbers = (wrapper: ReturnType<typeof mount>) => rows(wrapper).map(r => r[0])
    const eventRequests = () => vi.mocked(fetch).mock.calls.map(([url]) => String(url)).filter(url => url.startsWith('/api/events?'))

    async function chooseOrder(wrapper: ReturnType<typeof mount>, order: 'newest' | 'oldest') {
      await select(wrapper).setValue(order)
      await flushPromises()
    }

    it('offers Newest first and Oldest first, newest first by default', async () => {
      const { wrapper } = await mountStream(evictedStream)

      expect(select(wrapper).findAll('option').map(o => o.text())).toEqual(['Newest first', 'Oldest first'])
      expect((select(wrapper).element as HTMLSelectElement).selectedOptions[0].text).toBe('Newest first')
    })

    it('lists the oldest kept message first with Oldest first and keeps the eviction line, page 2 continues forward, the choice stays for the next view', async () => {
      const { wrapper } = await mountStream(evictedStream)
      expect(select(wrapper).element).toHaveProperty('value', 'newest')

      await chooseOrder(wrapper, 'oldest')

      const shown = numbers(wrapper)
      expect(shown).toHaveLength(25)
      expect(shown[0]).toBe('1171')
      expect(shown[24]).toBe('1195')
      expect(wrapper.text()).toContain('1200 events sent, the oldest 1170 are no longer kept')

      await wrapper.get('a[aria-label="Next"]').trigger('click')
      await flushPromises()

      expect(numbers(wrapper)).toEqual(['1196', '1197', '1198', '1199', '1200'])

      // the next view of a stream, the test does not write the storage
      const { wrapper: next } = await mountStream(evictedStream)

      expect(select(next).element).toHaveProperty('value', 'oldest')
      expect((select(next).element as HTMLSelectElement).selectedOptions[0].text).toBe('Oldest first')
      expect(numbers(next)[0]).toBe('1171')
    })

    it('goes back to page 1 with one request when the order changes on page 2', async () => {
      const { wrapper } = await mountStream(evictedStream)
      await wrapper.findAll('.page-link').find(a => a.text() === '2')!.trigger('click')
      await flushPromises()
      expect(numbers(wrapper)).toEqual(['1175', '1174', '1173', '1172', '1171'])
      const before = eventRequests().length

      await chooseOrder(wrapper, 'oldest')

      const sent = eventRequests().slice(before)
      expect(sent).toHaveLength(1)
      expect(sent[0]).toContain('page=1')
      expect(sent[0]).toContain('order=oldest')
      expect(numbers(wrapper)[0]).toBe('1171')
    })

    it('uses the stored order when it opens', async () => {
      localStorage.setItem('dashboard-stream-events-order', JSON.stringify('oldest'))

      const { wrapper } = await mountStream(evictedStream)

      expect((select(wrapper).element as HTMLSelectElement).selectedOptions[0].text).toBe('Oldest first')
      expect(numbers(wrapper)[0]).toBe('1171')
    })
  })

  it('looks like HttpBody for a response that is not a stream', () => {
    const props = { contentType: 'application/json', body: '{"id":42}', size: 9 }
    const response: HttpEventResponse = { statusCode: 200, headers: {}, body: props.body, size: props.size }

    const wrapper = mount(HttpResponseBody, { props: { requestId: 'x', contentType: props.contentType, response } })

    expect(wrapper.find('[role="tab"]').exists()).toBe(false)
    // scoped style ids differ between the two components
    const markup = (html: string) => html.replace(/ data-v-[0-9a-f]+=""/g, '')
    expect(markup(wrapper.html())).toBe(markup(mount(HttpBody, { props }).html()))
  })

  it('says so if no response was received', () => {
    const wrapper = mount(HttpResponseBody, { props: { requestId: 'x', contentType: '' } })

    expect(wrapper.text()).toBe('No response was received.')
    expect(wrapper.find('[role="tab"]').exists()).toBe(false)
  })
})
