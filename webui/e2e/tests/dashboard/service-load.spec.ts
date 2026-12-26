import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { EntryListModel, ServiceSidesModel } from '../models/entry-list'
import { HttpRequestLogModel } from '../models/http'

// What a service view says when the service is not there: unknown, or the request failed. The same
// notice sits in the views of all six protocols, so one of them stands for the others.
const booksApi = '/dashboard/http/services/Books%20API'
const serviceRequest = /\/api\/services\/http\/Books(%20| )API$/

// the service request fails with a 500 as long as `state.failing` is set
async function failServiceRequest(page: Page) {
    const state = { failing: true }
    await page.route(serviceRequest, route => state.failing
        ? route.fulfill({ status: 500, contentType: 'text/plain', body: 'the mock is broken' })
        : route.continue())
    return state
}

test.describe('Service view: load state', () => {
    test('an unknown service says that Mokapi has no such service', async ({ page }) => {
        // the mock of the dashboard API makes up a service for every name, the real one answers 404
        await page.route(/\/api\/services\/http\/Nope$/, route => route.fulfill({ status: 404, contentType: 'text/plain', body: 'service not found' }))
        await page.goto('/dashboard/http/services/Nope')

        await expect(page.getByRole('heading', { name: 'Service "Nope" not found' })).toBeVisible()
        await expect(page.getByRole('region', { name: 'Service header' })).toHaveCount(0)
    })

    test('a service that cannot be loaded shows why, Try again loads it', async ({ page }) => {
        const state = await failServiceRequest(page)
        await page.goto(booksApi)

        const failure = page.getByRole('alert')
        await expect(failure.getByRole('heading')).toHaveText('Service "Books API" could not be loaded')
        await expect(failure).toContainText('the mock is broken')
        await expect(page.getByRole('region', { name: 'Service header' })).toHaveCount(0)

        state.failing = false
        await failure.getByRole('button', { name: 'Try again' }).click()

        await expect(page.getByRole('region', { name: 'Service header' }).getByTestId('service-name')).toHaveText('Books API')
        await expect(page.getByRole('alert')).toHaveCount(0)
    })

    test('a failed reload keeps the service and says that its data is old', async ({ page }) => {
        const state = await failServiceRequest(page)
        state.failing = false
        await page.goto(`${booksApi}?refresh=1`)
        await expect(new EntryListModel(page).region).toBeVisible()

        state.failing = true

        const failure = page.getByRole('alert')
        await expect(failure).toContainText('The service below shows the data of the last successful load.')
        await expect(page.getByRole('region', { name: 'Service header' }).getByTestId('service-name')).toHaveText('Books API')
        await expect(new EntryListModel(page).region).toBeVisible()

        state.failing = false
        await failure.getByRole('button', { name: 'Try again' }).click()
        await expect(page.getByRole('alert')).toHaveCount(0)
    })
})

// The two sides of a service load their own data: what fails on one side is told there and leaves the other one alone.
test.describe('Service view: one side fails', () => {
    const petstore = '/dashboard/http/services/Swagger%20Petstore'

    test('the failures of the overview that cannot be loaded say so there, the facts and the list stay', async ({ page }) => {
        let failing = true
        await page.route(/\/api\/events\?/, route => failing && new URL(route.request().url()).searchParams.get('failed') === 'true'
            ? route.fulfill({ status: 500, contentType: 'text/plain', body: 'the events are broken' })
            : route.fallback())
        await page.goto(petstore)
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')

        const alert = sides.right.getByRole('alert')
        await expect(alert.getByRole('heading', { name: 'The last failures could not be loaded' })).toBeVisible()
        await expect(alert).toContainText('the events are broken')
        await expect(sides.right.getByTestId('service-version')).toHaveText('1.0.6')
        await expect(new EntryListModel(page).links).toHaveCount(4)
        await expect(sides.left.getByRole('alert')).toHaveCount(0)

        failing = false
        await alert.getByRole('button', { name: 'Try again' }).click()

        await expect(sides.right.getByRole('alert')).toHaveCount(0)
        await expect(sides.right.getByRole('list', { name: 'Failed last' })).toBeVisible()
    })

    test('a path whose operations fail says so on the right, the list still opens another path', async ({ page }) => {
        await page.route(/\/api\/services\/http\/Swagger%20Petstore\/operations\?/, route => route.fulfill({ status: 500, contentType: 'text/plain', body: 'the operations are broken' }))
        await page.goto(`${petstore}/paths/pet/%7BpetId%7D`)
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        const list = new EntryListModel(page)

        await expect(sides.right.getByRole('alert')).toContainText('the operations are broken')
        await expect(sides.left.getByRole('alert')).toHaveCount(0)
        await expect(list.entry('/pet/{petId}')).toHaveAttribute('aria-current', 'page')

        await list.entry('/pet/findByStatus').click()

        await expect(page).toHaveURL(/\/paths\/pet\/findByStatus$/)
        await expect(sides.right.getByRole('alert')).toContainText('the operations are broken')
        await expect(list.entry('/pet/findByStatus')).toHaveAttribute('aria-current', 'page')
    })
})

