import type { Locator, Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'
import { MailLogModel } from '../../models/mail'
import { useMails } from '../../components/mail'
import { useRequestView } from '../../components/request-view'
import { pauseClock } from '../../helpers/clock'

// The mail events of the mock (e2e/mocks/mail.ts) in the order of the log. Mail Testserver has eight,
// Mail Second Server four:
//   the original two: testMail (HTML body, two attachments, In-Reply-To) and plainMail,
//   then newId(1) a rejection of MAIL FROM (no messageId, no subject, an error),
//   newId(2) and newId(3) a rejection by a rule in DATA (the mail of processMail that is never stored,
//   then the event with the error), newId(4) a mail with an attachment, newId(5) a mail with Event Handlers,
//   newId(6) an accepted mail that is not in the mailbox store anymore,
//   and of the second server newId(7) a mail, newId(8) a rejected RCPT, newId(9) a mail that is gone, newId(10) a mail.
const newId = (n: number) => `a1000000-0000-4000-8000-${String(n).padStart(12, '0')}`
const testMail = { event: '273cd167-f5a5-4da1-969e-d44213686491', messageId: '20230223-084925.763-4196@mokapi.io' }
const plainMail = { event: '0b0f1b9e-1e4c-4a5b-8d0e-6f1d2a7c9e11', messageId: '20230222-101500.123-1111@mokapi.io' }
const rejectedSender = { event: newId(1), error: 'Sender spammer@foo.bar is not allowed' }
const secondMail = { event: newId(7), messageId: '20230217-160000.003-2003@second.io' }
const secondRejected = { event: newId(8), error: 'Recipient is not known' }

const service = 'Mail Testserver'
const secondService = 'Mail Second Server'
const servicePath = encodeURIComponent(service)
const serviceLog = `/dashboard/mail/log/${servicePath}`
const allServicesLog = '/dashboard/mail/log'
const serviceView = `/dashboard/mail/service/${servicePath}`
const newTab = { modifiers: ['ControlOrMeta' as const] }

function useMailLog(page: Page) {
    return { ...layoutLocators(page), log: new MailLogModel(page), view: useRequestView(page) }
}

// A value of localStorage only on the first load of the tab, so a reload shows what the dashboard saved.
async function seedStorage(page: Page, key: string, value: unknown) {
    await page.addInitScript(([k, v]) => {
        if (!sessionStorage.getItem(`seeded-${k}`)) {
            sessionStorage.setItem(`seeded-${k}`, 'true')
            localStorage.setItem(k, v)
        }
    }, [key, JSON.stringify(value)])
}

test.describe('Mail log: routes', () => {
    test('the log of one service opens in a tab named after the service', async ({ page }) => {
        const { tabs, log } = useMailLog(page)
        await page.goto(serviceLog)

        await expect(tabs).toHaveText([`${service} mails`])
        await expect(log.rows).toHaveCount(7)
        await expect(log.row(testMail.messageId)).toHaveCount(1)
        await expect(log.row(secondMail.messageId)).toHaveCount(0)
    })

    test('the log of all services shows the mails of every service', async ({ page }) => {
        const { tabs, log } = useMailLog(page)
        await page.goto(allServicesLog)

        await expect(tabs).toHaveText(['Mails'])
        await expect(log.rows).toHaveCount(11)
        await expect(log.row(testMail.messageId)).toHaveCount(1)
        await expect(log.row(secondMail.messageId)).toHaveCount(1)
    })
})

test.describe('Mail log: breadcrumb', () => {
    test('the log of all services shows Mail and Mails as breadcrumb', async ({ page }) => {
        const { breadcrumb } = useMailLog(page)
        await page.goto(allServicesLog)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Mail', 'Mails'])
        await expect(breadcrumb.getByRole('link', { name: 'Mail' })).toHaveAttribute('href', '/dashboard/mail')
        await expect(breadcrumb.getByRole('link', { name: 'Mails' })).toHaveCount(0)
    })
})

test.describe('Mail log: Mails sub tab', () => {
    test('has the sub tabs Mailboxes, Mails, Servers, Rules, Settings and Configs, Mailboxes is selected', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceView)

        await expect(page.getByRole('tab')).toHaveText(['Mailboxes 2', 'Mails', 'Servers', 'Rules', 'Settings', 'Configs'])
        await expect(page.getByRole('tab', { name: 'Mailboxes 2', exact: true })).toHaveAttribute('class', /active/)
        await expect(new EntryListModel(page, 'mailboxes').region).toBeVisible()
        await expect(log.log).toHaveCount(0)
    })

    test('has no Rules sub tab for a service without rules', async ({ page }) => {
        await page.goto(`/dashboard/mail/service/${encodeURIComponent(secondService)}`)

        await expect(page.getByRole('tab')).toHaveText(['Mailboxes 0', 'Mails', 'Servers', 'Settings', 'Configs'])
    })

    test('Mails shows the log and not the servers', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceView)

        await page.getByRole('tab', { name: 'Mails', exact: true }).click()

        await expect(page).toHaveURL(/#tab-mails$/)
        await expect(log.rows).toHaveCount(7)
        await expect(page.getByRole('table', { name: 'Servers' })).toHaveCount(0)
    })

    test('shows the log of the service and a link to open it as a tab', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(`${serviceView}#tab-mails`)
        await expect(page.getByRole('region', { name: 'Service header' }).getByTestId('service-name')).toHaveText(service)

        await expect(log.rows).toHaveCount(7)
        await expect(page.getByRole('link', { name: 'Open as tab' })).toHaveAttribute('href', new RegExp(`/dashboard/mail/log/${servicePath}$`))
    })
})

