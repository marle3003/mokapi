import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'

// The mailboxes of the Mail Testserver on the left, the selected mailbox on the right. What every service shares
// (filter, scroll position, keys, history, widths) is tested once in http/list-detail.spec.ts.
const service = '/dashboard/mail/service/Mail%20Testserver'
const mailbox = (name: string) => `${service}/maiboxes/${name}`

test.use({ viewport: { width: 1600, height: 900 } })

test.describe('Mail mailboxes: list and detail', () => {
    test('shows the mailbox on the right and marks it, the left side stays and there is no breadcrumb', async ({ page }) => {
        await page.goto(service)
        const list = new EntryListModel(page, 'mailboxes')
        const sides = new ServiceSidesModel(page, 'Mail Testserver')
        await expect(sides.right).toHaveAccessibleName('Overview')

        await list.entry('bob@mokapi.io').click()

        await expect(page).toHaveURL(mailbox('bob@mokapi.io'))
        await expect(list.entry('bob@mokapi.io')).toHaveAttribute('aria-current', 'page')
        await expect(sides.right.getByLabel('Mailbox Name')).toHaveText('bob@mokapi.io')
        await expect(sides.left.getByTestId('service-name')).toBeVisible()
        await expect(layoutLocators(page).breadcrumb).toHaveCount(0)
    })

    test('filters the mailboxes by name', async ({ page }) => {
        await page.goto(service)
        const list = new EntryListModel(page, 'mailboxes')

        await list.filter.fill('alice')

        await expect(list.links).toHaveText([/^alice@mokapi\.io/])
    })

    test('says that a mailbox is not there and the list still works', async ({ page }) => {
        await page.goto(mailbox('nobody@mokapi.io'))
        const list = new EntryListModel(page, 'mailboxes')

        await expect(page.getByText('Mailbox "nobody@mokapi.io" not found')).toBeVisible()

        await list.entry('alice@mokapi.io').click()

        await expect(new ServiceSidesModel(page, 'Mail Testserver').right.getByLabel('Mailbox Name')).toHaveText('alice@mokapi.io')
    })

    test('keeps the tabs Mails and Rules in the full width, the name of the service leads to the overview', async ({ page }) => {
        await page.goto(mailbox('bob@mokapi.io'))
        const sides = new ServiceSidesModel(page, 'Mail Testserver')

        await sides.left.getByRole('tab', { name: 'Rules' }).click()

        await expect(page.getByRole('table', { name: 'Rules' })).toBeVisible()
        await expect(sides.right).toHaveCount(0)

        await sides.left.getByTestId('service-name').click()

        await expect(sides.right).toHaveAccessibleName('Overview')
        await expect(sides.right.getByTestId('service-version')).toHaveText('1.0')
    })
})
