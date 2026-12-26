import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadLdapDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of a selected row needs source view and ace for its Event Handlers
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/ldap-dashboard-api')
let Requests: typeof import('./Requests.vue').default

const newId = (n: number) => `b1c1a001-0000-4000-8000-00000000000${n}`
const search = 'a1289b9b-aff7-4c53-92a0-808c7ce7d907'
const remove = '23636b50-e19b-4acc-afc0-f5918a7d2e64'
const addFailed = newId(5)
const service = { name: 'LDAP Testserver' } as LdapService

// The request log of one service or of all services.
async function mountRequests(place: 'service' | 'all' = 'service', query = '') {
  const props = place === 'service' ? { service } : {}
  const path = place === 'service' ? `/ldap/log/${encodeURIComponent(service.name)}` : '/ldap/log'
  const { wrapper: requests, router } = await api.mountAt(Requests, props, `${path}${query}`)

  const rows = () => [...requests.element.querySelectorAll('tbody tr')]
  const row = (id: string) => single(rows().filter(r => r.getAttribute('data-event-id') === id), id)
  const headers = () => [...requests.element.querySelectorAll('thead th')].map(th => text(th))
  const status = (id: string) => row(id).querySelector('td.log-status')!
  const line = (id: string, part: 'entry' | 'detail' | 'reason') => text(row(id).querySelector(`.log-${part}`))
  const state = () => text(requests.element.querySelector('.state-message h3'))
  return { requests, router, rows, row, headers, status, line, state }
}

// The first search of the mock with `changes`, the only request of the log.
function onlySearch(changes: { failure?: EventFailure, request?: Record<string, unknown> }) {
  const event = api.searches.find(e => e.id === search)!
  const data = event.data as LdapEventData
  api.stubDashboardFetch([{ ...event, failure: changes.failure, data: { ...data, request: { ...data.request, ...changes.request } } } as typeof event])
}

describe('Requests', () => {
  beforeEach(async () => {
    api = await loadLdapDashboard()
    Requests = (await import('./Requests.vue')).default
  })

  afterEach(resetDashboard)

  it.each([
    ['all', ['Time', 'Request', 'Service', 'Status', 'Duration']],
    ['service', ['Time', 'Request', 'Status', 'Duration']],
  ] as const)('the log of %s has the columns %s', async (place, columns) => {
    const { headers } = await mountRequests(place)

    expect(headers()).toEqual(columns)
  })

  it.each([
    ['Search', search, 'dc=mokapi,dc=io', '(objectClass=user)', 'Success'],
    ['Modify', 'fbe9ade9-2adc-451b-a86b-a900c06c0058', 'cn=turangal,cn=users,dc=mokapi,dc=io', 'add foo', 'Success'],
    ['Add', '762b4a9e-7f26-4314-8ffd-7ae1922ab330', 'cn=alice,cn=users,dc=mokapi,dc=io', '', 'Success'],
    ['Delete', remove, 'cn=turangal,cn=users,dc=mokapi,dc=io', '', 'NoSuchObject'],
    ['ModifyDN', '2fa8df80-9b15-427b-9c6d-0503aec06ed3', 'cn=turangal,cn=users,dc=mokapi,dc=io', 'cn=foo', 'Success'],
    ['Compare', '34cbe69d-948c-43e3-aa19-df83c09116c4', 'cn=turangal,cn=users,dc=mokapi,dc=io', 'foo == bar', 'CompareTrue'],
    ['Bind', newId(1), 'cn=admin,dc=mokapi,dc=io', '', 'Success'],
    ['Unbind', newId(2), '', '', '-'],
  ])('shows operation and DN of a %s, the criteria below and the status', async (operation, id, dn, criteria, expected) => {
    const { row, line, status, router } = await mountRequests()

    const link = row(id).querySelector('a.log-entry')!
    expect(text(link.querySelector('.badge'))).toBe(operation)
    expect(text(link.querySelector('.log-name')) ?? '').toBe(dn)
    expect(link.getAttribute('href')).toBe(router.resolve({ name: 'ldapRequest', params: { id } }).href)
    expect(line(id, 'detail')).toBe(criteria)
    expect(text(status(id))).toBe(expected)
  })

  it('shows the criteria as text, not as HTML', async () => {
    onlySearch({ request: { filter: '(cn=<b>a</b>)' } })

    const { line, row } = await mountRequests()

    expect(line(search, 'detail')).toBe('(cn=<b>a</b>)')
    expect(row(search).querySelector('.log-detail b')).toBeNull()
  })

  it('shows the reason of a failed request and its status in the error color', async () => {
    const { line, status, row } = await mountRequests()

    expect(line(addFailed, 'reason')).toBe('add operation failed: entry already exists: cn=bob,cn=users,dc=mokapi,dc=io')
    expect(row(addFailed).querySelector('.log-detail')).toBeNull()
    expect(status(addFailed).classList).toContain('error')
  })

  // e.g. a script that answers with NoSuchObject on purpose
  it('takes a status without failure for no failure, also for Only failed', async () => {
    const { requests, rows, row, status } = await mountRequests()

    expect(row(remove).querySelector('.log-reason')).toBeNull()
    expect(status(remove).classList).not.toContain('error')

    await requests.get('button.only-failed').trigger('click')
    await flushPromises()

    expect(rows().map(r => r.getAttribute('data-event-id'))).toEqual([addFailed])
  })

  it('names a script error, the status stays Success without a color', async () => {
    onlySearch({ failure: { status: 'Script error', reason: 'groups is not defined' } })

    const { line, status } = await mountRequests()

    expect(line(search, 'reason')).toBe('Script error: groups is not defined')
    expect(text(status(search))).toBe('Success')
    expect(status(search).classList).not.toContain('error')
  })

  it('says what fills a log without requests', async () => {
    api.stubDashboardFetch([])

    const { requests, state } = await mountRequests()

    expect(state()).toBe('No requests yet')
    expect(text(requests.element)).toContain('A request shows up here as soon as a client binds or searches.')
  })

  it('shows the not found state in the panel for a request that is gone', async () => {
    const { requests, rows } = await mountRequests('service', '?request=00000000-0000-4000-8000-000000000000')

    const panelText = text(requests.get('[aria-label="Request details"]').element)
    expect(panelText).toContain('LDAP request not found')
    expect(panelText).toContain('Event store size')
    expect(panelText).not.toContain('Full details')
    expect(rows()).toHaveLength(12)
  })
})

