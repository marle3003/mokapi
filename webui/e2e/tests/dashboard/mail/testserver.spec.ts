import { useDashboard } from '../../components/dashboard'
import { useTable } from '../../components/table'
import { test, expect } from '../../models/fixture-dashboard'
import { formatDateTime } from "../../helpers/format"
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'

test('Visit Mail Testserver', async ({ page }) => {
    const sides = new ServiceSidesModel(page, 'Mail Testserver')

    await test.step('Browse to Mail Testserver', async () => {
        const { tabs, open } = useDashboard(page)
        await open()
        await tabs.mail.click()

        await page.getByRole('table', { name: 'Mail Servers' }).getByText('Mail Testserver').click()
        await expect(page.getByRole('region', { name: 'Service header' })).toBeVisible()

    })

    await test.step('Check info section', async () => {
        // the header is on the left, what the specification says about the service is the overview on the right
        await expect(sides.left.getByTestId('service-name')).toHaveText('Mail Testserver')
        await expect(sides.left.getByTestId('service-type')).toHaveText('Mail')
        await expect(sides.right.getByTestId('service-version')).toHaveText('1.0')
        await expect(sides.right.getByLabel('Description')).toHaveText('This is a sample smtp server')
    })

    await test.step('Check servers', async () => {
        await page.getByRole('tab', { name: 'Servers', exact: true }).click()

        const table = page.getByRole('table', { name: 'Servers' })
        await expect(table).toBeVisible()
    
        const servers = useTable(table, ['Name', 'Host', 'Protocol', 'Description'])
        let row = servers.getRow(1)
        await expect(row.getCellByName('Name')).toHaveText('imap')
        await expect(row.getCellByName('Host')).toHaveText('localhost:8030')
        await expect(row.getCellByName('Protocol')).toHaveText('imap')
        await expect(row.getCellByName('Description')).toHaveText("Mokapi's IMAP Server")
        
        row = servers.getRow(2)
        await expect(row.getCellByName('Name')).toHaveText('smtp')
        await expect(row.getCellByName('Host')).toHaveText('localhost:8025')
        await expect(row.getCellByName('Protocol')).toHaveText('smtp')
        await expect(row.getCellByName('Description')).toHaveText("Mokapi's SMTP Server")

    })

    await test.step('Check mailboxes', async () => {
        await page.getByRole('tab', { name: 'Mailboxes' }).click()

        // one line per mailbox with the number of mails, the description is the tooltip
        const list = new EntryListModel(page, 'mailboxes')
        await expect(list.links).toHaveText([/^alice@mokapi\.io\s+0$/, /^bob@mokapi\.io\s+2$/])
        await expect(list.entry('alice@mokapi.io').locator('xpath=..')).toHaveAttribute('title', 'a description using markdown')
        await expect(list.entry('bob@mokapi.io').locator('xpath=..')).not.toHaveAttribute('title', /.+/)

        // username, password and description are in the view of the mailbox
        await list.entry('alice@mokapi.io').click()
        await expect(page.getByLabel('Mailbox Name')).toHaveText('alice@mokapi.io')
        await expect(page.getByLabel('Username')).toHaveText('alice')
        await expect(page.getByLabel('Password')).toHaveText('foo')
        await expect(page.getByLabel('Description')).toHaveText('a description using markdown')

        await list.entry('bob@mokapi.io').click()
        await expect(list.entry('bob@mokapi.io')).toHaveAttribute('aria-current', 'page')
        await expect(page.getByLabel('Mailbox Name')).toHaveText('bob@mokapi.io')
        await expect(page.getByLabel('Username')).toHaveText('bob')
        await expect(page.getByLabel('Password')).toHaveText('foo')

        const folders = useTable(page.getByRole('table', { name: 'Folders' }), ['Name'])
        let row = folders.getRow(1)
        await expect(row.getCellByName('Name')).toHaveText('INBOX')

        const mails = useTable(page.getByRole('table', { name: 'Mails' }), ['Subject'])
        row = mails.getRow(1)
        await expect(row.getCellByName('Subject')).toHaveText('A test mail')

        await sides.left.getByTestId('service-name').click()
        await expect(sides.right).toHaveAccessibleName('Overview')
    })

    await test.step('Check rules', async () => {
        await page.getByRole('tab', { name: 'Rules '}).click()

        const table = page.getByRole('table', { name: 'Rules' })
        await expect(table).toBeVisible()
    
        const rules = useTable(table, ['Name', 'Action', 'Sender', 'Recipient', 'Subject', 'Body'])
        let row = rules.getRow(1)
        await expect(row.getCellByName('Name')).toHaveText('mokapi.io')
        await expect(row.getCellByName('Action')).toHaveText('allow')
        await expect(row.getCellByName('Sender')).toHaveText('.*@mokapi.io')
        await expect(row.getCellByName('Recipient')).toHaveText('')
        await expect(row.getCellByName('Subject')).toHaveText('')
        await expect(row.getCellByName('Body')).toHaveText('')
        
        row = rules.getRow(2)
        await expect(row.getCellByName('Name')).toHaveText('spam')
        await expect(row.getCellByName('Action')).toHaveText('deny')
        await expect(row.getCellByName('Sender')).toHaveText('')
        await expect(row.getCellByName('Recipient')).toHaveText('.*@foo.bar')
        await expect(row.getCellByName('Subject')).toHaveText('spam')
        await expect(row.getCellByName('Body')).toHaveText('spam')
    })

    await test.step('Check settings', async () => {
        await page.getByRole('tab', { name: 'Settings '}).click()

        await expect(page.getByLabel('Max Recipients')).toHaveText('unlimited')
        await expect(page.getByLabel('Auto Create Mailbox')).toHaveText('true')
    })

    await test.step('Check mail message', async () => {
        await page.getByRole('tab', { name: 'Mails', exact: true }).click()
        const table = page.getByRole('table', { name: 'Recent Mails' })
        await expect(table).toBeVisible()

        // a click selects the mail and shows it beside the log, the full view opens with "Full details"
        await table.getByRole('row').nth(1).click()
        await page.getByRole('region', { name: 'Mail details' }).getByRole('link', { name: 'Full details' }).click()

        const info = page.getByRole('region', { name: 'Info' })
        await expect(info.getByLabel('Subject')).toHaveText('A test mail')
        await expect(info.getByLabel('Date')).toHaveText(formatDateTime('2023-02-23T08:49:25.482366+01:00'))
        await expect(info.getByLabel('From')).toHaveText('Alice <alice@mokapi.io>')
        await expect(info.getByLabel('To')).toHaveText('Bob <bob@mokapi.io>, carol@mokapi.io')

        const body = page.getByRole('region', { name: 'Mail Body' })
        await expect(body.getByRole('heading')).toHaveText('Hello')
        await expect(body.getByText('Mail message from Alice')).toBeVisible()
        await expect(body.getByRole('img')).toHaveAttribute('src', /\/attachments\/icon.png$/)
        await expect.poll(() => body.getByRole('img').evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)

        const attachments = page.getByRole('region', { name: 'Attachments' })
        const foo = attachments.getByRole('link', { name: 'foo.txt' })
        await expect(foo.getByLabel('Disposition')).toHaveText('attachment')
        await expect(foo.getByLabel('Size')).toHaveText('34.06 kB')

        const [ download ] = await Promise.all([
            page.waitForEvent('download'),
            foo.click()
        ])
        await expect(download.suggestedFilename()).toBe('foo.txt')       

        const icon = attachments.getByRole('link', { name: 'icon.png' })
        await expect(icon.getByLabel('Disposition')).toHaveText('inline')
        await expect(icon.getByLabel('Size')).toHaveText('372 B')
    })
})

test('Visit plain text mail message', async ({ page }) => {
    const { tabs, open } = useDashboard(page)
    await open()
    await tabs.mail.click()
    await page.getByRole('table', { name: 'Mail Servers' }).getByText('Mail Testserver').click()
    await page.getByRole('tab', { name: 'Mails', exact: true }).click()

    const table = page.getByRole('table', { name: 'Recent Mails' })
    await table.getByRole('row').filter({ hasText: 'A plain text mail' }).click()
    await page.getByRole('region', { name: 'Mail details' }).getByRole('link', { name: 'Full details' }).click()

    const info = page.getByRole('region', { name: 'Info' })
    await expect(info.getByLabel('Subject')).toHaveText('A plain text mail')
    await expect(info.getByLabel('From')).toHaveText('Alice <alice@mokapi.io>')

    const body = page.getByRole('region', { name: 'Mail Body' })
    await expect(body).toContainText('Plain text message from Alice')
})
