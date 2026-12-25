import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadMailDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { tableRows } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())

let api: typeof import('@/test-support/mail-dashboard-api')
let Mailboxes: typeof import('./Mailboxes.vue').default

function mailbox(name: string, extra: Partial<SmtpMailbox> = {}): SmtpMailbox {
  return { name, username: name.split('@')[0], password: 'secret', description: '', numMessages: 0, ...extra } as SmtpMailbox
}

function service(mailboxes: SmtpMailbox[]): MailService {
  return { name: 'Mail', mailboxes } as unknown as MailService
}

async function mountTable(mailboxes: SmtpMailbox[]) {
  return api.mountAt(Mailboxes, { service: service(mailboxes) }, '/mail/Mail')
}

describe('Mailboxes', () => {
  beforeEach(async () => {
    api = await loadMailDashboard()
    Mailboxes = (await import('./Mailboxes.vue')).default
  })

  afterEach(resetDashboard)

  it('has the columns Mailbox, Username, Password and Mails, and Description only if one mailbox has one', async () => {
    const { wrapper } = await mountTable([mailbox('bob@mokapi.io')])
    expect(wrapper.findAll('th').map(th => th.text())).toEqual(['Mailbox', 'Username', 'Password', 'Mails'])

    const described = await mountTable([mailbox('bob@mokapi.io'), mailbox('alice@mokapi.io', { description: 'Alice' })])
    expect(described.wrapper.findAll('th').map(th => th.text())).toEqual(['Mailbox', 'Username', 'Password', 'Description', 'Mails'])
  })

  it('lists the mailboxes from A to Z, linked', async () => {
    const { wrapper, router } = await mountTable([mailbox('bob@mokapi.io', { numMessages: 2 }), mailbox('alice@mokapi.io')])

    expect(tableRows(wrapper.get('table').element)).toEqual([
      ['alice@mokapi.io', 'alice', 'secret', '0'],
      ['bob@mokapi.io', 'bob', 'secret', '2'],
    ])
    expect(wrapper.get('a').attributes('href')).toBe(router.resolve({ name: 'smtpMailbox', params: { service: 'Mail', name: 'alice@mokapi.io' } }).href)
  })

  it('right-aligns the number of mails and mutes a zero', async () => {
    const { wrapper } = await mountTable([mailbox('bob@mokapi.io', { numMessages: 2 }), mailbox('alice@mokapi.io')])

    expect(wrapper.get('th:last-child').classes()).toContain('num')
    const [empty, filled] = wrapper.findAll('tbody tr').map(row => row.get('td:last-child'))
    expect(empty.classes()).toEqual(expect.arrayContaining(['num', 'num-muted']))
    expect(filled.classes()).toContain('num')
    expect(filled.classes()).not.toContain('num-muted')
  })
})
