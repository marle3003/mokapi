import { test, expect } from '../models/fixture-website'
import { HttpRequestLogModel } from '../models/http'

test.use({ colorScheme: 'light' })
// reset storage state
test.use({ storageState: { cookies: [], origins: [] } });

test.describe('Request log in the demo dashboard', () => {
    let dashboardPath: string
    let isDemo: boolean

    test.beforeEach(({ baseURL }) => {
        isDemo = baseURL !== 'http://localhost:8080'
        dashboardPath = isDemo ? '/dashboard-demo' : '/dashboard'
    })

    test('log of one service shows the recorded requests', async ({ page }) => {
        await page.goto(`${dashboardPath}/http/log/Swagger%20Petstore`)

        const log = new HttpRequestLogModel(page)
        await expect(log.rows).toHaveCount(18)
        const link = log.cell(log.rows.nth(16), 'Request').getByRole('link')
        await expect(link).toContainText('/v2/pet/10')
        await expect(link).toHaveAttribute('title', 'http://localhost/v2/pet/10')
    })

    test('log of all services shows the recorded requests', async ({ page }) => {
        await page.goto(`${dashboardPath}/http/log`)

        const log = new HttpRequestLogModel(page)
        await expect(log.rows.first()).toBeVisible()
        await expect(log.addFilter).toBeVisible()
    })

    test('a request opens in the panel', async ({ page }) => {
        await page.goto(`${dashboardPath}/http/log/Swagger%20Petstore`)

        const log = new HttpRequestLogModel(page)
        await log.cell(log.rows.nth(16), 'Time').click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.panel.element).toContainText('http://localhost/v2/pet/10')
        await expect(log.panel.fullDetails).toBeVisible()
    })

    test('the order status feed opens on Events with four events', async ({ page }) => {
        await page.goto(`${dashboardPath}/http/log/Swagger%20Petstore`)

        const log = new HttpRequestLogModel(page)
        await log.rows.filter({ hasText: '/v2/store/order/2/events' }).click()

        const panel = log.panel.element
        await expect(panel.getByRole('tab', { name: 'Events' })).toHaveAttribute('aria-selected', 'true')

        const events = panel.getByRole('table', { name: 'Events' })
        await expect(events.getByRole('row')).toHaveCount(5)
        await expect(events.getByRole('columnheader')).toHaveText(['Event', 'Data'])

        // newest first: the first message of the stream is the last row and carries the retry,
        // number, offset and id are in its expanded row
        await events.getByRole('row').nth(4).click()
        await expect(events).toContainText(/Offset\s*\+\d+ ms/)
        await expect(events).toContainText('Retry')
        await expect(events).toContainText('3000')

        await panel.getByRole('tab', { name: 'Raw' }).click()
        await expect(panel).toContainText('event: status')
    })

    test('the info card links the matched operation and the API', async ({ page }) => {
        await page.goto(`${dashboardPath}/http/log/Swagger%20Petstore`)

        const log = new HttpRequestLogModel(page)
        await log.cell(log.rows.nth(16), 'Time').click()

        await expect(log.panel.element.getByRole('link', { name: 'GET /pet/{petId}' }))
            .toHaveAttribute('href', `${dashboardPath}/http/services/Swagger%20Petstore/paths/pet/%7BpetId%7D/get`)
        await expect(log.panel.element.getByRole('link', { name: 'Swagger Petstore', exact: true }))
            .toHaveAttribute('href', `${dashboardPath}/http/services/Swagger%20Petstore`)
    })

    test('the Trace of GET /user/bmiller shows the Petstore handler with its logs', async ({ page }) => {
        await page.goto(`${dashboardPath}/http/log/Swagger%20Petstore`)

        const log = new HttpRequestLogModel(page)
        await log.rows.filter({ hasText: '/v2/user/bmiller' }).first().click()
        await log.panel.tab('Trace').click()

        const steps = log.panel.content.getByRole('list', { name: 'Trace' }).locator('> li')
        await expect(steps.first()).toContainText('GET /user/{username}')
        const handler = steps.filter({ hasText: 'petstore.ts' })
        await expect(handler).toHaveCount(1)
        await expect(handler).toContainText('data')
        await expect(handler).toContainText('Looking up user: "bmiller"')
        await expect(handler).toContainText('User found')
    })

    test('the Trace of the overridden request shows the Override step', async ({ page }) => {
        await page.goto(`${dashboardPath}/http/log/Swagger%20Petstore`)

        const log = new HttpRequestLogModel(page)
        await log.rows.filter({ hasText: '/v2/pet/11' }).click()
        await log.panel.tab('Trace').click()

        const override = log.panel.content.getByRole('list', { name: 'Trace' }).locator('li[data-kind="override"]')
        await expect(override).toHaveCount(1)
        await expect(override).toContainText('404 after 1500 ms')
    })

    test('an unknown request id shows that the request is not found', async ({ page }) => {
        await page.goto(`${dashboardPath}/http/log/Swagger%20Petstore?request=00000000-0000-4000-8000-000000000000`)

        const log = new HttpRequestLogModel(page)
        await expect(log.panel.element.getByRole('heading', { name: 'HTTP request not found' })).toBeVisible()
        await expect(log.panel.element.getByRole('link', { name: 'Event store size' }))
            .toHaveAttribute('href', '/docs/configuration/static/cli-flags#event-store-default-size')
        await expect(log.panel.fullDetails).toHaveCount(0)
    })

    test('Pause is not offered', async ({ page }) => {
        test.skip(!isDemo, 'the live dashboard offers Pause')
        await page.goto(`${dashboardPath}/http/log/Swagger%20Petstore`)

        const log = new HttpRequestLogModel(page)
        await expect(log.rows).toHaveCount(18)
        await expect(log.pause).toHaveCount(0)
    })
})