// The log of the tab Mails is the list of the service frame (spec dashboard-list-detail-layout, part 2): a click on a mail shows it
// on the right. A mail has no entry that could filter the log, so there is no chip. The generic behavior of a log in the frame is
// tested in `http/log-detail.spec.ts`. A click on a mail of a mailbox opens the full view as before.
test.describe('Mail log: in the frame of the service', () => {
    test.use({ viewport: { width: 1400, height: 900 } })

    test('a click on a mail shows it on the right, the log stays on the left without a chip', async ({ page }) => {
        const { log } = useMailLog(page)
        const sides = new ServiceSidesModel(page, service)
        await page.goto(`${serviceView}#tab-mails`)
        await expect(log.rows).toHaveCount(7)

        await log.time(log.row(testMail.messageId)).click()

        await expect(page).toHaveURL(new RegExp(`\\?message=${testMail.event}#tab-mails$`))
        await expect(sides.left.getByRole('tab', { name: 'Mails', exact: true })).toHaveAttribute('aria-selected', 'true')
        await expect(log.selectedRow.locator(`a[href$="/mail/mails/${testMail.messageId}"]`)).toHaveCount(1)
        await expect(sides.right.locator('.log-detail-panel')).toBeVisible()
        await expect(log.entryChip).toHaveCount(0)
        await expect(log.panel.closeButton).toBeHidden()
    })

    test('Escape closes the mail and shows the overview', async ({ page }) => {
        const { log } = useMailLog(page)
        const sides = new ServiceSidesModel(page, service)
        await page.goto(`${serviceView}?message=${testMail.event}#tab-mails`)
        await expect(log.panel.element).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(page).toHaveURL(new RegExp(`${servicePath}#tab-mails$`))
        await expect(log.panel.element).toHaveCount(0)
        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toBeVisible()
    })

    test('a click on a failure in Failed last shows the whole log with the failure on the right', async ({ page }) => {
        const { log } = useMailLog(page)
        const sides = new ServiceSidesModel(page, service)
        await page.goto(serviceView)

        await sides.right.getByRole('region', { name: 'Failed last' }).getByRole('link').first().click()

        await expect(page).toHaveURL(/\?message=.+#tab-mails$/)
        await expect(log.rows).toHaveCount(7)
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.panel.element).toBeVisible()
    })

    test('a click on a mail of a mailbox opens its full view', async ({ page }) => {
        await page.goto(`${serviceView}/maiboxes/bob@mokapi.io`)
        const mails = page.getByRole('table', { name: 'Mails', exact: true })
        await expect(mails).toBeVisible()

        await mails.getByRole('link').first().click()

        await expect(page).toHaveURL(/\/dashboard\/mail\/mail\/mails\//)
    })
})

test.describe('Mail log: protocol page', () => {
    test('keeps the log with panel, chips and Pause', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto('/dashboard/mail?refresh=1')
        await expect(log.rows).toHaveCount(11)

        await log.time(log.rows.first()).click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(/message=/)
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.addFilter).toBeVisible()
        await expect(log.pause).toBeVisible()
    })

    test('the log stays when a filter has no result', async ({ page }) => {
        const { log } = useMailLog(page)
        await seedStorage(page, 'mail-mails-filter', { service: 'Mail Unknown Server' })
        await page.goto('/dashboard/mail')

        await expect(log.log).toBeVisible()
        await expect(log.chips).toHaveText(['Service: Mail Unknown Server'])
        await expect(log.rows).toHaveCount(0)
    })
})

