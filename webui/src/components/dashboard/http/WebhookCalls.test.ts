import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, type Component } from 'vue'
import { loadHttpDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the dashboard tab in which the user is
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: ref(7) }) }))
// the detail panel of a selected row needs source view and ace for its Event Handlers
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))
// the response body is shown through SourceView, which pulls in ace
vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))

let api: typeof import('@/test-support/http-dashboard-api')
let WebhookCalls: typeof import('./WebhookCalls.vue').default

const rejected = 'ee000003-0000-4000-8000-000000000003'
const unreachable = 'ee000002-0000-4000-8000-000000000002'
const delivered = 'ee000001-0000-4000-8000-000000000001'

async function mountCalls(props: Record<string, unknown> = {}, query = '') {
  const { wrapper, router } = await api.mountAt(WebhookCalls, { serviceName: 'Swagger Petstore', ...props }, `/http/services/Swagger Petstore${query}`)
  const table = wrapper.get('table').element as HTMLTableElement
  const headers = [...table.querySelectorAll('thead th')].map(th => text(th))
  // what a call shows: the lines of its entry and the status. Time and duration are formatted by the browser locale.
  const rows = [...table.querySelectorAll('tbody tr')].map(row => ({
    id: row.getAttribute('data-event-id'),
    // the parts of the first line are boxes of a flex row, there is no space between them in the text
    first: [...row.querySelectorAll('.log-entry > *')].map(part => text(part)).join(' '),
    second: text(row.querySelector('.log-detail, .log-reason')),
    status: text(row.querySelector('.log-status')),
    duration: text(row.querySelector('.log-duration')),
  }))
  return { wrapper, router, table, headers, rows }
}

// The log in a layout that has a place for the panel at the right edge of the view
async function mountDocked(query: string) {
  const { defineComponent, h, provide } = await import('vue')
  const { panelSlotId, panelSlotKey } = await import('@/composables/panel-slot')
  const slot = document.createElement('div')
  slot.id = panelSlotId
  document.body.append(slot)
  const Layout = defineComponent({
    setup: () => { provide(panelSlotKey, `#${panelSlotId}`); return () => h(WebhookCalls, { serviceName: 'Swagger Petstore' }) },
  })
  const { wrapper } = await api.mountAt(Layout, {}, `/http/services/Swagger Petstore${query}`)
  return { wrapper, slot }
}

