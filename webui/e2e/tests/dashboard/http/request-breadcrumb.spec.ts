import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'

// A Swagger Petstore request that matched GET /pet/findByStatus (e2e/mocks/http.ts)
const requestId = 'a5348a42-b69d-409f-8698-044d2ba845a3'
const requestPage = `/dashboard/http/requests/${requestId}`

for (const layout of ['classic', 'new'] as const) {
    test.describe(`HTTP request breadcrumb (${layout} layout)`, () => {
        test.use({ layout })

        test('shows the protocol, service, path, method and Request, each level with a route is a link', async ({ page }) => {
            const { breadcrumb } = layoutLocators(page)
            await page.goto(requestPage)

            await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Swagger Petstore', '/pet/findByStatus', 'GET', 'Request'])
            await expect(breadcrumb.getByRole('link', { name: 'HTTP' })).toHaveAttribute('href', /\/dashboard\/http$/)
            await expect(breadcrumb.getByRole('link', { name: 'Swagger Petstore' })).toHaveAttribute('href', /\/dashboard\/http\/services\/Swagger%20Petstore$/)
            await expect(breadcrumb.getByRole('link', { name: '/pet/findByStatus' })).toHaveAttribute('href', /\/dashboard\/http\/services\/Swagger%20Petstore\/paths\/pet\/findByStatus$/)
            await expect(breadcrumb.getByRole('link', { name: 'GET' })).toHaveAttribute('href', /\/dashboard\/http\/services\/Swagger%20Petstore\/paths\/pet\/findByStatus\/get$/)
            await expect(breadcrumb.getByRole('link', { name: 'Request' })).toHaveCount(0)
        })
    })
}

// A webhook call of the Petstore that was sent by a script (e2e/mocks/http.ts)
const webhookCallPage = '/dashboard/http/requests/ee000001-0000-4000-8000-000000000001'

for (const layout of ['classic', 'new'] as const) {
    test.describe(`HTTP webhook call breadcrumb (${layout} layout)`, () => {
        test.use({ layout })

        test('shows the protocol, service, Webhooks, webhook, method and Request', async ({ page }) => {
            const { breadcrumb } = layoutLocators(page)
            await page.goto(webhookCallPage)

            await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Swagger Petstore', 'Webhooks', 'newPet', 'POST', 'Request'])
            await expect(breadcrumb.getByRole('link', { name: 'Webhooks' })).toHaveAttribute('href', /\/dashboard\/http\/services\/Swagger%20Petstore#tab-webhooks$/)
            await expect(breadcrumb.getByRole('link', { name: 'newPet' })).toHaveAttribute('href', /\/dashboard\/http\/services\/Swagger%20Petstore\/webhooks\/newPet\/post$/)
            await expect(breadcrumb.getByRole('link', { name: 'POST' })).toHaveAttribute('href', /\/webhooks\/newPet\/post$/)
        })
    })
}

test.describe('HTTP request breadcrumb: navigation', () => {
    test('a click on the path opens the path view of the service', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(requestPage)

        await breadcrumb.getByRole('link', { name: '/pet/findByStatus' }).click()

        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Swagger%20Petstore\/paths\/pet\/findByStatus$/)
        await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Swagger Petstore', '/pet/findByStatus'])
    })

    test('a click on the service opens the service view', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(requestPage)

        await breadcrumb.getByRole('link', { name: 'Swagger Petstore' }).click()

        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Swagger%20Petstore$/)
    })

    test('a request that matched no operation shows only the service before Request', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.route(`**/api/events/${requestId}`, async route => {
            const response = await route.fetch()
            const event = await response.json()
            delete event.traits.path
            delete event.traits.method
            await route.fulfill({ response, json: event })
        })
        await page.goto(requestPage)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Swagger Petstore', 'Request'])
    })
})
