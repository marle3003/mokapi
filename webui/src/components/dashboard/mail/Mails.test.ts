import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { formatDateTime } from '../../../../e2e/tests/helpers/format'
import { loadMailDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { single, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the detail panel of a selected row needs source view and ace for its Event Handlers
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/mail-dashboard-api')
let Mails: typeof import('./Mails.vue').default

const newId = (n: number) => `a1000000-0000-4000-8000-${String(n).padStart(12, '0')}`
const testMail = {
  event: '273cd167-f5a5-4da1-969e-d44213686491', messageId: '20230223-084925.763-4196@mokapi.io',
  time: '2023-02-23T08:49:25.482366+01:00',
}
const rejectedSender = { event: newId(1), error: 'Sender spammer@foo.bar is not allowed' }
const ruleRejected = { event: newId(2), error: 'Mail rejected by rule spam' }
const service = { name: 'Mail Testserver' } as MailService

// The mail log of one service or of all services.
async function mountMails(place: 'service' | 'all' = 'service', query = '') {
  const props = place === 'service' ? { service } : {}
  const { wrapper: mails, router } = await api.mountAt(Mails, props, `/mails${query}`)

  const rows = () => [...mails.element.querySelectorAll('tbody tr')]
  const row = (id: string) => single(rows().filter(r => r.getAttribute('data-event-id') === id), id)
  const headers = () => [...mails.element.querySelectorAll('thead th')].map(th => text(th))
  const cell = (id: string, column: 'time' | 'service' | 'status' | 'duration') => row(id).querySelector(`td.log-${column}`)!
  const line = (id: string, part: 'entry' | 'detail' | 'reason') => text(row(id).querySelector(`.log-${part}`))
  const state = () => text(mails.element.querySelector('.state-message h3'))
  return { mails, router, rows, row, headers, cell, line, state }
}

// The event of the test mail with `changes`, the only one of the log.
function onlyTestMail(changes: { failure?: EventFailure, data?: Partial<SmtpEventData> }) {
  const event = api.mailEvents.find(e => e.id === testMail.event)!
  api.stubDashboardFetch([{ ...event, ...changes, data: { ...event.data, ...changes.data } }])
}

describe('Mails', () => {
  beforeEach(async () => {
    api = await loadMailDashboard()
    Mails = (await import('./Mails.vue')).default
  })

  afterEach(resetDashboard)

  it.each([
    ['all', ['Time', 'Mail', 'Service', 'Status', 'Duration']],
    ['service', ['Time', 'Mail', 'Status', 'Duration']],
  ] as const)('the log of %s has the columns %s', async (place, columns) => {
    const { headers } = await mountMails(place)

    expect(headers()).toEqual(columns)
  })

  it('shows the subject, from and to below it, status, time and duration of an accepted mail', async () => {
    const { line, cell, router, row } = await mountMails('all')

    expect(line(testMail.event, 'entry')).toBe('A test mail')
    expect(line(testMail.event, 'detail')).toBe('alice@mokapi.io → bob@mokapi.io')
    expect(text(cell(testMail.event, 'service'))).toBe('Mail Testserver')
    expect(text(cell(testMail.event, 'status'))).toBe('Accepted')
    expect(cell(testMail.event, 'status').classList).not.toContain('error')
    expect(text(cell(testMail.event, 'duration'))).toBe('30.0 s')
    expect(cell(testMail.event, 'time').getAttribute('title')).toBe(formatDateTime(testMail.time))
    expect(row(testMail.event).querySelector('a')!.getAttribute('href')).toBe(
      router.resolve({ name: 'smtpMail', params: { id: testMail.messageId } }).href)
  })

  it('shows the reason of a rejected mail below "no subject", and the status in the error color', async () => {
    const { line, cell, row } = await mountMails()

    expect(line(rejectedSender.event, 'entry')).toBe('no subject')
    expect(row(rejectedSender.event).querySelector('.log-entry .log-none')).not.toBeNull()
    expect(line(rejectedSender.event, 'reason')).toBe(rejectedSender.error)
    expect(row(rejectedSender.event).querySelector('.log-detail')).toBeNull()
    expect(text(cell(rejectedSender.event, 'status'))).toBe('Rejected')
    expect(cell(rejectedSender.event, 'status').classList).toContain('error')
    expect(row(rejectedSender.event).querySelector('.badge')).toBeNull()
  })

  it('leaves the second line empty for a mail without addresses', async () => {
    onlyTestMail({ data: { from: '', to: [], subject: '' } })

    const { line } = await mountMails()

    expect(line(testMail.event, 'entry')).toBe('no subject')
    expect(line(testMail.event, 'detail')).toBe('')
  })

  it('names a script error, the status stays Accepted without a color', async () => {
    onlyTestMail({ failure: { status: 'Script error', reason: 'mailbox archive is full' } })

    const { line, cell } = await mountMails()

    expect(line(testMail.event, 'reason')).toBe('Script error: mailbox archive is full')
    expect(text(cell(testMail.event, 'status'))).toBe('Accepted')
    expect(cell(testMail.event, 'status').classList).not.toContain('error')
  })

  // a button can be focused and pressed, a rejected mail has no full view to link to
  it('opens a rejected mail with its button, an accepted one has a link', async () => {
    const { mails, row, router } = await mountMails()

    expect(row(rejectedSender.event).querySelectorAll('a')).toHaveLength(0)
    const button = row(rejectedSender.event).querySelector('button.log-entry')!
    expect(row(testMail.event).querySelectorAll('a, button')).toHaveLength(1)

    button.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(router.currentRoute.value.query.message).toBe(rejectedSender.event)
    expect(mails.find('[aria-label="Mail details"]').exists()).toBe(true)
  })

  it('leaves the rejected mails with Only failed', async () => {
    const { mails, rows } = await mountMails()
    const onlyFailed = mails.get('button.only-failed')
    expect(text(onlyFailed.element)).toBe('Only failed 2')

    await onlyFailed.trigger('click')
    await flushPromises()

    expect(rows().map(r => r.getAttribute('data-event-id'))).toEqual([rejectedSender.event, ruleRejected.event])
  })

  it('says what fills a log without mails', async () => {
    api.stubDashboardFetch([])

    const { mails, state } = await mountMails()

    expect(state()).toBe('No mails yet')
    expect(text(mails.element)).toContain('A mail shows up here as soon as a client sends it over SMTP.')
  })

  it('shows the not found state in the panel for a mail event that is gone', async () => {
    const { mails, rows } = await mountMails('service', '?message=00000000-0000-4000-8000-000000000000')

    const panelText = text(mails.get('[aria-label="Mail details"]').element)
    expect(panelText).toContain('Mail not found')
    expect(panelText).toContain('Event store size')
    expect(panelText).not.toContain('Full details')
    expect(rows()).toHaveLength(7)
  })
})

// The mail log in the frame of a service (see `LogRole`): on the left of the tab Mails it owns the selection and its panel is on the
// right. A mail has no entry that filters the log, so there is no chip.
describe('Mails in the frame of a service', () => {
  let place: HTMLElement

  beforeEach(async () => {
    // the right side of the service, where the panel of the log on the left is shown
    place = document.createElement('div')
    place.id = 'detail-panel-slot'
    document.body.append(place)
    api = await loadMailDashboard()
    Element.prototype.scrollIntoView = vi.fn()
    Mails = (await import('./Mails.vue')).default
  })

  afterEach(() => {
    resetDashboard()
    place.remove()
  })

  async function mountAs(role: 'owner' | undefined, query = '') {
    const { withLogRole } = await import('@/test-support/log-role-host')
    return api.mountAt(withLogRole(Mails, role), { service }, `/mails${query}`)
  }

  it('has Open as tab as an icon on the left only', async () => {
    const owner = (await mountAs('owner')).wrapper
    const outside = (await mountAs(undefined)).wrapper

    expect(owner.get('a[aria-label="Open as tab"]').attributes('href')).toBe('/mail/log/Mail%20Testserver')
    expect(outside.find('a[aria-label="Open as tab"]').exists()).toBe(false)
  })

  it('shows no chip', async () => {
    expect((await mountAs('owner')).wrapper.find('.entry-chip').exists()).toBe(false)
  })

  it('leads back from the panel to the log where there is room for one side only', async () => {
    await mountAs('owner', `?message=${testMail.event}`)

    const button = await vi.waitFor(() => place.querySelector('.log-detail-back')!)

    expect(text(button)).toBe('Mails')
    expect(button.classList).toContain('narrow-only')
  })

  it('leads back from the panel of a log outside of the frame in every width', async () => {
    const { wrapper } = await mountAs(undefined, `?message=${testMail.event}`)

    const button = await vi.waitFor(() => wrapper.get('.log-detail-back'))

    expect(button.classes()).not.toContain('narrow-only')
  })
})