// The log on the left and the request on the right load their own data too
test.describe('Service view: a log and its request', () => {
    const request = 'dd000008-0000-4000-8000-000000000008'
    const withRequest = `${booksApi}?request=${request}#tab-requests`

    test('a log that cannot be loaded says so on the left, the request stays on the right', async ({ page }) => {
        const log = new HttpRequestLogModel(page)
        let failing = true
        await page.route(/\/api\/events\?/, route => failing
            ? route.fulfill({ status: 500, contentType: 'text/plain', body: 'the events are broken' })
            : route.fallback())
        await page.goto(withRequest)

        const alert = log.log.getByRole('alert')
        await expect(alert.getByRole('heading', { name: 'Requests could not be loaded' })).toBeVisible()
        await expect(alert).toContainText('the events are broken')
        await expect(log.panel.element.getByRole('tab', { name: 'Response' })).toBeVisible()
        await expect(log.panel.element.getByRole('heading', { name: 'HTTP request not found' })).toHaveCount(0)

        failing = false
        await alert.getByRole('button', { name: 'Try again' }).click()

        await expect(log.rows).toHaveCount(12)
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.panel.element.getByRole('tab', { name: 'Response' })).toBeVisible()
    })

    test('a request that cannot be loaded is told on the right, the log stays on the left', async ({ page }) => {
        const log = new HttpRequestLogModel(page)
        let failing = true
        await page.route(/\/api\/events\/[^?]+$/, route => failing
            ? route.fulfill({ status: 500, contentType: 'text/plain', body: 'the event is broken' })
            : route.fallback())
        await page.goto(withRequest)

        const alert = log.panel.element.getByRole('alert')
        await expect(alert.getByRole('heading', { name: 'HTTP request could not be loaded' })).toBeVisible()
        await expect(alert).toContainText('the event is broken')
        await expect(log.panel.element.getByRole('heading', { name: 'HTTP request not found' })).toHaveCount(0)
        await expect(log.rows).toHaveCount(12)
        await expect(log.log.getByRole('alert')).toHaveCount(0)

        failing = false
        await alert.getByRole('button', { name: 'Try again' }).click()

        await expect(log.panel.element.getByRole('tab', { name: 'Response' })).toBeVisible()
        await expect(log.panel.element.getByRole('alert')).toHaveCount(0)
        await expect(log.rows).toHaveCount(12)
    })

    test('the full view of a request that cannot be loaded says so, Try again loads it', async ({ page }) => {
        let failing = true
        await page.route(/\/api\/events\/[^?]+$/, route => failing
            ? route.fulfill({ status: 500, contentType: 'text/plain', body: 'the event is broken' })
            : route.fallback())
        await page.goto(`/dashboard/http/requests/${request}`)

        const alert = page.getByRole('alert')
        await expect(alert.getByRole('heading', { name: 'HTTP request could not be loaded' })).toBeVisible()
        await expect(alert).toContainText('the event is broken')
        await expect(page.getByText('HTTP Request not found')).toHaveCount(0)

        failing = false
        await alert.getByRole('button', { name: 'Try again' }).click()

        await expect(page.getByRole('heading', { name: 'Response' })).toBeVisible()
        await expect(page.getByRole('alert')).toHaveCount(0)
    })
})
