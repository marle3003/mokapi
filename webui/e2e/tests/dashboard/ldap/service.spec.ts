import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { ServiceSidesModel } from '../../models/entry-list'
import { LdapRequestLogModel } from '../../models/ldap'

// LDAP has no entries, so its log is the list of the service frame (spec dashboard-list-detail-layout, part 2): the tab Requests with the
// log on the left, the overview with the facts of the specification and Failed last on the right until a request is selected.
// The generic behavior of a log in the frame is tested in `http/log-detail.spec.ts`.
const service = 'LDAP Testserver'
const serviceUrl = '/dashboard/ldap/service/LDAP%20Testserver'
const request = 'a1289b9b-aff7-4c53-92a0-808c7ce7d907'
// the failed delete of the mock
const failed = '23636b50-e19b-4acc-afc0-f5918a7d2e64'

// the time column of the log on the left needs a window of 1400 px
test.use({ viewport: { width: 1400, height: 900 } })

function useService(page: Parameters<Parameters<typeof test>[1]>[0]['page']) {
    return { log: new LdapRequestLogModel(page), sides: new ServiceSidesModel(page, service) }
}

test.describe('LDAP service', () => {
    test('has the header of the other services on the left and what the specification says on the right', async ({ page }) => {
        const { sides } = useService(page)
        await page.goto(serviceUrl)
        const header = page.getByRole('region', { name: 'Service header' })

        await expect(header.getByTestId('service-type')).toHaveText('LDAP')
        await expect(header.getByTestId('service-name')).toHaveText(service)
        await expect(header.getByRole('button', { name: 'Export' })).toHaveCount(0)
        await expect(sides.right.getByRole('region', { name: 'Facts' }).getByTestId('service-version')).toHaveText('1.0')
        await expect(sides.right.getByRole('region', { name: 'Facts' }).getByLabel('Description')).toHaveText('This is a sample LDAP server')
    })

    test('has the tabs Requests, Servers and Configs, the log on the left and the overview on the right, without a breadcrumb', async ({ page }) => {
        const { log, sides } = useService(page)
        await page.goto(serviceUrl)

        await expect(page.getByRole('tab')).toHaveText(['Requests', 'Servers', 'Configs'])
        await expect(page.getByRole('tab', { name: 'Requests' })).toHaveAttribute('aria-selected', 'true')
        await expect(sides.left.getByRole('table', { name: 'Recent Requests' })).toBeVisible()
        await expect(log.rows).toHaveCount(12)
        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toBeVisible()
        await expect(layoutLocators(page).breadcrumb).toHaveCount(0)
    })

    test('the other tabs show their table in the full width', async ({ page }) => {
        const { sides } = useService(page)
        await page.goto(serviceUrl)

        await page.getByRole('tab', { name: 'Servers' }).click()

        await expect(page.getByRole('table', { name: 'Servers' })).toBeVisible()
        await expect(sides.right).toHaveCount(0)
    })

    test('shows the overview with Failed last, and a click on a failure shows the whole log with the failure on the right', async ({ page }) => {
        const { log, sides } = useService(page)
        await page.goto(serviceUrl)

        await sides.right.getByRole('region', { name: 'Failed last' }).getByRole('link').first().click()

        await expect(page).toHaveURL(/\?request=.+#tab-requests$/)
        await expect(log.rows).toHaveCount(12)
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.panel.element).toBeVisible()
        await expect(sides.right.locator('.log-detail-panel')).toBeVisible()
        await expect(log.entryChip).toHaveCount(0)
    })

    test('a click on a request shows it on the right, Escape shows the overview again', async ({ page }) => {
        const { log, sides } = useService(page)
        await page.goto(serviceUrl)
        await expect(log.rows).toHaveCount(12)

        await log.time(log.row(request)).click()

        // the log is the first tab: the address needs no tab, a link without one works
        await expect(page).toHaveURL(new RegExp(`/service/LDAP%20Testserver\\?request=${request}$`))
        await expect(log.selectedRow.locator(`a[href$="/ldap/requests/${request}"]`)).toHaveCount(1)
        await expect(sides.right.locator('.log-detail-panel')).toBeVisible()
        await expect(log.panel.closeButton).toBeHidden()
        await expect(log.panel.element.getByRole('button', { name: 'Requests' })).toBeHidden()

        await page.keyboard.press('Escape')

        await expect(page).toHaveURL(serviceUrl)
        await expect(log.panel.element).toHaveCount(0)
        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toBeVisible()
    })

    test('a direct link shows the request on the right with its row marked', async ({ page }) => {
        const { log } = useService(page)
        await page.goto(`${serviceUrl}?request=${failed}`)

        await expect(log.selectedRow.locator(`a[href$="/ldap/requests/${failed}"]`)).toHaveCount(1)
        await expect(log.panel.element).toBeVisible()
    })

    test('the name of the service shows the overview, the log stays', async ({ page }) => {
        const { log, sides } = useService(page)
        await page.goto(`${serviceUrl}?request=${request}`)
        await expect(log.panel.element).toBeVisible()

        await page.getByTestId('service-name').click()

        await expect(page).toHaveURL(/#tab-requests$/)
        await expect(log.rows).toHaveCount(12)
        await expect(log.panel.element).toHaveCount(0)
        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toBeVisible()
    })

    test('has Open as tab as an icon beside Pause', async ({ page }) => {
        const { log } = useService(page)
        await page.goto(`${serviceUrl}?refresh=5`)

        await expect(log.openAsTab).toHaveAttribute('href', /\/dashboard\/ldap\/log\/LDAP%20Testserver\?refresh=5$/)
        await expect(log.pause).toBeVisible()
    })

    test.describe('little room', () => {
        test.use({ viewport: { width: 700 + 56 + 280, height: 800 } })

        test('shows the request in the full width, the button back leads to the log', async ({ page }) => {
            const { log } = useService(page)
            await page.goto(`${serviceUrl}?request=${request}`)

            await expect(log.panel.element).toBeVisible()
            await expect(log.rows).toHaveCount(0)

            await log.panel.element.getByRole('button', { name: 'Requests' }).click()

            await expect(page).not.toHaveURL(/request=/)
            await expect(log.rows).toHaveCount(12)
        })
    })
})