test.describe('Mail log: rows', () => {
    test('the log of all services names the service of each mail, the log of one service does not', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(allServicesLog)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Mail', 'Service', 'Status', 'Duration'])
        await expect(log.cellOf(log.row(secondMail.messageId), 'service')).toHaveText(secondService)

        await page.goto(serviceLog)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Mail', 'Status', 'Duration'])
    })

    test('a rejected mail shows its reason in the row, an accepted one from and to', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)

        const rejected = log.rejectedRow(rejectedSender.error)
        await expect(log.entry(rejected)).toHaveText('no subject')
        await expect(log.reason(rejected)).toHaveText(rejectedSender.error)
        await expect(log.cellOf(rejected, 'status')).toHaveText('Rejected')
        await expect(log.detail(log.row(plainMail.messageId))).toHaveText('alice@mokapi.io → bob@mokapi.io')
        await expect(log.onlyFailed).toHaveText('Only failed 2')
    })

    test('the paging counts of a log with rejected mails include them', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)

        await expect(log.rows).toHaveCount(7)
        await expect(log.log.getByText('Showing 7 of 7 mails')).toBeVisible()
    })
})

test.describe('Mail log: detail panel', () => {
    test('a click on a row opens the panel and highlights the row', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)
        await expect(log.panel.element).toHaveCount(0)

        await log.time(log.row(testMail.messageId)).click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.selectedRow.locator(`a[href$="/mail/mails/${testMail.messageId}"]`)).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`/dashboard/mail/log/${servicePath}\\?message=${testMail.event}$`))
    })

    test('a click on the subject of a row selects it instead of leaving the log', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)

        await log.row(plainMail.messageId).getByRole('link').click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`\\?message=${plainMail.event}$`))
    })

    test('a click on a rejected row only selects it', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)

        await log.time(log.rejectedRow(rejectedSender.error)).click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.selectedRow).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`\\?message=${rejectedSender.event}$`))
    })

    test('the keyboard opens a rejected mail, whose panel starts with status and reason', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)
        const rejected = log.rejectedRow(rejectedSender.error)

        await log.entry(rejected).focus()
        await page.keyboard.press('Enter')

        await expect(log.panel.element).toBeVisible()
        await expect(rejected).toHaveAttribute('aria-selected', 'true')
        const why = log.panel.element.locator('.problem-why')
        await expect(why).toContainText('Rejected')
        await expect(why).toContainText(rejectedSender.error)
    })

    test('Body shows the mail body', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)

        await log.time(log.row(testMail.messageId)).click()

        const body = log.panel.element.getByRole('region', { name: 'Mail Body' })
        await expect(body.getByRole('heading')).toHaveText('Hello')
        await expect(body.getByText('Mail message from Alice')).toBeVisible()
        await expect(body.getByRole('img')).toHaveAttribute('src', /\/attachments\/icon.png$/)
        await expect.poll(() => body.getByRole('img').evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)
    })

    test.describe('Body wider than the panel', () => {
        // the panel is about 440 px wide, many HTML mails have a fixed width of 600 px or more
        async function openMail(page: Page, contentType: string, body: string) {
            const { log } = useMailLog(page)
            await page.route('**/api/services/mail/messages/*', async route => {
                const response = await route.fetch()
                const mail = await response.json()
                await route.fulfill({ response, json: { ...mail, data: { ...mail.data, contentType, body } } })
            })
            await page.goto(serviceLog)
            await log.time(log.row(testMail.messageId)).click()
            return { panel: log.panel.element, body: log.panel.element.getByRole('region', { name: 'Mail Body' }) }
        }
        const overflow = (element: Locator) => element.evaluate(el => el.scrollWidth - el.clientWidth)

        test('an HTML mail scrolls inside of its frame, the panel does not, and the switch of the theme is not covered', async ({ page }) => {
            const { panel, body } = await openMail(page, 'text/html',
                '<table style="width: 700px; background: white"><tr><td>Book</td><td style="text-align: right"><b>EUR 24.90</b></td></tr></table>')
            const price = body.getByText('EUR 24.90')
            await expect(price).toBeVisible()

            expect(await overflow(panel)).toBe(0)
            await expect(price).not.toBeInViewport()

            // with the keyboard: Tab goes from the last tab of the panel to the mail
            await panel.getByRole('tab', { name: 'Details' }).focus()
            await page.keyboard.press('Tab')
            for (let i = 0; i < 15; i++) {
                await page.keyboard.press('ArrowRight')
            }
            await expect(price).toBeInViewport()
            expect(await panel.evaluate(el => el.scrollLeft)).toBe(0)

            await body.locator('.tools .bi').click()
            await expect(body).toHaveAttribute('data-theme', 'light')
        })

        test('content of a mail with an absolute position stays in the frame too', async ({ page }) => {
            const { panel, body } = await openMail(page, 'text/html',
                '<div style="position: absolute; top: 0; left: 0; width: 900px; height: 40px; background: gray">Banner</div><p style="margin-top: 60px">Hello</p>')
            await expect(body.getByText('Hello')).toBeVisible()

            expect(await overflow(panel)).toBe(0)
            const frame = (await body.boundingBox())!
            expect((await body.getByText('Banner').boundingBox())!.y).toBeGreaterThanOrEqual(frame.y)
            await body.locator('.tools .bi').click()
            await expect(body).toHaveAttribute('data-theme', 'light')
        })

        test('a plain text mail keeps its line breaks and wraps a long link', async ({ page }) => {
            const { panel, body } = await openMail(page, 'text/plain', `Hello Bob,\n\nplease confirm:\nhttps://shop.example.com/${'x'.repeat(120)}`)
            const text = body.getByText('Hello Bob,')
            await expect(text).toBeVisible()

            expect(await overflow(panel)).toBe(0)
            expect(await text.evaluate((el: HTMLElement) => el.innerText.split('\n').slice(0, 3))).toEqual(['Hello Bob,', '', 'please confirm:'])
        })
    })

    test.describe('Body theme', () => {
        const mailBody = (page: Page) => page.locator('#mail-body')
        const switchDashboardTheme = (page: Page) => page.getByRole('banner').getByRole('button', { name: /^Switch/ }).click()

        test('follows the dashboard theme', async ({ page }) => {
            const { log } = useMailLog(page)
            await page.goto(serviceLog)
            await log.time(log.row(testMail.messageId)).click()
            await expect(mailBody(page)).toHaveAttribute('data-theme', 'dark')

            await switchDashboardTheme(page)

            await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
            await expect(mailBody(page)).toHaveAttribute('data-theme', 'light')
        })

        test('stays light in the dark theme when the mail was switched to light before', async ({ page }) => {
            const { log } = useMailLog(page)
            await page.addInitScript(() => localStorage.setItem('mail-body-theme', 'light'))
            await page.goto(serviceLog)
            await log.time(log.row(testMail.messageId)).click()
            await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
            await expect(mailBody(page)).toHaveAttribute('data-theme', 'light')

            await switchDashboardTheme(page)
            await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
            await switchDashboardTheme(page)

            await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
            await expect(mailBody(page)).toHaveAttribute('data-theme', 'light')
        })
    })

    test('Details shows service, Cc, Bcc, content type, encoding, Message-ID, In-Reply-To and duration', async ({ page }) => {
        const { log, view } = useMailLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(testMail.messageId)).click()

        await log.panel.tab('Details').click()

        const content = log.panel.content
        await expect(log.panel.tab('Details')).toHaveAttribute('aria-selected', 'true')
        await expect(view.field(content, 'Service')).toHaveText(service)
        await expect(view.field(content, 'Content-Type')).toHaveText('text/html')
        await expect(view.field(content, 'Encoding')).toHaveText('quoted-printable')
        await expect(view.field(content, 'Message-ID')).toHaveText(testMail.messageId)
        await expect(view.field(content, 'In-Reply-To')).toHaveText('20230222-084925.763-4196@mokapi.io')
        await expect(view.field(content, 'Duration')).toHaveText('30 [sec]')
    })

    test('a rejected mail opens on Details after a mail on Body', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(plainMail.messageId)).click()
        await expect(log.panel.tab('Body')).toHaveAttribute('aria-selected', 'true')

        await log.time(log.rejectedRow(rejectedSender.error)).click()

        await expect(log.panel.tabs).toHaveText(['Details'])
        await expect(log.panel.tab('Details')).toHaveAttribute('aria-selected', 'true')
    })

    test('the selected sub tab stays for the next mail that has it', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(testMail.messageId)).click()
        await log.panel.tab('Details').click()

        await log.time(log.row(plainMail.messageId)).click()

        await expect(log.panel.tab('Details')).toHaveAttribute('aria-selected', 'true')
    })

    test('Ctrl/Cmd+click and a middle click on a rejected row open no tab', async ({ page }) => {
        const { tabs, log } = useMailLog(page)
        await page.goto(serviceLog)

        await log.time(log.rejectedRow(rejectedSender.error)).click(newTab)
        await log.time(log.rejectedRow(rejectedSender.error)).click({ button: 'middle' })

        await expect(tabs).toHaveCount(1)
    })

    test('Full details replaces the log tab with a plain click', async ({ page }) => {
        const { tabs, log } = useMailLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(testMail.messageId)).click()

        await log.panel.fullDetails.click()

        await expect(tabs).toHaveText(['Mail'])
        await expect(page).toHaveURL(new RegExp(`/mails/${testMail.messageId}$`))
    })

    test('a rejected mail has no Full details link', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)

        await log.time(log.rejectedRow(rejectedSender.error)).click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.panel.fullDetails).toHaveCount(0)
    })

    test('the full view opens from a row with the helper', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)

        await useMails(page).openFullView(log.time(log.row(plainMail.messageId)))

        await expect(page).toHaveURL(new RegExp(`/mails/${plainMail.messageId}$`))
        await expect(page.getByRole('region', { name: 'Info' }).getByLabel('Subject')).toHaveText('A plain text mail')
    })

    test('the Body switches to the next mail when ArrowDown moves the selection', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(testMail.messageId)).click()
        const body = log.panel.element.getByRole('region', { name: 'Mail Body' })
        await expect(body.getByRole('heading')).toHaveText('Hello')

        await page.keyboard.press('ArrowDown')

        await expect(body).toContainText('Plain text message from Alice')
        await expect(body.getByRole('heading')).toHaveCount(0)
    })
})

