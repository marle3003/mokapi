import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { HttpOperationModel, HttpWebhookCallsModel, HttpWebhooksModel } from '../../models/http'
import { pauseClock } from '../../helpers/clock'

// The calls of the Petstore webhooks of the mock (e2e/mocks/http.ts), newest first
const rejected = 'ee000003-0000-4000-8000-000000000003' // PUT petUpdated: 500, not defined in the spec
const unreachable = 'ee000002-0000-4000-8000-000000000002' // POST newPet: no response
const delivered = 'ee000001-0000-4000-8000-000000000001' // POST newPet: 200

const petstore = '/dashboard/http/services/Swagger%20Petstore'

// The newest call of the Petstore, served on top of the list once `arrive()` was called.
const arrivingCall = {
    id: 'ee000004-0000-4000-8000-000000000004',
    traits: { namespace: 'http', name: 'Swagger Petstore', webhook: 'newPet', method: 'POST' },
    time: '2023-02-14T11:05:00.000000+01:00',
    data: {
        request: { method: 'POST', url: 'http://127.0.0.1:18081/pets?source=mokapi' },
        response: { statusCode: 200, headers: {}, size: 0 },
        duration: 31
    }
}

async function serveArrivingCall(page: Page) {
    let arrived = false
    let loads = 0
    await page.route('**/api/events?*', async route => {
        loads++
        const response = await route.fetch()
        if (!arrived) {
            return route.fulfill({ response })
        }
        const body = await response.json()
        return route.fulfill({ response, json: { ...body, items: [arrivingCall, ...body.items], total: body.total + 1 } })
    })
    return {
        arrive: () => { arrived = true },
        loads: () => loads,
    }
}

test.describe('HTTP webhooks: tab', () => {
    test('an API with webhooks has a Webhooks tab after Paths, one without has none', async ({ page }) => {
        const { tab } = new HttpWebhooksModel(page)
        await page.goto(petstore)

        await expect(page.getByRole('tab')).toHaveText(['Paths 4', 'Webhooks', 'Requests', 'Servers', 'Configs'])

        await page.goto('/dashboard/http/services/Books%20API')

        await expect(page.getByRole('tab', { name: 'Paths' })).toBeVisible()
        await expect(tab).toHaveCount(0)
    })

    test('an API with only webhooks shows Paths 0 and says it has no paths', async ({ page }) => {
        // the API leaves the list of paths out of the JSON when the specification has none
        await page.route(/\/api\/services\/http\/Swagger%20Petstore$/, async route => {
            const service = await (await route.fetch()).json()
            delete service.paths
            await route.fulfill({ json: service })
        })
        await page.goto(petstore)

        await expect(page.getByRole('tab')).toHaveText(['Paths 0', 'Webhooks', 'Requests', 'Servers', 'Configs'])
        await expect(page.getByRole('heading', { name: 'No paths' })).toBeVisible()
        await expect(page.getByRole('table')).toHaveCount(0)
    })

    test('lists the webhooks sorted by name with methods in a fixed order and the summary', async ({ page }) => {
        const webhooks = new HttpWebhooksModel(page)
        await page.goto(petstore)

        await webhooks.tab.click()

        await expect(page).toHaveURL(/#tab-webhooks$/)
        await expect(webhooks.rows).toHaveCount(3)
        await expect(webhooks.cell(webhooks.rows.nth(0), 'Webhook')).toHaveText('inventoryLow')
        await expect(webhooks.cell(webhooks.rows.nth(1), 'Webhook')).toHaveText('newPet')
        await expect(webhooks.cell(webhooks.rows.nth(1), 'Summary')).toHaveText('A new pet is in the store')
        await expect(webhooks.cell(webhooks.rows.nth(2), 'Webhook')).toHaveText('petUpdated')
        await expect(webhooks.cell(webhooks.rows.nth(2), 'Operations')).toHaveText('POST PUT')
        await expect(webhooks.cell(webhooks.rows.nth(2), 'Summary')).toHaveText('A pet changed in the store')
    })

    test('lists the latest webhook calls of the API below the webhooks', async ({ page }) => {
        const { tab, calls } = new HttpWebhooksModel(page)
        await page.goto(petstore)

        await tab.click()

        await expect(calls.rows).toHaveCount(3)
        const [first, second, third] = [calls.row(rejected), calls.row(unreachable), calls.row(delivered)]
        await expect(calls.rows).toHaveText([/petUpdated/, /newPet/, /newPet/])
        await expect(calls.cell(first, 'Method')).toHaveText('PUT')
        await expect(calls.cell(first, 'URL')).toHaveText('http://127.0.0.1:18081/pets/updated')
        await expect(calls.cell(first, 'Status Code')).toHaveText('500 Internal Server Error')
        await expect(calls.cell(second, 'Status Code')).toHaveText('failed')
        await expect(calls.cell(third, 'Status Code')).toHaveText('200 OK')
        await expect(calls.cell(third, 'Duration')).toContainText('27')
    })

    test('a click on a webhook call opens its details beside the list', async ({ page }) => {
        const { tab, calls } = new HttpWebhooksModel(page)
        await page.goto(petstore)
        await tab.click()

        await calls.cell(calls.row(delivered), 'Time').click()

        await expect(calls.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`\\?request=${delivered}#tab-webhooks$`))
        await expect(calls.panel.element).toContainText('POST')
        await expect(calls.panel.element).toContainText('http://127.0.0.1:18081/pets?source=mokapi')
    })
})

