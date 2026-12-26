import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { formatDateTime } from '../../../../../e2e/tests/helpers/format'
import { answerBefore } from '@/test-support/dashboard-api'
import { loadMailDashboard, resetDashboard } from '@/test-support/dashboard-lifecycle'
import { content, field, labelled, openTab, region, selectedTab, tabNames, text } from '@/test-support/dom-queries'

vi.mock('@/router', async () => (await import('@/test-support/router-mock')).routerMock())
// the Event Handlers label is part of the panel, the list below it needs source view and ace
vi.mock('@/components/dashboard/Actions.vue', () => ({ default: { render: () => null } }))

let api: typeof import('@/test-support/mail-dashboard-api')
let MailDetailPanel: typeof import('./MailDetailPanel.vue').default

const newId = (n: number) => `a1000000-0000-4000-8000-${String(n).padStart(12, '0')}`
const testMail = { event: '273cd167-f5a5-4da1-969e-d44213686491', messageId: '20230223-084925.763-4196@mokapi.io', time: '2023-02-23T08:49:25.482366+01:00' }
const plainMail = { event: '0b0f1b9e-1e4c-4a5b-8d0e-6f1d2a7c9e11' }
const rejectedSender = { event: newId(1), error: 'Sender spammer@foo.bar is not allowed', time: '2023-02-21T11:00:00.100000+01:00' }
const ruleRejected = { event: newId(2), error: 'Mail rejected by rule spam' }
const reportMail = { event: newId(4) }
const handledMail = { event: newId(5) }
const goneMail = { event: newId(6), messageId: '20230218-120000.005-4001@mokapi.io' }
const repliedToMessageId = '20230222-084925.763-4196@mokapi.io'
const service = 'Mail Testserver'
const notAvailable = 'Mail content is no longer available'

async function mountPanel(eventId: string) {
  const { wrapper, router } = await api.mountAt(MailDetailPanel, { eventId })
  return { panel: wrapper, router }
}