// The request log in the frame of a service (see `LogRole`): on the left of the tab Requests it owns the selection and its panel is on
// the right. LDAP has no entry that filters the log, so there is no chip.
describe('Requests in the frame of a service', () => {
  let place: HTMLElement

  beforeEach(async () => {
    // the right side of the service, where the panel of the log on the left is shown
    place = document.createElement('div')
    place.id = 'detail-panel-slot'
    document.body.append(place)
    api = await loadLdapDashboard()
    Element.prototype.scrollIntoView = vi.fn()
    Requests = (await import('./Requests.vue')).default
  })

  afterEach(() => {
    resetDashboard()
    place.remove()
  })

  async function mountAs(role: 'owner' | undefined, query = '') {
    const { withLogRole } = await import('@/test-support/log-role-host')
    return api.mountAt(withLogRole(Requests, role), { service }, `/ldap/log/${encodeURIComponent(service.name)}${query}`)
  }

  it('has Open as tab as an icon on the left only', async () => {
    const owner = (await mountAs('owner')).wrapper
    const outside = (await mountAs(undefined)).wrapper

    expect(owner.get('a[aria-label="Open as tab"]').attributes('href')).toBe('/ldap/log/LDAP%20Testserver')
    expect(outside.find('a[aria-label="Open as tab"]').exists()).toBe(false)
  })

  it('shows no chip', async () => {
    expect((await mountAs('owner')).wrapper.find('.entry-chip').exists()).toBe(false)
  })

  it('leads back from the panel to the log where there is room for one side only', async () => {
    await mountAs('owner', `?request=${search}`)

    const button = await vi.waitFor(() => place.querySelector('.log-detail-back')!)

    expect(text(button)).toBe('Requests')
    expect(button.classList).toContain('narrow-only')
  })

  it('leads back from the panel of a log outside of the frame in every width', async () => {
    const { wrapper } = await mountAs(undefined, `?request=${search}`)

    const button = await vi.waitFor(() => wrapper.get('.log-detail-back'))

    expect(button.classes()).not.toContain('narrow-only')
  })
})