test.describe('HTTP webhooks: Pause', () => {
    test('Pause stops reloading and shows Paused', async ({ page }) => {
        const { calls } = new HttpWebhooksModel(page)
        const events = await serveArrivingCall(page)
        // The log reloads every second (?refresh=1). The clock stays paused after the page has loaded,
        // so only runFor() lets a reload happen.
        await page.clock.install()
        await page.goto(`${petstore}?refresh=1#tab-webhooks`)
        await expect(calls.rows).toHaveCount(3)
        await pauseClock(page)
        await expect(calls.paused).toHaveCount(0)

        await calls.pause.click()

        await expect(calls.paused).toBeVisible()
        await expect(calls.resume).toBeVisible()
        await expect(calls.pause).toHaveCount(0)
        const before = events.loads()
        events.arrive()
        await page.clock.runFor(3000)
        expect(events.loads()).toBe(before)
        await expect(calls.rows).toHaveCount(3)
    })
})

test.describe('HTTP webhooks: detail view', () => {
    test('a click on a webhook opens its operation with parameters, request body and responses', async ({ page }) => {
        const webhooks = new HttpWebhooksModel(page)
        await page.goto(petstore + '#tab-webhooks')

        await webhooks.cell(webhooks.rows.nth(1), 'Webhook').getByRole('link', { name: 'newPet' }).click()

        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Swagger%20Petstore\/webhooks\/newPet\/post$/)
        const operation = new HttpOperationModel(page.getByTestId('http-operation'))
        await expect(operation.operation).toHaveText('POST')
        await expect(page.getByTestId('webhook')).toHaveText('newPet')
        await expect(operation.operationId).toHaveText('newPet')
        await expect(operation.summary).toHaveText('Notify about the new pet')

        await test.step('parameters and request body', async () => {
            await expect(operation.request.getByText('Information about the new pet')).toBeVisible()
            await expect(operation.parameters.getByRole('cell', { name: 'X-Signature' })).toBeVisible()
        })

        await test.step('responses', async () => {
            await expect(operation.response.getByRole('button', { name: '200 OK' })).toHaveAttribute('aria-pressed', 'true')
            await expect(operation.response.getByLabel('Response body description')).toHaveText('The receiver accepted the notification')
        })
    })

    test('has the flat header of a path: the webhook as title with its method, no card around the view', async ({ page }) => {
        await page.goto(petstore + '/webhooks/newPet/post')

        const view = page.getByTestId('http-operation')
        await expect(view.getByRole('heading', { level: 1 })).toHaveText('newPet')
        await expect(view.getByTestId('operation')).toHaveText('POST')
        await expect(view.locator('.card:not(.modal *)')).toHaveCount(0)
        await expect(view.getByTestId('summary')).toHaveText('Notify about the new pet')
    })

    test('shows the operation of the method in the address', async ({ page }) => {
        await page.goto(petstore + '/webhooks/petUpdated/put')

        const operation = new HttpOperationModel(page.getByTestId('http-operation'))
        await expect(operation.operation).toHaveText('PUT')
        await expect(operation.operationId).toHaveText('petUpdatedPut')
    })

    test('the breadcrumb leads back to the Webhooks tab', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(petstore + '/webhooks/newPet/post')

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Swagger Petstore', 'Webhooks', 'newPet', 'POST'])
        await expect(breadcrumb.getByRole('link', { name: 'Webhooks' })).toHaveAttribute('href', `${petstore}#tab-webhooks`)

        await breadcrumb.getByRole('link', { name: 'Webhooks' }).click()

        await expect(page).toHaveURL(/#tab-webhooks$/)
        await expect(new HttpWebhooksModel(page).table).toBeVisible()
    })

    test('shows only the calls of this webhook, without a Webhook column', async ({ page }) => {
        const calls = new HttpWebhookCallsModel(page, { webhookColumn: false })
        await page.goto(petstore + '/webhooks/newPet/post')

        await expect(calls.rows).toHaveCount(2)
        await expect(calls.table.getByRole('columnheader')).toHaveText(['Method', 'URL', 'Status Code', 'Time', 'Duration'])
        await expect(calls.cell(calls.row(unreachable), 'Status Code')).toHaveText('failed')
        await expect(calls.cell(calls.row(delivered), 'Status Code')).toHaveText('200 OK')
        await expect(calls.row(rejected)).toHaveCount(0)
    })

    test('a webhook that does not exist shows a message', async ({ page }) => {
        await page.goto(petstore + '/webhooks/unknown/post')

        await expect(page.getByText("Webhook 'unknown' not found")).toBeVisible()
    })
})

