import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'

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
        await expect(page.getByRole('region', { name: 'Info' })).toHaveCount(0)
    })

    test('a service that cannot be loaded shows why, Try again loads it', async ({ page }) => {
        const state = await failServiceRequest(page)
        await page.goto(booksApi)

        const failure = page.getByRole('alert')
        await expect(failure.getByRole('heading')).toHaveText('Service "Books API" could not be loaded')
        await expect(failure).toContainText('the mock is broken')
        await expect(page.getByRole('region', { name: 'Info' })).toHaveCount(0)

        state.failing = false
        await failure.getByRole('button', { name: 'Try again' }).click()

        await expect(page.getByRole('region', { name: 'Info' }).getByLabel('Name')).toHaveText('Books API')
        await expect(page.getByRole('alert')).toHaveCount(0)
    })

    test('a failed reload keeps the service and says that its data is old', async ({ page }) => {
        const state = await failServiceRequest(page)
        state.failing = false
        await page.goto(`${booksApi}?refresh=1`)
        await expect(page.getByRole('table', { name: 'Paths' })).toBeVisible()

        state.failing = true

        const failure = page.getByRole('alert')
        await expect(failure).toContainText('The service below shows the data of the last successful load.')
        await expect(page.getByRole('region', { name: 'Info' }).getByLabel('Name')).toHaveText('Books API')
        await expect(page.getByRole('table', { name: 'Paths' })).toBeVisible()

        state.failing = false
        await failure.getByRole('button', { name: 'Try again' }).click()
        await expect(page.getByRole('alert')).toHaveCount(0)
    })
})
