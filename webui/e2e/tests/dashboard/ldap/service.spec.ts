import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'

// LDAP has no list with an entry beside it yet (spec dashboard-list-detail-layout, part 2): the new header and the
// facts of the specification, then its tabs in the full width as before.
const service = '/dashboard/ldap/service/LDAP%20Testserver'

test.describe('LDAP service', () => {
    test('has the header of the other services and shows what the specification says below it', async ({ page }) => {
        await page.goto(service)
        const header = page.getByRole('region', { name: 'Service header' })

        await expect(header.getByTestId('service-type')).toHaveText('LDAP')
        await expect(header.getByTestId('service-name')).toHaveText('LDAP Testserver')
        await expect(header.getByRole('button', { name: 'Export' })).toHaveCount(0)
        await expect(page.getByRole('region', { name: 'Facts' }).getByTestId('service-version')).toHaveText('1.0')
        await expect(page.getByRole('region', { name: 'Facts' }).getByLabel('Description')).toHaveText('This is a sample LDAP server')
    })

    test('shows the name as text, there is no overview that it could lead to', async ({ page }) => {
        await page.goto(service)

        await expect(page.getByRole('button', { name: 'LDAP Testserver' })).toHaveCount(0)
    })

    test('has the tabs Requests, Servers and Configs in the full width, without a list and without a breadcrumb', async ({ page }) => {
        await page.goto(service)

        await expect(page.getByRole('tab')).toHaveText(['Requests', 'Servers', 'Configs'])
        await expect(page.getByRole('table', { name: 'Recent Requests' })).toBeVisible()
        await expect(page.locator('.detail-side')).toHaveCount(0)
        await expect(layoutLocators(page).breadcrumb).toHaveCount(0)
    })
})
