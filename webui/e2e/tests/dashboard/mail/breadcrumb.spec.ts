import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'

// The test mail of e2e/mocks/mail.ts
const mailPage = '/dashboard/mail/mail/mails/20230223-084925.763-4196@mokapi.io'

test.describe('Mail breadcrumb', () => {
    test('a mail shows the service and Mail, the service is a link', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(mailPage)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Mail', 'Mail Testserver', 'Mail'])
        await expect(breadcrumb.getByRole('link', { name: 'Mail', exact: true })).toHaveAttribute('href', /\/dashboard\/mail$/)
        await expect(breadcrumb.getByRole('link', { name: 'Mail Testserver' })).toHaveAttribute('href', /\/dashboard\/mail\/service\/Mail%20Testserver$/)
    })

    test('a click on the service of a mail opens the service', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(mailPage)

        await breadcrumb.getByRole('link', { name: 'Mail Testserver' }).click()

        await expect(page).toHaveURL(/\/dashboard\/mail\/service\/Mail%20Testserver$/)
    })
})