describe('WebhookCalls', () => {
  beforeEach(async () => {
    api = await loadHttpDashboard()
    // jsdom has no layout, stepping to a row scrolls it into view
    Element.prototype.scrollIntoView = vi.fn()
    WebhookCalls = (await import('./WebhookCalls.vue')).default
  })

  afterEach(() => {
    document.getElementById('dashboard-panel-slot')?.remove()
    resetDashboard()
  })

  it('lies flat on the background, with a heading that names the table where the view has more than the calls', async () => {
    const { wrapper, table } = await mountCalls()

    expect(wrapper.find('.card').exists()).toBe(false)
    const heading = wrapper.get('h2')
    expect(heading.text()).toBe('Recent Webhook Calls')
    expect(heading.classes()).toContain('log-heading')
    expect(table.getAttribute('aria-labelledby')).toBe(heading.attributes('id'))
  })

  it('says there is no call yet instead of showing an empty table', async () => {
    const { wrapper } = await api.mountAt(WebhookCalls, { serviceName: 'Books API' }, '/http/services/Books API')

    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.get('.state-message').text()).toContain('No calls yet')
  })

  it('shows the details of a selected call in the panel slot of the layout, not in the list', async () => {
    const { wrapper, slot } = await mountDocked(`?request=${unreachable}`)

    expect(slot.querySelector('[aria-label="Request details"]')).not.toBeNull()
    expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(false)
  })

  it('leads back to the webhooks where the panel covers the view', async () => {
    const { slot } = await mountDocked(`?request=${unreachable}`)

    expect(text(slot.querySelector('.log-detail-back')!)).toBe('Webhooks')
  })

  it('lists the webhook calls of an API, newest first, and no incoming requests', async () => {
    const { headers, rows } = await mountCalls()

    expect(headers).toEqual(['Time', 'Call', 'Status', 'Duration'])
    expect(rows.map(row => [row.id, row.first, row.status])).toEqual([
      [rejected, 'PUT petUpdated', '500'],
      [unreachable, 'POST newPet', 'failed'],
      [delivered, 'POST newPet', '200'],
    ])
    expect(rows.find(row => row.id === delivered)!.duration).toBe('27 ms')
  })

  it('shows the webhook and its method in the first line and the URL of the call in the second', async () => {
    const { table, rows } = await mountCalls()

    expect(rows.find(row => row.id === delivered)!.second).toBe('http://127.0.0.1:18081/pets?source=mokapi')
    const first = table.querySelector(`tr[data-event-id="${delivered}"] .log-entry`)!
    expect(first.querySelector('.badge')!.className).toContain('post')
    expect(text(first.querySelector('.log-name'))).toBe('newPet')
  })

  it('shows why a call failed in the second line instead of its URL, with the status in the status column', async () => {
    const { table, rows } = await mountCalls()

    expect(rows.find(row => row.id === unreachable)!.second).toContain('connection refused')
    expect(rows.find(row => row.id === rejected)!.second).toBe('response status code 500 is not defined in the webhook petUpdated')
    expect(table.querySelector(`tr[data-event-id="${unreachable}"] .log-status`)!.classList).toContain('error')
    expect(table.querySelector(`tr[data-event-id="${delivered}"] .log-status`)!.classList).not.toContain('error')
  })

  it('shows the calls of one webhook operation only', async () => {
    const { rows } = await mountCalls({ webhook: 'newPet', method: 'post' })

    expect(rows.map(row => row.id)).toEqual([unreachable, delivered])
  })

  it('links a row to the full view of the call', async () => {
    const { table, router } = await mountCalls()

    const link = [...table.querySelectorAll('a')].find(a => a.getAttribute('href')!.endsWith(unreachable))
    expect(link?.getAttribute('href')).toBe(router.resolve({ name: 'httpRequest', params: { id: unreachable } }).href)
  })

  it('opens the details of a selected call, also one without response', async () => {
    const { wrapper } = await mountCalls({}, `?request=${unreachable}`)

    const panel = wrapper.get('[aria-label="Request details"]')
    expect(panel.text()).toContain('connection refused')
    expect(panel.text()).toContain('No response was received.')
  })

  const box = (wrapper: Awaited<ReturnType<typeof mountCalls>>['wrapper']) => {
    const why = wrapper.get('[aria-label="Request details"] .problem-why')
    return [why.get('strong').text(), why.get('p').text()]
  }

  it('shows why a call was not delivered first in the panel', async () => {
    const { wrapper } = await mountCalls({}, `?request=${unreachable}`)

    expect(box(wrapper)).toEqual(['Not delivered', expect.stringContaining('connection refused')])
  })

  it('shows why a response does not match the specification', async () => {
    const { wrapper } = await mountCalls({}, '?request=ee000003-0000-4000-8000-000000000003')

    expect(box(wrapper)).toEqual(['500 Internal Server Error', 'response status code 500 is not defined in the webhook petUpdated'])
  })

  it('steps through the calls with Newer and Older of the panel', async () => {
    const { wrapper, router } = await mountCalls({}, `?request=${unreachable}`)
    const button = wrapper.findAll('[aria-label="Request details"] button').find(b => b.text() === 'Older')!

    await button.trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBe('ee000001-0000-4000-8000-000000000001'))
  })

  it('keeps the picked tab after the panel was closed', async () => {
    const { wrapper } = await mountCalls({}, `?request=${unreachable}`)
    await wrapper.findAll('[role="tab"]').find(t => t.text() === 'Headers')!.trigger('click')

    await wrapper.get('[aria-label="Request details"] .btn-close').trigger('click')
    await vi.waitFor(() => expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(false))
    await wrapper.get('table tbody tr').trigger('click')

    await vi.waitFor(() => expect(wrapper.find('[role="tab"][aria-selected="true"]').text()).toBe('Headers'))
  })
})

