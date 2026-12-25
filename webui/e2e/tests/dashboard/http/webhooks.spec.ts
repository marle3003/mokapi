import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'
import { HttpOperationModel, HttpWebhookCallsModel, HttpWebhooksModel } from '../../models/http'
import { pauseClock } from '../../helpers/clock'

// The calls of the Petstore webhooks of the mock (e2e/mocks/http.ts), newest first
const rejected = 'ee000003-0000-4000-8000-000000000003' // PUT petUpdated: 500, not defined in the spec
const unreachable = 'ee000002-0000-4000-8000-000000000002' // POST newPet: no response
const delivered = 'ee000001-0000-4000-8000-000000000001' // POST newPet: 200

const petstore = '/dashboard/http/services/Swagger%20Petstore'

// Room for both sides, and for all columns of the calls on the right: the table hides its Duration below 760 px, and the
// right side of a window of 1600 px has 736 px
test.use({ viewport: { width: 1920, height: 1000 } })
const withRoom = (room: number) => ({ width: room + 56 + 280, height: 800 })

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
        await expect(new EntryListModel(page).links).toHaveCount(0)
    })

    test('lists the webhooks sorted by name, one line each, without method badges, the summary as tooltip', async ({ page }) => {
        const webhooks = new HttpWebhooksModel(page)
        const list = new EntryListModel(page, 'webhooks')
        await page.goto(petstore)

        await webhooks.tab.click()

        await expect(page).toHaveURL(/#tab-webhooks$/)
        await expect(list.links).toHaveText(['inventoryLow', 'newPet', 'petUpdated'])
        await expect(list.region.locator('.badge, table')).toHaveCount(0)
        await expect(list.entry('newPet').locator('..')).toHaveAttribute('title', 'A new pet is in the store')
        await expect(list.entry('petUpdated').locator('..')).toHaveAttribute('title', 'A pet changed in the store')
    })

    test('filters the webhooks by name', async ({ page }) => {
        const list = new EntryListModel(page, 'webhooks')
        await page.goto(petstore + '#tab-webhooks')

        await list.filter.fill('upd')

        await expect(list.links).toHaveText(['petUpdated'])

        await list.filter.fill('nothing like it')

        await expect(list.region.getByText('No match for "nothing like it"')).toBeVisible()
    })

    test('shows the latest webhook calls of the API on the right while no webhook is selected', async ({ page }) => {
        const { tab, calls } = new HttpWebhooksModel(page)
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        await page.goto(petstore)

        await tab.click()

        await expect(sides.right).toHaveAccessibleName('Calls')
        await expect(calls.rows).toHaveCount(3)
        await expect(sides.right.getByTestId('service-version')).toHaveCount(0)
        const [first, second, third] = [calls.row(rejected), calls.row(unreachable), calls.row(delivered)]
        await expect(calls.rows).toHaveText([/petUpdated/, /newPet/, /newPet/])
        await expect(calls.cell(first, 'Method')).toHaveText('PUT')
        await expect(calls.cell(first, 'URL')).toHaveText('http://127.0.0.1:18081/pets/updated')
        await expect(calls.cell(first, 'Status Code')).toHaveText('500 Internal Server Error')
        await expect(calls.cell(second, 'Status Code')).toHaveText('failed')
        await expect(calls.cell(third, 'Status Code')).toHaveText('200 OK')
        await expect(calls.cell(third, 'Duration')).toContainText('27')
    })

    test('shows the overview of the service for its name, while a webhook is selected and while the calls are shown', async ({ page }) => {
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        const { calls } = new HttpWebhooksModel(page)
        await page.goto(petstore + '/webhooks/newPet/post')
        await expect(page.getByTestId('webhook')).toHaveText('newPet')

        await sides.left.getByTestId('service-name').click()

        await expect(page.getByTestId('webhook')).toHaveCount(0)
        await expect(sides.right).toHaveAccessibleName('Overview')
        await expect(sides.right.getByTestId('service-version')).toHaveText('1.0.6')
        await expect(calls.rows).toHaveCount(0)

        await page.getByRole('tab', { name: 'Webhooks', exact: true }).click()
        await expect(calls.rows).toHaveCount(3)

        await sides.left.getByTestId('service-name').click()

        await expect(sides.right.getByTestId('service-version')).toHaveText('1.0.6')
        await expect(calls.rows).toHaveCount(0)
    })

    test('a click on the tab Webhooks, which is the open one, leads from the overview back to the calls', async ({ page }) => {
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        const { tab, calls } = new HttpWebhooksModel(page)
        await page.goto(petstore + '#tab-webhooks')
        await sides.left.getByTestId('service-name').click()
        await expect(sides.right).toHaveAccessibleName('Overview')

        await tab.click()

        await expect(sides.right).toHaveAccessibleName('Calls')
        await expect(calls.rows).toHaveCount(3)
    })

    test('a click on a webhook call opens its details over the right side, the list stays', async ({ page }) => {
        const { tab, calls } = new HttpWebhooksModel(page)
        const list = new EntryListModel(page, 'webhooks')
        await page.goto(petstore)
        await tab.click()

        await calls.cell(calls.row(delivered), 'Time').click()

        await expect(list.links).toHaveCount(3)
        await expect(calls.table).toBeHidden()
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
    const methodButtons = (page: Page) => page.getByRole('group', { name: 'Method' }).getByRole('button')

    test('a click on a webhook shows its operation on the right, the list stays and marks it', async ({ page }) => {
        const list = new EntryListModel(page, 'webhooks')
        await page.goto(petstore + '#tab-webhooks')

        await list.entry('newPet').click()

        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Swagger%20Petstore\/webhooks\/newPet\/post$/)
        await expect(list.entry('newPet')).toHaveAttribute('aria-current', 'page')
        await expect(list.links).toHaveCount(3)
        const operation = new HttpOperationModel(page.getByTestId('http-operation'))
        await expect(methodButtons(page)).toHaveText(['POST'])
        await expect(methodButtons(page)).toHaveAttribute('aria-pressed', 'true')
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

    test('has the flat header of a path: the webhook as title with a button for its method, no card around the view', async ({ page }) => {
        await page.goto(petstore + '/webhooks/newPet/post')

        const view = page.getByTestId('http-webhook')
        await expect(view.getByRole('heading', { level: 1 })).toHaveText('newPet')
        await expect(methodButtons(page)).toHaveText(['POST'])
        await expect(view.locator('.card:not(.modal *)')).toHaveCount(0)
        await expect(view.getByTestId('summary')).toHaveText('Notify about the new pet')
    })

    test('shows the operation of the method in the address', async ({ page }) => {
        await page.goto(petstore + '/webhooks/petUpdated/put')

        const operation = new HttpOperationModel(page.getByTestId('http-operation'))
        await expect(methodButtons(page).filter({ hasText: 'PUT' })).toHaveAttribute('aria-pressed', 'true')
        await expect(operation.operationId).toHaveText('petUpdatedPut')
    })

    test('has a button for each method of a webhook with several, a click shows the other one in the same view', async ({ page }) => {
        const list = new EntryListModel(page, 'webhooks')
        await page.goto(petstore + '#tab-webhooks')
        await list.entry('petUpdated').click()
        const operation = new HttpOperationModel(page.getByTestId('http-operation'))
        await expect(methodButtons(page)).toHaveText([/POST/, /PUT/])
        await expect(operation.operationId).toHaveText('petUpdatedPost')

        await methodButtons(page).filter({ hasText: 'PUT' }).click()

        await expect(page).toHaveURL(/\/webhooks\/petUpdated\/put$/)
        await expect(operation.operationId).toHaveText('petUpdatedPut')
        await expect(methodButtons(page).filter({ hasText: 'PUT' })).toHaveAttribute('aria-pressed', 'true')
        await expect(list.entry('petUpdated')).toHaveAttribute('aria-current', 'page')
        await expect(new HttpWebhookCallsModel(page, { webhookColumn: false }).rows).toHaveCount(1)

        await page.goBack()

        await expect(operation.operationId).toHaveText('petUpdatedPost')
    })

    test('a click on another webhook shows its first method', async ({ page }) => {
        const list = new EntryListModel(page, 'webhooks')
        await page.goto(petstore + '/webhooks/petUpdated/put')

        await list.entry('newPet').click()

        await expect(page).toHaveURL(/\/webhooks\/newPet\/post$/)
    })

    test('has no breadcrumb, the tab Webhooks leads back to the calls', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(petstore + '/webhooks/newPet/post')

        await expect(breadcrumb).toHaveCount(0)

        await page.getByRole('tab', { name: 'Webhooks', exact: true }).click()

        await expect(page).toHaveURL(/#tab-webhooks$/)
        await expect(new HttpWebhooksModel(page).calls.rows).toHaveCount(3)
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

    test('a webhook that does not exist shows a message and the list still works', async ({ page }) => {
        const list = new EntryListModel(page, 'webhooks')
        await page.goto(petstore + '/webhooks/unknown/post')

        await expect(page.getByText("Webhook 'unknown' not found")).toBeVisible()

        await list.entry('newPet').click()

        await expect(page.getByTestId('webhook')).toHaveText('newPet')
    })

    test('a method that the webhook does not have shows a message', async ({ page }) => {
        await page.goto(petstore + '/webhooks/newPet/put')

        await expect(page.getByText("Webhook 'PUT newPet' not found")).toBeVisible()
    })
})

test.describe('HTTP webhooks: little room', () => {
    test.use({ viewport: withRoom(700) })

    test('a link Calls above the list opens the calls in the full width, a button back leads to the list', async ({ page }) => {
        const list = new EntryListModel(page, 'webhooks')
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        await page.goto(petstore + '#tab-webhooks')
        await expect(list.links).toHaveCount(3)

        await page.getByRole('button', { name: 'Calls', exact: true }).click()

        await expect(new HttpWebhooksModel(page).calls.rows).toHaveCount(3)
        await expect(list.links).toHaveCount(0)
        await sides.back.click()
        await expect(list.links).toHaveCount(3)
    })

    test('the name of the service opens the overview, not the calls', async ({ page }) => {
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        await page.goto(petstore + '#tab-webhooks')

        await sides.left.getByTestId('service-name').click()

        await expect(sides.right).toHaveAccessibleName('Overview')
        await expect(sides.right.getByTestId('service-version')).toHaveText('1.0.6')
        await expect(sides.back).toHaveText('Webhooks')
    })

    test('the tab Paths has a link Overview instead', async ({ page }) => {
        await page.goto(petstore)

        await expect(page.getByRole('button', { name: 'Overview', exact: true })).toBeVisible()
        await expect(page.getByRole('button', { name: 'Calls', exact: true })).toHaveCount(0)
    })
})

// The calls keep one line each where the right side is narrow, like the rows of the other logs: the text of the status is left
// to its tooltip and a long URL is cut off instead of breaking at every character.
test.describe('HTTP webhooks: calls with little room', () => {
    for (const [name, viewport] of [['1400 px', { width: 1400, height: 900 }], ['390 px', { width: 390, height: 800 }]] as const) {
        test(`show one line per call at ${name}`, async ({ page }) => {
            await page.setViewportSize(viewport)
            const { calls } = new HttpWebhooksModel(page)
            await page.goto(petstore + '#tab-webhooks')
            if (viewport.width < 760) {
                await page.getByRole('button', { name: 'Calls', exact: true }).click()
            }
            await expect(calls.rows).toHaveCount(3)

            const first = calls.row(rejected)
            const heights = await calls.rows.evaluateAll(rows => rows.map(row => row.getBoundingClientRect().height))
            const line = await first.getByRole('cell').first().evaluate(cell => parseFloat(getComputedStyle(cell).lineHeight))
            for (const height of heights) {
                expect(height).toBeLessThan(line * 2 + 24)
            }
            await expect(first).toContainText('500')
            await expect(first.getByTitle('500 Internal Server Error')).toBeAttached()
            await expect(first.getByRole('link')).toHaveAttribute('title', 'http://127.0.0.1:18081/pets/updated')
        })
    }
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

test.describe('HTTP webhooks: calls in a window of 390 px', () => {
    test.use({ viewport: { width: 390, height: 800 } })

    // The URL tells two calls apart (the port 18081 and 18082 of the Petstore calls). It keeps one line and is cut off, so it
    // takes the room of the time column, which is below it, and a call has two lines.
    test('give the URL the room of the time, which is below it', async ({ page }) => {
        const calls = new HttpWebhookCallsModel(page, { webhookColumn: true })
        await page.goto(petstore + '#tab-webhooks')
        await page.getByRole('button', { name: 'Calls', exact: true }).click()
        await expect(calls.rows).toHaveCount(3)

        await expect(calls.table.getByRole('columnheader', { name: 'Time' })).toHaveCount(0)
        const url = calls.row(unreachable).getByRole('link')
        // "http://127.0.0.1:18082" is about 150 px wide
        expect((await url.boundingBox())!.width).toBeGreaterThan(160)
        const time = await calls.row(unreachable).locator('td.plain-url').evaluate(td => getComputedStyle(td, '::after').content)
        expect(time).toMatch(/\d{2}:\d{2}:\d{2}/)
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
    })
})
