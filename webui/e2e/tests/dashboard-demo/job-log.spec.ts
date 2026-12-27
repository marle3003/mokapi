import { test, expect } from '../models/fixture-website'
import { JobLogModel } from '../models/job'

test.use({ colorScheme: 'light' })
// the log on the left shows the time in its own column from this width on
test.use({ viewport: { width: 1400, height: 800 } })
// reset storage state
test.use({ storageState: { cookies: [], origins: [] } });

// The recording has 8 runs: six of `stock sync` (jobs.ts, the third failed), one of `cleanup carts` (jobs.ts, a warning) and one of
// kafka.ts (max runs 2, a warning and an error in the logs).
test.describe('Job log in the demo dashboard', () => {
    let dashboardPath: string
    let isDemo: boolean

    test.beforeEach(({ baseURL }) => {
        isDemo = baseURL !== 'http://localhost:8080'
        dashboardPath = isDemo ? '/dashboard-demo' : '/dashboard'
    })

    test('shows the recorded runs of all jobs with the reason of a failure or a warning', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs#tab-runs`)

        const log = new JobLogModel(page)
        await expect(log.rows).toHaveCount(8)
        const kafka = log.rows.filter({ hasText: 'kafka.ts' })
        await expect(log.reason(kafka)).toContainText('could not enrich message 1 with customer data')
        await expect(log.cellOf(kafka, 'status')).toHaveText('Error')
        const cleanup = log.rows.filter({ hasText: 'cleanup carts' })
        await expect(log.reason(cleanup)).toContainText('2 carts are locked by a payment in progress')
        await expect(log.cellOf(cleanup, 'status')).toHaveText('Warning')
        const sync = log.rows.filter({ hasText: 'stock sync' })
        await expect(sync).toHaveCount(6)
        await expect(log.reason(sync)).toHaveText('warehouse API did not answer within 5000 ms')
    })

    // the ids of the events change with every recording, the row is found by its name
    test('a run opens in the panel with its facts and logs', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs#tab-runs`)
        const log = new JobLogModel(page)

        await log.time(log.rows.filter({ hasText: 'kafka.ts' })).click()

        const panel = log.panel.element
        await expect(page).toHaveURL(/job=/)
        await expect(panel.locator('.job-kind')).toHaveText('Run 1 / 2')
        await expect(panel.locator('.problem-why')).toHaveCount(0)
        await expect(panel.locator('dt', { hasText: /^Status$/ }).locator('xpath=following-sibling::dd[1]')).toHaveText('Error')
        await expect(panel.locator('dt', { hasText: /^Schedule$/ }).locator('xpath=following-sibling::dd[1]')).toHaveText('every 5m')
        await expect(panel.locator('.run-logs > div > b')).toHaveText(['warn', 'error', 'log'])
        await expect(panel).toContainText('producing message 1 took longer than expected')
        // logged after an await, during which the kafka handler of the same script ran
        await expect(panel).toContainText('key=random-message-1')
        await expect(panel.getByRole('link', { name: 'Full details' })).toBeVisible()
        await expect(panel.getByRole('link', { name: 'Show in Timeline' })).toBeVisible()
    })

    test('a run that only logged an error has no error box, its status and log say it', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs#tab-runs`)
        const log = new JobLogModel(page)

        await log.time(log.rows.filter({ hasText: 'stock sync' }).filter({ has: page.getByText('Error', { exact: true }) })).click()

        const panel = log.panel.element
        await expect(panel.locator('.job-kind')).toHaveText('Run 3 / 6')
        await expect(panel.locator('.problem-why')).toHaveCount(0)
        await expect(panel.locator('dt', { hasText: /^Status$/ }).locator('xpath=following-sibling::dd[1]')).toHaveText('Error')
        await expect(panel.locator('.run-logs > div.error')).toContainText('warehouse API did not answer within 5000 ms')
    })

    test('an unknown run id shows that the run is not found', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs?job=00000000-0000-4000-8000-000000000000`)

        const log = new JobLogModel(page)
        await expect(log.panel.element.getByRole('heading', { name: 'Run not found' })).toBeVisible()
    })

    test('the Name chip filters the log', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs#tab-runs`)
        const log = new JobLogModel(page)
        await expect(log.rows).toHaveCount(8)

        const popover = await log.openAddFilter('Name')
        await popover.locator('input').fill('kafka.ts')
        await page.keyboard.press('Escape')

        await expect(log.chips).toHaveText(['Name: kafka.ts'])
        await expect(log.rows).toHaveCount(1)
    })

    test('Pause is not offered', async ({ page }) => {
        test.skip(!isDemo, 'the live dashboard offers Pause')
        await page.goto(`${dashboardPath}/jobs#tab-runs`)

        const log = new JobLogModel(page)
        await expect(log.rows).toHaveCount(8)
        await expect(log.pause).toHaveCount(0)
    })
})
