import dayjs from 'dayjs'
import type { Page, Route } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { HttpPathModel } from '../../models/http'

// POST of the long path of the Swagger Petstore (e2e/mocks/http.ts): responses 200, 400 and default,
// and the only override of the mock, 503 after 2000 ms, set at 10:30 on 2023-02-14. The mock
// override endpoints keep no state, a test that changes it also answers the operations itself.
const path = '/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'
const operationUrl = `/dashboard/http/services/Swagger%20Petstore/paths${path}/post`
const activeSince = dayjs('2023-02-14T10:30:00+01:00').format('HH:mm')

type Override = { statusCode?: number, delay?: number, since: string } | undefined

// Answers the operations of the Petstore with the override the test holds. The mock operations are
// fetched again every few seconds.
async function answerOperations(page: Page, state: { override: Override }) {
    await page.route(/\/operations\?/, async (route: Route) => {
        const response = await route.fetch()
        const operations = await response.json()
        for (const operation of operations) {
            operation.override = state.override
        }
        await route.fulfill({ response, json: operations })
    })
}

test.describe('Override of an HTTP operation', () => {
    test.describe('Override card', () => {
        test('Apply sends the override and shows it as active afterwards', async ({ page }) => {
            const state: { override: Override } = { override: undefined }
            await answerOperations(page, state)
            await page.goto(operationUrl)
            const card = page.getByRole('region', { name: 'Override' })
            const heading = card.getByRole('button', { name: 'Override', exact: true })

            await test.step('the card is one line with its heading while no override is active', async () => {
                await expect(heading).toHaveAttribute('aria-expanded', 'false')
                await expect(card.getByLabel('Delay')).toHaveCount(0)
                expect((await card.boundingBox())!.height).toBeLessThan(60)
            })

            await test.step('the heading opens the form', async () => {
                await heading.click()
                await expect(heading).toHaveAttribute('aria-expanded', 'true')
                await expect(card.getByLabel('Delay')).toBeVisible()
                await expect(card.getByText('Active since')).toHaveCount(0)
                await expect(card.getByRole('button', { name: 'Remove' })).toBeDisabled()
            })

            await test.step('Apply sends the override and shows it as active', async () => {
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

            await test.step('Remove sends DELETE and the operation has no active override afterwards', async () => {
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
    })

    test.describe('Show as script', () => {
        test('Copy puts the script on the clipboard', async ({ page, context }) => {
            await context.grantPermissions(['clipboard-read', 'clipboard-write'])
            await page.goto(operationUrl)
            await page.getByRole('region', { name: 'Override' }).getByRole('button', { name: 'Show as script' }).click()
            const dialog = page.getByRole('dialog', { name: 'Override as script' })

            await test.step('Copy puts the script on the clipboard', async () => {
                await dialog.getByRole('button', { name: 'Copy raw content' }).click()

                const clipboard = await page.evaluate(() => navigator.clipboard.readText())
                expect(clipboard).toContain("import { app, delay } from 'mokapi'")
                expect(clipboard).toContain('response.rebuild(503)')
            })

            await test.step('Download saves the script as a file named after the operation', async () => {
                const download = page.waitForEvent('download')
                await dialog.getByRole('button', { name: 'Download raw content' }).click()

                expect((await download).suggestedFilename()).toBe('override-post-Zorem-ipsum-dolor-sit-amet-consetetur-sadipscing-elitr-sed-diam-nonumy-eirmod.js')
            })
        })
    })

    test.describe('override badge', () => {
        test('marks the button of the method', async ({ page }) => {
            await page.goto(`/dashboard/http/services/Swagger%20Petstore/paths${path}`)

            const button = new HttpPathModel(page.getByTestId('http-path')).methods.first()
            await expect(button.getByText('override')).toBeVisible()
            // both badges are as high as each other, the override badge is no section of the form
            const [method, override] = await Promise.all([button.locator('.badge.post').boundingBox(), button.locator('.badge.override').boundingBox()])
            expect(override!.height).toBeCloseTo(method!.height, 0)
            expect(override!.y).toBeCloseTo(method!.y, 0)
        })
    })
})
