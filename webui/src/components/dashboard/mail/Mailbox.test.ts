import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadMailDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { labelled, region, tableRows, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/mail-dashboard-api')
let Mailbox: typeof import('./Mailbox.vue').default

const bob = 'bob@mokapi.io'
const alice = 'alice@mokapi.io'

async function mountMailbox(mailboxName: string) {
  const { wrapper, router } = await api.mountAt(Mailbox, { service: api.services[0], mailboxName }, '/mail/Mail Testserver')
  return { view: wrapper, router }
}

describe('Mailbox', () => {
  beforeEach(async () => {
    api = await loadMailDashboard()
    Mailbox = (await import('./Mailbox.vue')).default
  })

  afterEach(resetDashboard)

  it('shows the name, the username and the password of the mailbox in its header', async () => {
    const { view } = await mountMailbox(bob)

    const header = region(view.element, 'Mailbox')
    expect(text(labelled(header, 'Mailbox Name'))).toBe(bob)
    expect(text(labelled(header, 'Username'))).toBe('bob')
    expect(text(labelled(header, 'Password'))).toBe('foo')
    expect(text(header.querySelector('.badge'))).toBe('Mail')
  })

  it('shows the description of the mailbox, not the one of the service', async () => {
    const { view } = await mountMailbox(alice)

    expect(text(labelled(region(view.element, 'Mailbox'), 'Description'))).toBe('a description using markdown')
  })

  it('lists the folders and the mails of the mailbox, the subject links to the mail', async () => {
    const { view, router } = await mountMailbox(bob)

    expect(tableRows(labelled(view.element, 'Folders')!)).toEqual([['INBOX']])
    const mails = labelled(view.element, 'Mails')!
    expect(tableRows(mails)[0][0]).toBe('A test mail')
    const link = mails.querySelector('tbody a')!
    expect(link.getAttribute('href')).toBe(router.resolve({ name: 'smtpMail', params: { id: '20230223-084925.763-4196@mokapi.io' } }).href)
  })

  it('right-aligns the date at the end of the table, like the other flat tables', async () => {
    const { view } = await mountMailbox(bob)

    const mails = labelled(view.element, 'Mails')!
    expect(mails.querySelector('thead th:last-child')!.classList).toContain('num')
    expect(mails.querySelector('tbody td:last-child')!.classList).toContain('num')
  })

  it('says that a mailbox has no folders and no mails', async () => {
    const { view } = await mountMailbox(alice)

    expect(text(region(view.element, 'Folders'))).toContain('This mailbox has no folders.')
    expect(text(region(view.element, 'Mails'))).toContain('This mailbox has no mails yet.')
    expect(view.find('table').exists()).toBe(false)
  })

  it('has no card, the parts lie on the page', async () => {
    const { view } = await mountMailbox(bob)

    expect(view.find('.card').exists()).toBe(false)
    expect(view.findAll('.detail-section h2').map(h => h.text())).toEqual(['Folders', 'Mails'])
  })

  it('shows a not found state for an unknown mailbox', async () => {
    const { view } = await mountMailbox('nobody@mokapi.io')

    expect(view.text()).toContain('Mailbox "nobody@mokapi.io" not found')
  })
})
