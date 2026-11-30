import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'

// A search request of e2e/mocks/ldap.ts
const requestPage = '/dashboard/ldap/ldap/requests/a1289b9b-aff7-4c53-92a0-808c7ce7d907'

test.describe('LDAP breadcrumb', () => {
    test('a request shows the service and Request, the service is a link', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(requestPage)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['LDAP', 'LDAP Testserver', 'Request'])
        await expect(breadcrumb.getByRole('link', { name: 'LDAP', exact: true })).toHaveAttribute('href', /\/dashboard\/ldap$/)
        await expect(breadcrumb.getByRole('link', { name: 'LDAP Testserver' })).toHaveAttribute('href', /\/dashboard\/ldap\/service\/LDAP%20Testserver$/)
    })

    test('a click on the service of a request opens the service', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(requestPage)

        await breadcrumb.getByRole('link', { name: 'LDAP Testserver' }).click()

        await expect(page).toHaveURL(/\/dashboard\/ldap\/service\/LDAP%20Testserver$/)
    })
})
