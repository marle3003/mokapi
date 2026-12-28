import { readFileSync } from 'node:fs'
import type { Page } from '@playwright/test'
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

    const regionOf = (page: Page) => page.getByRole('region', { name: 'Playground' })

    test('opens the start page with all templates from the Activity Bar', async ({ page }) => {
        await page.goto(dashboardPath)
        await layoutLocators(page).activityBar.getByRole('link', { name: 'Playground' }).click()

        await expect(page).toHaveURL(/\/playground$/)
        const region = regionOf(page)
        await expect(region.getByRole('heading', { name: 'Playground' })).toBeVisible()
        await expect(region.getByRole('list', { name: 'Your scripts' })).toHaveCount(0)
        // the recorded APIs cover every template, so none of them is disabled
        await expect(region.getByRole('button', { name: /Change the response/ })).toBeEnabled()
        await expect(region.getByRole('button', { name: /WebSocket answer/ })).toBeEnabled()
    })

    test('a new script opens under its own address, Run is disabled and the notice says why', async ({ page }) => {
        await page.goto(`${dashboardPath}/playground`)
        const region = regionOf(page)
        await region.getByRole('button', { name: 'Empty script' }).click()
        await page.getByRole('dialog').getByRole('textbox', { name: 'Name' }).fill('orders.ts')
        await page.getByRole('dialog').getByRole('button', { name: 'Create' }).click()

        await expect(page).toHaveURL(/\/playground\/orders\.ts$/)
        await expect(region.getByRole('button', { name: 'Run', exact: true })).toBeDisabled()
        await expect(region.getByRole('note')).toContainText("Scripts can't run in the demo")

        // a direct link to the script finds the draft, an unknown name does not
        await page.reload()
        await expect(region.getByRole('button', { name: 'orders.ts', exact: true })).toBeVisible()
        await page.goto(`${dashboardPath}/playground/unknown.ts`)
        await expect(region.getByText('Script not found')).toBeVisible()
    })

    test('fills a template from a recorded API and downloads the script', async ({ page }) => {
        await page.goto(`${dashboardPath}/playground`)
        const region = regionOf(page)
        await region.getByRole('button', { name: /Kafka message on an HTTP request/ }).click()

        const dialog = page.getByRole('dialog')
        await dialog.getByLabel('Kafka topic').selectOption('Kafka Order Service API · order-topic')
        await dialog.getByLabel('HTTP operation').selectOption('Swagger Petstore · POST /store/order')
        await dialog.getByRole('button', { name: 'Create' }).click()

        await expect(page).toHaveURL(/\/playground\/kafka-on-request\.ts$/)
        await expect(region.getByLabel('Script editor')).toContainText("app.api('Kafka Order Service API').kafka().produce('order-topic'")

        const download = page.waitForEvent('download')
        await region.getByRole('button', { name: 'Download' }).click()

        const file = await download
        expect(file.suggestedFilename()).toBe('kafka-on-request.ts')
        expect(readFileSync((await file.path())!, 'utf-8')).toContain("app.api('Swagger Petstore').http()")
    })
})
