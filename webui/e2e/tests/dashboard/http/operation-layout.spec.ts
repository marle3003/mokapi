import type { Locator, Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'

interface Operation {
    path: string
    method: string
    requestBody?: unknown
    responses?: { statusCode: number | string, contents?: unknown[] }[]
}

// every operation of the HTTP APIs of the mock dashboard API
async function allOperations(page: Page) {
    const services: { name: string, type: string }[] = await (await page.request.get('/api/services')).json()
    const result: { service: string, operation: Operation }[] = []
    for (const service of services.filter(s => s.type === 'http')) {
        const operations: Operation[] = await (await page.request.get(`/api/services/http/${encodeURIComponent(service.name)}/operations`)).json()
        result.push(...operations.map(operation => ({ service: service.name, operation })))
    }
    return result
}

function urlOf(service: string, { path, method }: Operation) {
    return `/dashboard/http/services/${encodeURIComponent(service)}/paths${path.split('/').map(encodeURIComponent).join('/')}/${method}`
}

async function top(schema: Locator) {
    return (await schema.boundingBox())!.y
}

test.describe('Request body and response of an operation', () => {
    // side by side needs 700 px for the path view: the room beside the list of the paths
    test.use({ viewport: { width: 1600, height: 900 } })

    test('start at the same height for every method and status code of the mock APIs', async ({ page }) => {
        test.setTimeout(240_000)
        const operations = await allOperations(page)
        expect(operations.length).toBeGreaterThan(10)
        let schemasCompared = 0

        for (const { service, operation } of operations) {
            await page.goto(urlOf(service, operation))
            const request = page.getByRole('region', { name: 'Request body' })
            const response = page.getByRole('region', { name: 'Response', exact: true })
            await expect(request).toBeVisible()

            for (const { statusCode, contents } of operation.responses?.length ? operation.responses : [{ statusCode: '', contents: undefined }]) {
                if (statusCode !== '') {
                    await response.getByRole('button', { name: new RegExp(`^${statusCode}`) }).click()
                }
                const where = `${operation.method} ${operation.path} ${statusCode}`
                // where the schemas are, also when one of the sides has none
                expect(await top(response.locator('.io-schema')), where).toBeCloseTo(await top(request.locator('.io-schema')), 0)
                if (operation.requestBody && contents?.length) {
                    await expect(response.locator('.source-view')).toBeVisible()
                    expect(await top(response.locator('.source-view')), where).toBeCloseTo(await top(request.locator('.source-view')), 0)
                    schemasCompared++
                }
            }
        }
        expect(schemasCompared).toBeGreaterThan(1)
    })

    test('start at the same height when the description of one of them is longer', async ({ page }) => {
        const url = '/dashboard/http/services/Books%20API/paths/books/post'
        await page.route('**/api/services/http/Books%20API/operations**', async route => {
            const operations: Operation[] = await (await route.fetch()).json()
            const long = 'A long description that wraps over several lines. '.repeat(12)
            for (const operation of operations) {
                if (operation.requestBody) {
                    (operation.requestBody as { description: string }).description = long
                }
            }
            await route.fulfill({ json: operations })
        })
        await page.goto(url)

        const request = page.getByRole('region', { name: 'Request body' })
        const response = page.getByRole('region', { name: 'Response', exact: true })
        await expect(request.getByText('A long description')).toBeVisible()
        // the description needs many lines, the response only one
        expect((await request.locator('.io-description').boundingBox())!.height).toBeGreaterThan(80)
        expect(await top(response.locator('.source-view'))).toBeCloseTo(await top(request.locator('.source-view')), 0)
    })

    test('show the status codes in the row of the title Response', async ({ page }) => {
        await page.goto('/dashboard/http/services/Books%20API/paths/books/post')

        const response = page.getByRole('region', { name: 'Response', exact: true })
        const title = (await response.getByRole('heading', { name: 'Response' }).boundingBox())!
        const button = (await response.getByRole('button', { name: /^201/ }).boundingBox())!
        expect(Math.abs((title.y + title.height / 2) - (button.y + button.height / 2))).toBeLessThan(6)
        await expect(response.getByRole('button', { name: /^201/ })).toHaveAttribute('aria-pressed', 'true')
    })
})

test.describe('Sections of an operation', () => {
    test.use({ viewport: { width: 1400, height: 900 } })

    const petstore = '/dashboard/http/services/Swagger%20Petstore/paths'
    const response = (page: Page) => page.getByRole('region', { name: 'Response', exact: true })
    const request = (page: Page) => page.getByRole('region', { name: 'Request body' })

    test('are Parameters, Security, Request body and Response with their tables', async ({ page }) => {
        await page.goto(`${petstore}/pet/post`)

        await expect(page.getByTestId('http-operation').getByRole('heading', { level: 2 })).toHaveText(['Parameters', 'Security', 'Request body', 'Response', 'Override', 'Requests for POST'])
        await expect(page.getByRole('region', { name: 'Parameters' }).getByRole('cell', { name: '$format' })).toBeVisible()
        await expect(page.getByRole('region', { name: 'Security' }).getByRole('tab', { name: 'foo (apiKey)' }).first()).toBeVisible()
        await expect(request(page).getByLabel('Required')).toHaveText('true')
    })

    test('lists the security schemes flat and shows the details of the picked one', async ({ page }) => {
        await page.goto(`${petstore}/pet/post`)
        const security = page.getByRole('region', { name: 'Security' })

        const list = security.locator('#security-list')
        await expect(list).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
        await expect(list.locator('li').first()).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
        await expect(list.locator('li').first()).toHaveCSS('border-top-width', '0px')
        await expect(security.getByText('X-API-Key').first()).toBeVisible()

        await security.getByRole('tab', { name: 'bearerAuth (http)' }).click()

        await expect(security.getByText('JWT')).toBeVisible()
        await expect(security.getByText('X-API-Key').first()).toBeHidden()
    })

    test('a method without parameters, security and request body looks complete', async ({ page }) => {
        await page.goto('/dashboard/http/services/Books%20API/paths/books/get')

        await expect(page.getByRole('region', { name: 'Parameters' }).getByText('This method has no parameters.')).toBeVisible()
        await expect(page.getByRole('region', { name: 'Security' })).toHaveCount(0)
        await expect(request(page).getByText('This method has no request body.')).toBeVisible()
        await expect(response(page).getByRole('button', { name: /^200/ })).toHaveAttribute('aria-pressed', 'true')
        await expect(response(page).locator('.source-view')).toBeVisible()
    })

    test('a response without a body says so and shows its headers below', async ({ page }) => {
        await page.goto(`${petstore}/pet/post`)

        await response(page).getByRole('button', { name: /^400/ }).click()

        await expect(response(page).getByText('This response has no body.')).toBeVisible()
        await expect(response(page).locator('.io-schema .source-view')).toHaveCount(0)
        await expect(response(page).getByRole('heading', { name: 'Headers' })).toBeVisible()
        await expect(response(page).getByRole('cell', { name: 'petId' })).toBeVisible()
    })

    test('a response without a body and headers shows no headers', async ({ page }) => {
        await page.goto(`${petstore}/pet/%7BpetId%7D/delete`)

        await expect(response(page).getByText('This response has no body.')).toBeVisible()
        await expect(response(page).getByRole('heading', { name: 'Headers' })).toHaveCount(0)
    })

    test('a path without operations says so', async ({ page }) => {
        await page.route(/\/api\/services\/http\/Books%20API$/, async route => {
            const service = await (await route.fetch()).json()
            service.paths.push({ path: '/empty', status: 'valid', operations: [] })
            await route.fulfill({ json: service })
        })
        await page.goto('/dashboard/http/services/Books%20API/paths/empty')

        await expect(page.getByTestId('path')).toHaveText('/empty')
        await expect(page.getByText('This path has no operations.')).toBeVisible()
        await expect(page.getByRole('group', { name: 'Method' })).toHaveCount(0)
    })

    test('the details of a parameter and of a header open in a dialog', async ({ page }) => {
        await page.goto(`${petstore}/pet/post`)

        await page.getByRole('region', { name: 'Parameters' }).getByRole('cell', { name: '$format' }).click()
        await expect(page.getByRole('dialog', { name: 'Parameter Details' })).toBeVisible()
        await page.keyboard.press('Escape', { delay: 500 })
        await page.keyboard.press('Escape', { delay: 500 })
        await expect(page.getByRole('dialog')).toHaveCount(0)

        await response(page).getByRole('button', { name: /^400/ }).click()
        await response(page).getByRole('cell', { name: 'petId' }).click()
        await expect(page.getByRole('dialog').getByText('Status values that need to be considered for filter').first()).toBeVisible()
    })
})

test.describe('Errors of the specification in the path view', () => {
    test('are listed below the title and mark the method that has them', async ({ page }) => {
        await page.goto('/dashboard/http/services/Books%20API/paths/users')

        const errors = page.getByRole('region', { name: 'Errors' })
        await expect(errors.getByRole('cell', { name: 'An example error message for this operation' })).toBeVisible()
        const title = (await page.getByTestId('path').boundingBox())!
        expect((await errors.boundingBox())!.y).toBeGreaterThan(title.y)
        const get = page.getByRole('group', { name: 'Method' }).getByRole('button', { name: /^GET/ })
        await expect(get.getByText('invalid')).toBeVisible()
        await expect(get).toHaveAttribute('title', 'An example error message for this operation')
    })

    test('are not shown for a path without them', async ({ page }) => {
        await page.goto('/dashboard/http/services/Books%20API/paths/books')

        await expect(page.getByRole('region', { name: 'Errors' })).toHaveCount(0)
        await expect(page.getByTestId('button-invalid')).toHaveCount(0)
    })
})