describe('MailDetailPanel', () => {
  beforeEach(async () => {
    api = await loadMailDashboard()
    MailDetailPanel = (await import('./MailDetailPanel.vue')).default
  })

  afterEach(resetDashboard)

  describe('head', () => {
    it('shows subject, status, From, To and time of an accepted mail', async () => {
      const { panel } = await mountPanel(testMail.event)

      const head = panel.element
      expect(text(field(head, 'Subject'))).toBe('A test mail')
      expect(text(field(head, 'Status'))).toBe('Accepted')
      expect(text(field(head, 'From'))).toBe('alice@mokapi.io')
      expect(text(field(head, 'To'))).toBe('bob@mokapi.io')
      expect(text(field(head, 'Time'))).toBe(formatDateTime(testMail.time))
      expect(head.querySelector('.problem-why')).toBeNull()
    })

    it('starts with status and reason of a rejected mail, which shows - for the missing values', async () => {
      const { panel } = await mountPanel(rejectedSender.event)

      const head = panel.element
      expect(text(field(head, 'Subject'))).toBe('-')
      expect(text(field(head, 'Status'))).toBe('Rejected')
      expect(field(head, 'Status')!.querySelector('.badge')!.getAttribute('title')).toBe(rejectedSender.error)
      expect(text(field(head, 'From'))).toBe('-')
      expect(text(field(head, 'To'))).toBe('-')
      expect(text(field(head, 'Time'))).toBe(formatDateTime(rejectedSender.time))
      const why = head.querySelector('.problem-why')!
      expect(text(why.querySelector('strong'))).toBe('Rejected')
      expect(text(why.querySelector('p'))).toBe(rejectedSender.error)
      // the box comes first, the field Error would repeat it
      expect(why.compareDocumentPosition(field(head, 'Subject')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(field(head, 'Error')).toBeUndefined()
    })

    it('shows subject, addresses and the reason of a rejection by a rule', async () => {
      const { panel } = await mountPanel(ruleRejected.event)

      expect(text(field(panel.element, 'Subject'))).toBe('Cheap spam')
      expect(text(field(panel.element, 'Status'))).toBe('Rejected')

      expect(text(field(panel.element, 'From'))).toBe('mallory@foo.bar')
      expect(text(field(panel.element, 'To'))).toBe('bob@mokapi.io')
      expect(text(panel.element.querySelector('.problem-why p'))).toBe(ruleRejected.error)
    })
  })

  describe('sub tabs', () => {
    it('has Body and Details for an accepted mail, Body is selected', async () => {
      const { panel } = await mountPanel(plainMail.event)

      expect(tabNames(panel)).toEqual(['Body', 'Details'])
      expect(selectedTab(panel)).toEqual(['Body'])
    })

    it('has Body, Attachments and Details for a mail with attachments', async () => {
      const { panel } = await mountPanel(reportMail.event)

      expect(tabNames(panel)).toEqual(['Body', 'Attachments', 'Details'])
      expect(selectedTab(panel)).toEqual(['Body'])
    })

    it('has only Details for a rejected mail, which shows service and duration', async () => {
      const { panel } = await mountPanel(rejectedSender.event)

      expect(tabNames(panel)).toEqual(['Details'])
      expect(selectedTab(panel)).toEqual(['Details'])
      expect(text(field(content(panel), 'Service'))).toBe(service)
      expect(text(field(content(panel), 'Duration'))).toBe('0 [ms]')
      expect(field(content(panel), 'Message-ID')).toBeUndefined()
    })

    it('falls back to the first tab when the next mail does not have the selected one', async () => {
      const { panel } = await mountPanel(testMail.event)
      await openTab(panel, 'Attachments')
      expect(selectedTab(panel)).toEqual(['Attachments'])

      await panel.setProps({ eventId: plainMail.event })
      await flushPromises()

      expect(tabNames(panel)).toEqual(['Body', 'Details'])
      expect(selectedTab(panel)).toEqual(['Body'])
    })
  })

  describe('Body', () => {
    it('shows a plain text mail', async () => {
      const { panel } = await mountPanel(plainMail.event)

      expect(text(region(panel.element, 'Mail Body'))).toContain('Plain text message from Alice')
    })
  })

  describe('Attachments', () => {
    it('lists the attachments', async () => {
      const { panel } = await mountPanel(testMail.event)

      await openTab(panel, 'Attachments')

      expect(selectedTab(panel)).toEqual(['Attachments'])
      const links = [...content(panel).querySelectorAll('a')]
      const foo = links.find(a => a.getAttribute('aria-label')!.startsWith('foo.txt'))!
      expect(text(labelled(foo, 'Disposition'))).toBe('attachment')
      expect(text(labelled(foo, 'Size'))).toBe('34.06 kB')
      const icon = links.find(a => a.getAttribute('aria-label')!.startsWith('icon.png'))!
      expect(text(labelled(icon, 'Disposition'))).toBe('inline')
    })
  })

  describe('Details', () => {
    it('shows Cc and Bcc of a mail that has them', async () => {
      const { panel } = await mountPanel(reportMail.event)

      await openTab(panel, 'Details')

      expect(text(field(content(panel), 'Cc'))).toBe('dave@mokapi.io')
      expect(text(field(content(panel), 'Bcc'))).toBe('erin@mokapi.io')
    })

    it('links In-Reply-To to the replied-to mail', async () => {
      const { panel, router } = await mountPanel(testMail.event)

      await openTab(panel, 'Details')

      const link = [...content(panel).querySelectorAll('a')].find(a => text(a) === repliedToMessageId)
      expect(link?.getAttribute('href')).toBe(
        router.resolve({ name: 'smtpMail', params: { id: repliedToMessageId } }).href)
    })

    it('shows the Event Handlers of a mail that has some', async () => {
      const { panel } = await mountPanel(handledMail.event)

      await openTab(panel, 'Details')

      expect(content(panel).textContent).toContain('Event Handlers')
    })

    it('has no Event Handlers for a mail without', async () => {
      const { panel } = await mountPanel(testMail.event)

      await openTab(panel, 'Details')

      expect(content(panel).textContent).not.toContain('Event Handlers')
    })
  })

  describe('a mail that is not stored anymore', () => {
    it('shows head and Details from the event', async () => {
      const { panel } = await mountPanel(goneMail.event)

      const head = panel.element
      expect(text(field(head, 'Subject'))).toBe('Deleted mail')
      expect(text(field(head, 'Status'))).toBe('Accepted')
      expect(text(field(head, 'From'))).toBe('dave@mokapi.io')
      expect(text(field(head, 'To'))).toBe('bob@mokapi.io')
      await openTab(panel, 'Details')
      expect(text(field(content(panel), 'Service'))).toBe(service)
      expect(text(field(content(panel), 'Message-ID'))).toBe(goneMail.messageId)
      expect(text(field(content(panel), 'Duration'))).toBe('25 [ms]')
      expect(field(content(panel), 'Content-Type')).toBeUndefined()
    })

    it('says so in Body and has no Attachments tab', async () => {
      const { panel } = await mountPanel(goneMail.event)

      expect(tabNames(panel)).toEqual(['Body', 'Details'])
      expect(selectedTab(panel)).toEqual(['Body'])
      expect(content(panel).textContent).toContain(notAvailable)
    })
  })

  describe('a mail that is gone', () => {
    it('keeps Full details, the full view says the same in its own words', async () => {
      const { panel } = await mountPanel(goneMail.event)

      expect(panel.text()).toContain('Full details')
    })
  })

  describe('the content of the mail fails to load', () => {
    const reason = 'the server is broken'
    const mailPath = `/api/services/mail/messages/${testMail.messageId}`
    const alert = (panel: Awaited<ReturnType<typeof mountPanel>>['panel']) => panel.find('[role="alert"]')

    async function mountFailing(failing: () => boolean = () => true) {
      answerBefore(url => failing() && url.pathname === mailPath ? new Response(reason, { status: 500 }) : undefined)
      return mountPanel(testMail.event)
    }

    it('says so on top of Body and keeps the facts of the event in the head', async () => {
      const { panel } = await mountFailing()

      expect(alert(panel).get('h3').text()).toBe('Mail content could not be loaded')
      expect(alert(panel).text()).toContain(reason)
      expect(content(panel).contains(alert(panel).element)).toBe(true)
      expect(text(field(panel.element, 'Subject'))).toBe('A test mail')
      expect(content(panel).textContent).not.toContain(notAvailable)
      expect(panel.text()).not.toContain('not found')
    })

    it('says so on top of Details too, which keeps Service, Duration and Message-ID', async () => {
      const { panel } = await mountFailing()

      await openTab(panel, 'Details')

      expect(content(panel).contains(alert(panel).element)).toBe(true)
      expect(alert(panel).get('h3').text()).toBe('Mail content could not be loaded')
      expect(text(field(content(panel), 'Service'))).toBe(service)
      expect(text(field(content(panel), 'Message-ID'))).toBe(testMail.messageId)
      expect(field(content(panel), 'Duration')).toBeDefined()
    })

    it('keeps the notice on Body centered and on Details compact, because the facts follow it there', async () => {
      const { panel } = await mountFailing()

      expect(alert(panel).classes()).not.toContain('with-service')
      await openTab(panel, 'Details')

      expect(alert(panel).classes()).toContain('with-service')
    })

    it('does not call the facts below the notice old data', async () => {
      const { panel } = await mountFailing()

      expect(alert(panel).text()).not.toContain('last successful load')
      await openTab(panel, 'Details')
      expect(alert(panel).text()).not.toContain('last successful load')
    })

    it('has Body and Details, without an Attachments tab', async () => {
      const { panel } = await mountFailing()

      expect(tabNames(panel)).toEqual(['Body', 'Details'])
    })

    it('hides Full details, the full view would make the same request', async () => {
      const { panel } = await mountFailing()

      expect(panel.text()).not.toContain('Full details')
    })

    it('loads the mail with Try again and then shows the body, Full details and no notice', async () => {
      let failing = true
      const { panel } = await mountFailing(() => failing)

      failing = false
      await panel.findAll('button').find(b => b.text() === 'Try again')!.trigger('click')
      await flushPromises()

      expect(alert(panel).exists()).toBe(false)
      expect(tabNames(panel)).toContain('Attachments')
      expect(panel.text()).toContain('Full details')
    })
  })

  it('shows no spinner once the mail is loaded', async () => {
    const { panel } = await mountPanel(testMail.event)

    expect(panel.find('.spinner-border').exists()).toBe(false)
  })

  it('has only Details for a rule rejection in DATA, its content was never stored', async () => {
    const { panel } = await mountPanel(ruleRejected.event)

    expect(tabNames(panel)).toEqual(['Details'])
    expect(content(panel).textContent).not.toContain(notAvailable)
  })
})
