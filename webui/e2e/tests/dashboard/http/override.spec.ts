import dayjs from 'dayjs'
import type { Page, Route } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { HttpPathModel, HttpRequestLogModel } from '../../models/http'

// POST of the long path of the Swagger Petstore (e2e/mocks/http.ts): responses 200, 400 and default,
// and the only override of the mock, 503 after 2000 ms, set at 10:30 on 2023-02-14. The mock
// override endpoints keep no state, a test that changes it also answers the operations itself.
const path = '/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'
const operationUrl = `/dashboard/http/services/Swagger%20Petstore/paths${path}/post`
const activeSince = dayjs('2023-02-14T10:30:00+01:00').format('HH:mm')

// Without an active override the card is one line, its heading opens the form.
async function openOverride(page: Page) {
    const card = page.getByRole('region', { name: 'Override' })
    await card.getByRole('button', { name: 'Override', exact: true }).click()
    return card
}

type Override = { statusCode?: number, delay?: number, since: string } | undefined

// Answers the operations of the Petstore with the override the test holds, `responses` are added to
// the operation. The mock operations are fetched again every few seconds.
async function answerOperations(page: Page, state: { override: Override, responses?: object[] }) {
    await page.route(/\/operations\?/, async (route: Route) => {
        const response = await route.fetch()
        const operations = await response.json()
        for (const operation of operations) {
            operation.override = state.override
            operation.responses.push(...(state.responses ?? []))
        }
        await route.fulfill({ response, json: operations })
    })
}

