import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { selectedTab, tabNames, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/http-dashboard-api')
let HttpResponseBody: typeof import('./HttpResponseBody.vue').default
let HttpBody: typeof import('./HttpBody.vue').default

// the streamed responses of the mock dashboard API (e2e/mocks/http.ts)
const chatStream = 'ff000001-0000-4000-8000-000000000001'
const ndjsonStream = 'ff000002-0000-4000-8000-000000000002'
const cutOffStream = 'ff000003-0000-4000-8000-000000000003'

function mountStream(id: string) {
  const event = api.events.find(e => e.id === id)!
  const response = (event.data as { response: HttpEventResponse }).response
  const wrapper = mount(HttpResponseBody, {
    props: { contentType: response.headers['Content-Type'], response },
  })
  return { wrapper, response }
}

function headers(wrapper: ReturnType<typeof mount>) {
  return [...wrapper.get('table').element.querySelectorAll('thead th')].map(th => text(th))
}

describe('HttpResponseBody', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    HttpResponseBody = (await import('./HttpResponseBody.vue')).default
    HttpBody = (await import('./HttpBody.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the Events view first and Raw as second view', () => {
    const { wrapper } = mountStream(chatStream)

    expect(tabNames(wrapper)).toEqual(['Events', 'Raw'])
    expect(selectedTab(wrapper)).toEqual(['Events'])
  })

  it('lists an SSE stream with offset, event, id and one line of data', () => {
    const { wrapper } = mountStream(chatStream)

    expect(headers(wrapper)).toEqual(['#', 'Offset', 'Event', 'Id', 'Data'])
    expect(tableRows(wrapper.get('table').element)).toEqual([
      ['1', '+0 ms', 'chunk', '1', '{"content":"Hello"}'],
      ['2', '+102 ms', '', '', '{"content":" world"}'],
      ['3', '+205 ms', '', '', '[DONE]'],
    ])
  })

  it('has no Event and Id columns for a stream without SSE fields', () => {
    const { wrapper } = mountStream(ndjsonStream)

    expect(headers(wrapper)).toEqual(['#', 'Offset', 'Data'])
    expect(tableRows(wrapper.get('table').element)[1]).toEqual(['2', '+51 ms', '{"level":"warn","message":"slow"}'])
  })

  it('expands a row with pretty-printed JSON data and the retry of the event', async () => {
    const { wrapper } = mountStream(chatStream)

    await wrapper.findAll('tbody tr')[0].trigger('click')

    const detail = wrapper.get('tbody tr:nth-child(2)')
    expect(detail.get('pre').element.textContent).toBe(JSON.stringify({ content: 'Hello' }, null, 2))
    expect(detail.text()).toContain('Retry')
    expect(detail.text()).toContain('3000')
  })

  it('shows data that is not JSON as it is and no retry if it is not set', async () => {
    const { wrapper } = mountStream(chatStream)

    await wrapper.findAll('tbody tr')[2].trigger('click')

    const detail = wrapper.get('tbody tr:nth-child(4)')
    expect(detail.get('pre').element.textContent).toBe('[DONE]')
    expect(detail.text()).not.toContain('Retry')
  })

  it('collapses an expanded row with a second click', async () => {
    const { wrapper } = mountStream(chatStream)
    const row = wrapper.findAll('tbody tr')[0]

    await row.trigger('click')
    await row.trigger('click')

    expect(wrapper.findAll('pre')).toHaveLength(0)
  })

  it('shows the body as sent in the Raw view', async () => {
    const { wrapper, response } = mountStream(chatStream)

    await wrapper.findAll('[role="tab"]')[1].trigger('click')

    expect(selectedTab(wrapper)).toEqual(['Raw'])
    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.get('pre').element.textContent).toBe(response.body)
  })

  it('shows the hint below the table only when the stream was cut off', () => {
    const hint = 'Stream cut off at 1 MiB, later events are not logged'

    expect(mountStream(cutOffStream).wrapper.text()).toContain(hint)
    expect(mountStream(chatStream).wrapper.text()).not.toContain(hint)
  })

  it('looks like HttpBody for a response without events', () => {
    const props = { contentType: 'application/json', body: '{"id":42}', size: 9 }
    const response: HttpEventResponse = { statusCode: 200, headers: {}, body: props.body, size: props.size }

    const wrapper = mount(HttpResponseBody, { props: { contentType: props.contentType, response } })

    expect(wrapper.find('[role="tab"]').exists()).toBe(false)
    // scoped style ids differ between the two components
    const markup = (html: string) => html.replace(/ data-v-[0-9a-f]+=""/g, '')
    expect(markup(wrapper.html())).toBe(markup(mount(HttpBody, { props }).html()))
  })

  it('says so if no response was received', () => {
    const wrapper = mount(HttpResponseBody, { props: { contentType: '' } })

    expect(wrapper.text()).toBe('No response was received.')
    expect(wrapper.find('[role="tab"]').exists()).toBe(false)
  })
})