test.describe('Mail log: filter chips', () => {
    test('the service is chosen in the popover of the log of all services', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(allServicesLog)

        const popover = await log.openAddFilter('Service')
        await popover.getByRole('combobox', { name: 'Service' }).selectOption(secondService)
        await page.keyboard.press('Escape')

        await expect(log.chip(`Service: ${secondService}`).element).toBeVisible()
        await expect(log.rows).toHaveCount(4)
        await expect(log.row(secondMail.messageId)).toHaveCount(1)
        await expect(log.rejectedRow(secondRejected.error)).toHaveCount(1)
    })

    test('the popover offers the mail services', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(allServicesLog)

        const popover = await log.openAddFilter('Service')

        await expect(popover.getByRole('combobox', { name: 'Service' }).getByRole('option')).toHaveText([secondService, service])
    })

    const offered: [string, string, string[]][] = [
        ['the log of all services', allServicesLog, ['Service']],
        ['the protocol page', '/dashboard/mail', ['Service']],
    ]
    for (const [name, path, fields] of offered) {
        test(`${name} offers the service filter`, async ({ page }) => {
            const { log } = useMailLog(page)
            await page.goto(path)
            await expect(log.rows.first()).toBeVisible()

            await log.addFilter.click()

            await expect(log.addFilterMenu.getByRole('menuitem')).toHaveText(fields)
        })
    }

    test('the log of a service offers no filter, the service is fixed', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(serviceLog)
        await expect(log.rows.first()).toBeVisible()

        await expect(log.addFilter).toHaveCount(0)
    })

    test('the Mails sub tab of a service offers no filter', async ({ page }) => {
        const { log } = useMailLog(page)
        await page.goto(`${serviceView}#tab-mails`)
        await expect(log.rows.first()).toBeVisible()

        await expect(log.addFilter).toHaveCount(0)
    })
})