test.describe('Override of an HTTP operation', () => {
    test.describe('Override card', () => {
        test('is one line with its heading while no override is active and opens with it', async ({ page }) => {
            await answerOperations(page, { override: undefined })
            await page.goto(operationUrl)
            const card = page.getByRole('region', { name: 'Override' })
            const heading = card.getByRole('button', { name: 'Override', exact: true })

            await expect(heading).toHaveAttribute('aria-expanded', 'false')
            await expect(card.getByLabel('Delay')).toHaveCount(0)
            expect((await card.boundingBox())!.height).toBeLessThan(60)

            await heading.click()
            await expect(heading).toHaveAttribute('aria-expanded', 'true')
            await expect(card.getByLabel('Delay')).toBeVisible()

            await heading.click()
            await expect(card.getByLabel('Delay')).toHaveCount(0)
        })

        test('is open while an override is active', async ({ page }) => {
            await page.goto(operationUrl)

            const card = page.getByRole('region', { name: 'Override' })
            await expect(card.getByRole('button', { name: 'Override', exact: true })).toHaveAttribute('aria-expanded', 'true')
            await expect(card.getByLabel('Delay')).toBeVisible()
        })

        test('an open form stays open and keeps what is typed when the operation is loaded again', async ({ page }) => {
            const state: { override: Override, responses: object[] } = { override: undefined, responses: [] }
            await answerOperations(page, state)
            await page.goto(`${operationUrl}?refresh=1`)
            const card = await openOverride(page)
            await card.getByLabel('Delay').fill('42')

            state.responses = [{ statusCode: '4XX' }]

            // the new response in the list shows that the operation was loaded again
            await expect(card.getByLabel('Status', { exact: true }).getByRole('option', { name: '4XX' })).toBeAttached()
            await expect(card.getByLabel('Delay')).toHaveValue('42')
        })

        test('shows the active override of the operation and fills the form with it', async ({ page }) => {
            await page.goto(operationUrl)

            const card = page.getByRole('region', { name: 'Override' })
            await expect(card.getByLabel('Status', { exact: true })).toHaveValue('default')
            await expect(card.getByRole('textbox', { name: 'Status code' })).toHaveValue('503')
            await expect(card.getByLabel('Delay')).toHaveValue('2000')
            await expect(card.getByText(`Active since ${activeSince} · applies after all handlers`)).toBeVisible()
            await expect(card.getByRole('button', { name: 'Remove' })).toBeEnabled()
        })

        test('lists the responses of the spec as status', async ({ page }) => {
            await page.goto(operationUrl)

            const options = page.getByRole('region', { name: 'Override' }).getByLabel('Status', { exact: true }).getByRole('option')
            await expect(options).toHaveText(['no change', '200 OK', '400 Bad Request', 'default'])
        })

        test('asks for a code only for default and ranges and validates it', async ({ page }) => {
            await answerOperations(page, { override: undefined, responses: [{ statusCode: '4XX' }] })
            await page.goto(operationUrl)
            const card = page.getByRole('region', { name: 'Override' })
            await openOverride(page)
            const code = card.getByRole('textbox', { name: 'Status code' })
            const apply = card.getByRole('button', { name: 'Apply' })

            await card.getByLabel('Status', { exact: true }).selectOption('400')
            await expect(code).toHaveCount(0)

            await card.getByLabel('Status', { exact: true }).selectOption('default')
            await expect(code).toBeVisible()
            await expect(card.getByText('Enter a status code')).toBeVisible()
            await expect(apply).toBeDisabled()

            await card.getByLabel('Status', { exact: true }).selectOption('4XX')
            await code.fill('503')
            await expect(card.getByText('The code must be between 400 and 499')).toBeVisible()
            await expect(apply).toBeDisabled()

            await code.fill('418')
            await expect(apply).toBeEnabled()
        })

        test('Apply sends the override and shows it as active afterwards', async ({ page }) => {
            const state: { override: Override } = { override: undefined }
            await answerOperations(page, state)
            await page.goto(operationUrl)
            const card = page.getByRole('region', { name: 'Override' })
            await openOverride(page)
            await expect(card.getByText('Active since')).toHaveCount(0)
            await expect(card.getByRole('button', { name: 'Remove' })).toBeDisabled()

            await card.getByLabel('Status', { exact: true }).selectOption('400')
            await card.getByLabel('Delay').fill('300')
            state.override = { statusCode: 400, delay: 300, since: '2023-02-14T10:30:00+01:00' }
            const request = page.waitForRequest(r => r.method() === 'PUT' && r.url().includes('/override'))
            await card.getByRole('button', { name: 'Apply' }).click()

            const put = await request
            expect(new URL(put.url()).searchParams.get('method')).toBe('post')
            expect(new URL(put.url()).searchParams.get('path')).toBe(path)
            expect(put.postDataJSON()).toEqual({ statusCode: 400, delay: 300 })
            await expect(card.getByText(`Active since ${activeSince}`)).toBeVisible()
            await expect(page.getByTestId('override-badge')).toBeVisible()
        })

        test('Apply with a delay only sends no status', async ({ page }) => {
            await answerOperations(page, { override: undefined })
            await page.goto(operationUrl)
            const card = page.getByRole('region', { name: 'Override' })
            await openOverride(page)

            await card.getByLabel('Delay').fill('1500')
            const request = page.waitForRequest(r => r.method() === 'PUT' && r.url().includes('/override'))
            await card.getByRole('button', { name: 'Apply' }).click()

            expect((await request).postDataJSON()).toEqual({ delay: 1500 })
        })

        test('shows the message when Mokapi rejects the override', async ({ page }) => {
            await page.route(/\/override\?/, route => route.fulfill({ status: 400, json: { message: 'status code 400 is not defined for POST ' + path } }))
            await answerOperations(page, { override: undefined })
            await page.goto(operationUrl)
            const card = page.getByRole('region', { name: 'Override' })
            await openOverride(page)

            await card.getByLabel('Status', { exact: true }).selectOption('400')
            await card.getByRole('button', { name: 'Apply' }).click()

            await expect(card.getByRole('alert')).toHaveText('status code 400 is not defined for POST ' + path)
        })

        test('Remove sends DELETE and the operation has no active override afterwards', async ({ page }) => {
            const state: { override: Override } = { override: { statusCode: 503, delay: 2000, since: '2023-02-14T10:30:00+01:00' } }
            await answerOperations(page, state)
            await page.goto(operationUrl)
            const card = page.getByRole('region', { name: 'Override' })
            await expect(card.getByText('Active since')).toBeVisible()

            state.override = undefined
            const request = page.waitForRequest(r => r.method() === 'DELETE' && r.url().includes('/override'))
            await card.getByRole('button', { name: 'Remove' }).click()

            const del = await request
            expect(new URL(del.url()).searchParams.get('method')).toBe('post')
            expect(new URL(del.url()).searchParams.get('path')).toBe(path)
            await expect(card.getByText('Active since')).toHaveCount(0)
            await expect(page.getByTestId('override-badge')).toHaveCount(0)
            await expect(card.getByLabel('Delay')).toHaveValue('')
        })
    })

    test.describe('Show as script', () => {
        test('shows the script of the form values before Apply', async ({ page }) => {
            await answerOperations(page, { override: undefined })
            await page.goto(operationUrl)
            const card = await openOverride(page)
            await card.getByLabel('Status', { exact: true }).selectOption('200')
            await card.getByLabel('Delay').fill('750')

            await card.getByRole('button', { name: 'Show as script' }).click()

            const dialog = page.getByRole('dialog', { name: 'Override as script' })
            await expect(dialog).toBeVisible()
            await expect(dialog).toContainText("app.api('Swagger Petstore').http()")
            await expect(dialog).toContainText(`.post('${path}', async (request, response) => {`)
            await expect(dialog).toContainText('await delay(750)')
            await expect(dialog).toContainText('response.rebuild(200)')
        })

        test('Copy puts the script on the clipboard', async ({ page, context }) => {
            await context.grantPermissions(['clipboard-read', 'clipboard-write'])
            await page.goto(operationUrl)
            await page.getByRole('region', { name: 'Override' }).getByRole('button', { name: 'Show as script' }).click()
            const dialog = page.getByRole('dialog', { name: 'Override as script' })

            await dialog.getByRole('button', { name: 'Copy raw content' }).click()

            const clipboard = await page.evaluate(() => navigator.clipboard.readText())
            expect(clipboard).toContain("import { app, delay } from 'mokapi'")
            expect(clipboard).toContain('response.rebuild(503)')
        })

        test('Download saves the script as a file named after the operation', async ({ page }) => {
            await page.goto(operationUrl)
            await page.getByRole('region', { name: 'Override' }).getByRole('button', { name: 'Show as script' }).click()
            const dialog = page.getByRole('dialog', { name: 'Override as script' })

            const download = page.waitForEvent('download')
            await dialog.getByRole('button', { name: 'Download raw content' }).click()

            expect((await download).suggestedFilename()).toBe('override-post-Zorem-ipsum-dolor-sit-amet-consetetur-sadipscing-elitr-sed-diam-nonumy-eirmod.js')
        })
    })

    test.describe('override badge', () => {
        test('marks the operation in the Paths table', async ({ page }) => {
            await page.goto('/dashboard/http/services/Swagger%20Petstore')
            await page.getByRole('tab', { name: 'Paths' }).click()

            const rows = page.getByRole('table', { name: 'Paths' }).getByRole('row')
            // the operations are also listed below the path, hidden unless the view is narrow
            await expect(rows.filter({ hasText: '/Zorem/ipsum' }).getByRole('link', { name: /override/ })).toBeVisible()
            await expect(rows.filter({ hasText: '/pet/findByStatus' }).getByRole('link', { name: /override/ })).toHaveCount(0)
        })

        test('marks the button of the method', async ({ page }) => {
            await page.goto(`/dashboard/http/services/Swagger%20Petstore/paths${path}`)

            const button = new HttpPathModel(page.getByTestId('http-path')).methods.first()
            await expect(button.getByText('override')).toBeVisible()
            // both badges are as high as each other, the override badge is no section of the form
            const [method, override] = await Promise.all([button.locator('.badge.post').boundingBox(), button.locator('.badge.override').boundingBox()])
            expect(override!.height).toBeCloseTo(method!.height, 0)
            expect(override!.y).toBeCloseTo(method!.y, 0)
        })

        test('marks the header of the operation', async ({ page }) => {
            await page.goto(operationUrl)

            await expect(page.getByTestId('http-operation').getByTestId('override-badge')).toHaveText('override')
        })

        test('marks the requests an override changed, not those where it was skipped', async ({ page }) => {
            await page.goto(operationUrl)

            const { rows } = new HttpRequestLogModel(page, 'Requests for POST')
            await expect(rows).toHaveCount(2)
            await expect(rows.nth(0).getByText('override')).toBeVisible()
            await expect(rows.nth(1).getByText('override')).toHaveCount(0)
        })

        test('the request shows what the override did, or that it was not applied', async ({ page }) => {
            await page.goto(operationUrl)
            const log = new HttpRequestLogModel(page, 'Requests for POST')

            await log.cell(log.rows.nth(0), 'Time').click()
            await expect(log.panel.element.getByTestId('override')).toHaveText('503 after 2000 ms')

            await log.cell(log.rows.nth(1), 'Time').click()
            await expect(log.panel.element.getByTestId('override')).toHaveText('not applied: a handler started a stream')
        })
    })
    test.describe('trace', () => {
        const overriddenId = '0e000020-0000-4000-8000-000000000002'
        const skippedId = '0e000010-0000-4000-8000-000000000001'

        test('the Trace tab shows the Override between Handler and Response with its changes', async ({ page }) => {
            await page.goto(operationUrl)
            const log = new HttpRequestLogModel(page, 'Requests for POST')

            await log.cell(log.rows.nth(0), 'Time').click()
            await log.panel.tab('Trace').click()

            const steps = log.panel.content.getByRole('list', { name: 'Trace' }).locator('> li')
            await expect(steps).toHaveCount(8)
            await expect(steps.nth(5)).toContainText('Handler')
            await expect(steps.nth(6)).toContainText('Override')
            await expect(steps.nth(6)).toContainText('503 after 2000 ms')
            await expect(steps.nth(6)).toContainText('statusCode 404 → 503')
            await expect(steps.nth(6)).toContainText('data: 1 change')
            await expect(steps.nth(6).getByLabel('Response changes')).toHaveCount(0)
            await expect(steps.nth(7)).toContainText('Response')
        })

        test('the full view shows the response before and after the override as a diff', async ({ page }) => {
            await page.goto(`/dashboard/http/requests/${overriddenId}`)

            const override = page.getByRole('region', { name: 'Trace' }).locator('li[data-kind="override"]')
            const diff = override.getByLabel('Response changes')
            await expect(diff).toContainText('"statusCode": 404')
            await expect(diff).toContainText('"statusCode": 503')
            await expect(override.getByRole('button')).toHaveCount(0)
        })

        test('a request where a handler started a stream says the override was not applied', async ({ page }) => {
            await page.goto(`/dashboard/http/requests/${skippedId}`)

            const override = page.getByRole('region', { name: 'Trace' }).locator('li[data-kind="override"]')
            await expect(override).toContainText('not applied: a handler started a stream')
            await expect(override.getByLabel('Response changes')).toHaveCount(0)
        })
    })
})
