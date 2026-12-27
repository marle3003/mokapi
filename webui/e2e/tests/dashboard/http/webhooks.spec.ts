import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'
import { HttpOperationModel, HttpWebhookCallsModel, HttpWebhooksModel } from '../../models/http'
import { pauseClock } from '../../helpers/clock'

// The calls of the Petstore webhooks of the mock (e2e/mocks/http.ts), newest first
const rejected = 'ee000003-0000-4000-8000-000000000003' // PUT petUpdated: 500, not defined in the spec
const unreachable = 'ee000002-0000-4000-8000-000000000002' // POST newPet: no response
const delivered = 'ee000001-0000-4000-8000-000000000001' // POST newPet: 200

const petstore = '/dashboard/http/services/Swagger%20Petstore'
const withCall = (id: string) => `${petstore}?request=${id}#tab-webhooks`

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

// The tab Webhooks is a list of the webhooks and a log of their calls. A click on a call shows the calls of all webhooks on the left
// and the call on the right. Escape, Back and the button `← Webhooks` lead to the list again, with the calls on the right.
// The generic behavior of a log on the left (keys, paging, x on the chip) is tested in `http/log-detail.spec.ts`.
test.describe('HTTP webhooks: calls in the frame', () => {
    const inWebhook = `${petstore}/webhooks/newPet/post`
    const historyLength = (page: Page) => page.evaluate(() => history.length)

    test('a click on a call on the right shows all calls on the left, without a chip, and the call on the right', async ({ page }) => {
        const { tab, calls, leftCalls } = new HttpWebhooksModel(page)
        const list = new EntryListModel(page, 'webhooks')
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        await page.goto(petstore)
        await tab.click()
        await expect(calls.rows).toHaveCount(3)
        const before = await historyLength(page)

        await calls.cell(calls.row(delivered), 'Time').click()

        await expect(page).toHaveURL(new RegExp(`\\?request=${delivered}#tab-webhooks$`))
        expect(await historyLength(page)).toBe(before + 1)
        await expect(tab).toHaveAttribute('aria-selected', 'true')
        await expect(list.links).toHaveCount(0)
        await expect(leftCalls.rows).toHaveCount(3)
        await expect(leftCalls.entryChip).toHaveCount(0)
        await expect(leftCalls.selectedRow).toHaveCount(1)
        await expect(leftCalls.row(delivered)).toHaveAttribute('aria-selected', 'true')
        await expect(sides.right.locator('.log-detail-panel')).toBeVisible()
        await expect(leftCalls.panel.element).toContainText('http://127.0.0.1:18081/pets?source=mokapi')
        await expect(calls.table).toBeHidden()
    })

    test('the status column of the calls on the left is as narrow as their codes, so that the URL or the reason keeps the room', async ({ page }) => {
        const { leftCalls } = new HttpWebhooksModel(page)
        await page.goto(withCall(delivered))
        await expect(leftCalls.rows).toHaveCount(3)

        const widths = await leftCalls.rows.locator('.log-status').evaluateAll(cells => cells.map(cell => cell.getBoundingClientRect().width))

        // the header of the column that has room for two words such as "EntryAlready" is for statuses that wrap
        for (const width of widths) {
            expect(width).toBeLessThan(72)
        }
    })

    test('Escape, Back and the button back lead to the list with the calls on the right', async ({ page }) => {
        const { tab, calls, leftCalls } = new HttpWebhooksModel(page)
        const list = new EntryListModel(page, 'webhooks')
        await page.goto(petstore)
        await tab.click()
        await calls.cell(calls.row(delivered), 'Time').click()
        await expect(page).toHaveURL(/\?request=/)

        await test.step('Escape', async () => {
            await page.keyboard.press('Escape')

            await expect(page).toHaveURL(/#tab-webhooks$/)
            await expect(list.links).toHaveCount(3)
            await expect(calls.rows).toHaveCount(3)
        })

        await test.step('Back', async () => {
            await calls.cell(calls.row(delivered), 'Time').click()
            await expect(page).toHaveURL(/\?request=/)

            await page.goBack()

            await expect(page).toHaveURL(/#tab-webhooks$/)
            await expect(list.links).toHaveCount(3)
        })

        await test.step('the button back above the call in a wide window', async () => {
            await calls.cell(calls.row(delivered), 'Time').click()
            await expect(page).toHaveURL(/\?request=/)
            const back = leftCalls.panel.element.getByRole('button', { name: 'Webhooks' })
            await expect(back).toBeVisible()
            await expect(leftCalls.panel.closeButton).toBeHidden()

            await back.click()

            await expect(page).toHaveURL(/\/Swagger%20Petstore#tab-webhooks$/)
            await expect(list.links).toHaveCount(3)
            await expect(calls.rows).toHaveCount(3)
            await expect(leftCalls.panel.element).toHaveCount(0)
        })
    })

    test('the list keeps its filter and its focus while a call is open', async ({ page }) => {
        const { tab, calls } = new HttpWebhooksModel(page)
        const list = new EntryListModel(page, 'webhooks')
        await page.goto(petstore)
        await tab.click()
        await list.filter.fill('pet')
        await expect(list.links).toHaveText(['newPet', 'petUpdated'])
        await list.entry('petUpdated').focus()

        await calls.cell(calls.row(delivered), 'Time').click()
        await expect(list.links).toHaveCount(0)
        await page.keyboard.press('Escape')

        await expect(list.filter).toHaveValue('pet')
        await expect(list.links).toHaveText(['newPet', 'petUpdated'])
        await expect(list.entry('petUpdated')).toBeFocused()
    })

    test('the calls of a webhook open on the left with the chip of the webhook, the button back leads to the webhook', async ({ page }) => {
        const { leftCalls } = new HttpWebhooksModel(page)
        const webhookCalls = new HttpWebhookCallsModel(page)
        await page.goto(inWebhook)
        await expect(webhookCalls.rows).toHaveCount(2)

        await webhookCalls.cell(webhookCalls.row(delivered), 'Time').click()

        await expect(page).toHaveURL(new RegExp(`/webhooks/newPet/post\\?request=${delivered}$`))
        await expect(page.getByRole('tab', { name: 'Webhooks', exact: true })).toHaveAttribute('aria-selected', 'true')
        await expect(leftCalls.entryChip).toHaveText('Webhook: POST newPet')
        await expect(leftCalls.rows).toHaveCount(2)
        await expect(leftCalls.row(rejected)).toHaveCount(0)
        const back = leftCalls.panel.element.getByRole('button', { name: 'newPet' })
        await expect(back).toBeVisible()

        await back.click()

        await expect(page).toHaveURL(new RegExp(`/webhooks/newPet/post$`))
        await expect(page.getByTestId('webhook')).toHaveText('newPet')

        await test.step('x on the chip shows the calls of all webhooks with the same call, the button back leads to the list', async () => {
            const list = new EntryListModel(page, 'webhooks')
            const { calls } = new HttpWebhooksModel(page)
            await webhookCalls.cell(webhookCalls.row(delivered), 'Time').click()
            await expect(leftCalls.rows).toHaveCount(2)

            await leftCalls.removeEntry.click()

            await expect(page).toHaveURL(new RegExp(`\\?request=${delivered}#tab-webhooks$`))
            await expect(leftCalls.entryChip).toHaveCount(0)
            await expect(leftCalls.rows).toHaveCount(3)
            await expect(leftCalls.row(delivered)).toHaveAttribute('aria-selected', 'true')
            await expect(leftCalls.panel.element.getByRole('button', { name: 'Webhooks' })).toBeVisible()

            await page.keyboard.press('Escape')

            await expect(page).toHaveURL(/#tab-webhooks$/)
            await expect(list.links).toHaveCount(3)
            await expect(calls.rows).toHaveCount(3)
        })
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

        await test.step('show the call in the full width, the button back leads to the list of the webhooks', async () => {
            const { leftCalls } = new HttpWebhooksModel(page)
            await page.goto(withCall(delivered))

            await expect(leftCalls.panel.element).toBeVisible()
            await expect(list.links).toHaveCount(0)

            await leftCalls.panel.element.getByRole('button', { name: 'Webhooks' }).click()

            await expect(list.links).toHaveCount(3)
            await expect(leftCalls.panel.element).toHaveCount(0)
        })
    })
})

// A long URL or reason is cut off where the right side is narrow, like in the rows of the other logs, instead of breaking at every
// character.
test.describe('HTTP webhooks: calls with little room', () => {
    // 560 px is the breakpoint of the container: 1400 px is on one side of it, 390 px on the other
    test('cut off a long URL or reason at 1400 px and at 390 px, the status stays', async ({ page }) => {
        const { calls } = new HttpWebhooksModel(page)

        for (const [name, viewport] of [['1400 px', { width: 1400, height: 900 }], ['390 px', { width: 390, height: 800 }]] as const) {
            await test.step(name, async () => {
                await page.setViewportSize(viewport)
                await page.goto(petstore + '#tab-webhooks')
                if (viewport.width < 760) {
                    await page.getByRole('button', { name: 'Calls', exact: true }).click()
                }
                await expect(calls.rows).toHaveCount(3)

                const failed = calls.row(rejected)
                await expect(calls.cell(failed, 'Status')).toHaveText('500')
                await expect(calls.reason(failed)).toHaveCSS('white-space', 'nowrap')
                await expect(calls.reason(failed)).toHaveCSS('text-overflow', 'ellipsis')
                await expect(calls.cell(calls.row(delivered), 'URL')).toHaveCSS('white-space', 'nowrap')
                expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(viewport.width)
            })
        }
    })
})

test.describe('HTTP webhooks: call details', () => {
    const scriptFile = 'foo.json' // the config of the mock script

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