// A mail of Mail Testserver, served on top of the log once `arrive()` was called.
const arrivingMail = {
    id: newId(99),
    traits: { namespace: 'mail', name: service },
    time: '2023-03-01T09:30:00+01:00',
    data: {
        from: 'alice@mokapi.io',
        to: ['bob@mokapi.io'],
        messageId: '20230301-093000.000-9999@mokapi.io',
        subject: 'A new mail',
        duration: 2,
        error: '',
        actions: null,
    }
}

async function serveArrivingMail(page: Page) {
    let arrived = false
    let loads = 0
    await page.route('**/api/events?*', async route => {
        loads++
        const response = await route.fetch()
        if (!arrived) {
            return route.fulfill({ response })
        }
        const body = await response.json()
        return route.fulfill({ response, json: { ...body, items: [arrivingMail, ...body.items], total: body.total + 1 } })
    })
    return {
        arrive: () => { arrived = true },
        loads: () => loads,
    }
}

test.describe('Mail log: Pause', () => {
    // The log reloads every second (?refresh=1). The clock stays paused after the page has loaded,
    // so only runFor() lets a reload happen.
    async function openRefreshingLog(page: Page) {
        const { log } = useMailLog(page)
        const events = await serveArrivingMail(page)
        await page.clock.install()
        await page.goto(`${serviceLog}?refresh=1`)
        await expect(log.rows).toHaveCount(7)
        await pauseClock(page)
        return { log, events }
    }

    test('Pause stops reloading and shows Paused', async ({ page }) => {
        const { log, events } = await openRefreshingLog(page)
        await expect(log.paused).toHaveCount(0)

        await log.pause.click()

        await expect(log.paused).toBeVisible()
        await expect(log.resume).toBeVisible()
        await expect(log.pause).toHaveCount(0)
        const before = events.loads()
        events.arrive()
        await page.clock.runFor(3000)
        expect(events.loads()).toBe(before)
        await expect(log.rows).toHaveCount(7)
    })
})