// The calls in the frame of a service (see `LogRole`): on the left, where the tab Webhooks shows them after a click on a call, they own the
// selection. On the right, beside the list or in the view of a webhook, they only open a call.
describe('WebhookCalls in the frame of a service', () => {
  let Role: Component
  // the right side of the service, where the panel of the log on the left is shown
  let place: HTMLElement

  beforeEach(async () => {
    place = document.createElement('div')
    place.id = 'detail-panel-slot'
    document.body.append(place)
    api = await loadHttpDashboard()
    Element.prototype.scrollIntoView = vi.fn()
    WebhookCalls = (await import('./WebhookCalls.vue')).default
    const { provideLogRole } = await import('@/composables/log-role')
    Role = defineComponent({
      props: { role: String, webhook: String, method: String },
      setup(props) {
        provideLogRole(props.role as 'owner' | 'opener')
        return () => h(WebhookCalls, { serviceName: 'Swagger Petstore', webhook: props.webhook, method: props.method })
      },
    })
  })

  afterEach(() => {
    resetDashboard()
    place.remove()
  })

  async function mountAs(role: 'owner' | 'opener', props: Record<string, unknown>, location = '/http/services/Swagger Petstore#tab-webhooks') {
    return api.mountAt(Role, { role, ...props }, location)
  }

  it('shows the webhook and its method that filter the calls on the left as a chip', async () => {
    const { wrapper } = await mountAs('owner', { webhook: 'newPet', method: 'post' })

    expect(wrapper.get('.entry-chip').text()).toBe('Webhook: POST newPet')
  })

  it('shows no chip for the calls of all webhooks, nor for the calls in the view of a webhook', async () => {
    expect((await mountAs('owner', {})).wrapper.find('.entry-chip').exists()).toBe(false)
    expect((await mountAs('opener', { webhook: 'newPet', method: 'post' })).wrapper.find('.entry-chip').exists()).toBe(false)
  })

  it('names the log on the left differently from the one on the right, so that each is found by its name', async () => {
    const owner = (await mountAs('owner', {})).wrapper
    const opener = (await mountAs('opener', {})).wrapper

    expect(owner.get('h2').text()).toBe('Webhook Calls')
    expect(owner.get('h2').classes()).toContain('visually-hidden')
    expect(opener.get('h2').text()).toBe('Recent Webhook Calls')
    expect(opener.get('h2').classes()).toContain('log-heading')
  })

  it('has no icon that opens the calls as a tab', async () => {
    const { wrapper } = await mountAs('owner', {})

    expect(wrapper.find('a[aria-label="Open as tab"]').exists()).toBe(false)
  })

  it('removes the chip, the calls of all webhooks stay with the same call', async () => {
    const { wrapper, router } = await mountAs('owner', { webhook: 'newPet', method: 'post' }, `/http/services/Swagger Petstore/webhooks/newPet/post?request=${delivered}`)

    await wrapper.get('.entry-chip button').trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe(`/http/services/Swagger%20Petstore?request=${delivered}#tab-webhooks`))
  })

  it('opens the call in the frame without a panel of its own when a row on the right is clicked', async () => {
    const { wrapper, router } = await mountAs('opener', {})

    await wrapper.get('tbody tr').trigger('click')

    await vi.waitFor(() => expect(router.currentRoute.value.query.request).toBe(rejected))
    expect(wrapper.find('[aria-label="Request details"]').exists()).toBe(false)
    expect(wrapper.find('[aria-selected="true"]').exists()).toBe(false)
  })

  describe('the panel of the calls on the left', () => {
    const back = () => vi.waitFor(() => {
      const button = place.querySelector('.log-detail-back')
      expect(button).not.toBeNull()
      return button!
    })

    it('leads back to the webhook of the chip, whatever the room is', async () => {
      await mountAs('owner', { webhook: 'newPet', method: 'post' }, `/http/services/Swagger Petstore/webhooks/newPet/post?request=${delivered}`)

      const button = await back()

      expect(text(button)).toBe('newPet')
      expect(button.classList).not.toContain('narrow-only')
    })

    it('leads back to the list of the webhooks without a chip, also where there is room for both sides', async () => {
      await mountAs('owner', {}, `/http/services/Swagger Petstore?request=${delivered}#tab-webhooks`)

      const button = await back()

      expect(text(button)).toBe('Webhooks')
      expect(button.classList).not.toContain('narrow-only')
    })

    it('shows the selected call as marked row, with Newer and Older', async () => {
      const { wrapper, router } = await mountAs('owner', {}, `/http/services/Swagger Petstore?request=${unreachable}#tab-webhooks`)

      expect(wrapper.get('tr[aria-selected="true"]').attributes('data-event-id')).toBe(unreachable)
      await back()
      expect(place.querySelectorAll('[aria-label="Request details"] button[aria-disabled]')).toHaveLength(0)

      const older = [...place.querySelectorAll('[aria-label="Request details"] button')].find(b => text(b) === 'Older') as HTMLElement
      older.click()

      await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe(`/http/services/Swagger%20Petstore?request=${delivered}#tab-webhooks`))
      await vi.waitFor(() => expect(wrapper.get('tr[aria-selected="true"]').attributes('data-event-id')).toBe(delivered))
    })
  })
})