test.describe('HTTP webhooks: call details', () => {
    const scriptFile = 'foo.json' // the config of the mock script

    test('a call without response shows the error, the script and no Client IP', async ({ page }) => {
        await page.goto(`/dashboard/http/requests/${unreachable}`)

        await expect(page.getByTestId('error')).toContainText('connection refused')
        const script = page.getByRole('link', { name: scriptFile })
        await expect(script).toHaveAttribute('href', /\/dashboard\/config\/b6fea8ac-56c7-4e73-a9c0-6887640bdca8$/)
        await expect(page.getByText('Client IP')).toHaveCount(0)
        await expect(page.getByRole('region', { name: 'Response' })).toContainText('No response was received.')
        await expect(page.getByRole('region', { name: 'Request' })).toContainText('source')
    })

    test('a call links the webhook instead of path and API', async ({ page }) => {
        await page.goto(`/dashboard/http/requests/${delivered}`)

        const webhook = page.getByRole('link', { name: 'POST newPet' })
        await expect(webhook).toHaveAttribute('href', `${petstore}/webhooks/newPet/post`)
        await expect(page.getByText('Operation', { exact: true })).toHaveCount(0)
        await expect(page.getByTestId('error')).toHaveCount(0)
    })

    test('a call with a response that does not match the spec shows both', async ({ page }) => {
        await page.goto(`/dashboard/http/requests/${rejected}`)

        await expect(page.getByTestId('error')).toContainText('response status code 500 is not defined in the webhook petUpdated')
        await expect(page.getByRole('region', { name: 'Response' })).toContainText('internal error')
    })

    test('the panel of the list shows script and error and follows the full view', async ({ page }) => {
        const { tab, calls } = new HttpWebhooksModel(page)
        await page.goto(petstore)
        await tab.click()

        await calls.cell(calls.row(unreachable), 'Time').click()

        await expect(calls.panel.element.getByRole('link', { name: scriptFile })).toBeVisible()
        await expect(calls.panel.element).toContainText('connection refused')
        await calls.panel.tab('Response').click()
        await expect(calls.panel.element).toContainText('No response was received.')
        await calls.panel.fullDetails.click()
        await expect(page).toHaveURL(new RegExp(`/dashboard/http/requests/${unreachable}$`))
    })
})
