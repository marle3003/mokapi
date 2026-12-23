import { readFileSync } from 'node:fs'
import { test, expect } from '../models/fixture-website'
import { layoutLocators } from '../models/layout'
import { demoDashboardPath } from '../models/protocol-metrics'

test.use({ colorScheme: 'light' })
// reset storage state
test.use({ storageState: { cookies: [], origins: [] } });

// The recording has no Mokapi that runs scripts, but the playground edits drafts in the browser and
// fills the templates from the recorded APIs (all four protocols of the recording have items).
test.describe('Playground in the demo dashboard', () => {
    let dashboardPath: string

    test.beforeEach(({ baseURL }) => {
        dashboardPath = demoDashboardPath(baseURL)
    })

    test('opens from the Activity Bar', async ({ page }) => {
        await page.goto(dashboardPath)
        await layoutLocators(page).activityBar.getByRole('link', { name: 'Playground' }).click()

        await expect(page).toHaveURL(/\/playground$/)
        await expect(page.getByRole('region', { name: 'Playground' })).toBeVisible()
    })

    test('Run is disabled and says it is not available in the demo', async ({ page }) => {
        await page.goto(`${dashboardPath}/playground`)
        const region = page.getByRole('region', { name: 'Playground' })
        await region.getByRole('button', { name: 'New' }).click()
        await region.getByRole('menuitem', { name: 'Empty' }).click()
        await region.getByRole('textbox', { name: 'Name' }).fill('orders.ts')
        await region.getByRole('button', { name: 'Create' }).click()

        await expect(region.getByRole('button', { name: 'Run', exact: true })).toBeDisabled()
        await expect(region.getByRole('button', { name: 'Stop', exact: true })).toBeDisabled()
        await expect(region.getByTestId('playground-hint')).toContainText('not available in the demo')
    })

    test('fills a template from a recorded API and downloads the script', async ({ page }) => {
        await page.goto(`${dashboardPath}/playground`)
        const region = page.getByRole('region', { name: 'Playground' })
        await region.getByRole('button', { name: 'New' }).click()
        await region.getByRole('menuitem', { name: 'Template...' }).click()

        const dialog = page.locator('#playground-template')
        await dialog.getByLabel('Kafka message on an HTTP request').check()
        await dialog.getByLabel('Kafka topic').selectOption('Kafka Order Service API · order-topic')
        await dialog.getByLabel('HTTP operation').selectOption('Swagger Petstore · POST /store/order')
        await dialog.getByRole('button', { name: 'Create' }).click()

        const editor = region.getByLabel('Script editor')
        await expect(region.getByRole('heading', { name: 'kafka-on-request.ts' })).toBeVisible()
        await expect(editor).toContainText("app.api('Kafka Order Service API').kafka().produce('order-topic'")

        const download = page.waitForEvent('download')
        await region.getByRole('button', { name: 'Download' }).click()

        const file = await download
        expect(file.suggestedFilename()).toBe('kafka-on-request.ts')
        expect(readFileSync((await file.path())!, 'utf-8')).toContain("app.api('Swagger Petstore').http()")
    })
})
