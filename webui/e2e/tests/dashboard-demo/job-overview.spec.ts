import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-website'
import { JobLogModel } from '../models/job'
import { JobsPageModel } from '../models/job-overview'

test.use({ colorScheme: 'light' })
// the log on the left shows the time in its own column from this width on
test.use({ viewport: { width: 1400, height: 800 } })
// reset storage state
test.use({ storageState: { cookies: [], origins: [] } });

// The recording has four jobs, in the order of the list:
//   cleanup carts   jobs.ts, every 1h, 1 run with a warning, tag team
//   kafka.ts        every 5m, times 2, 1 run with console.error
//   nightly report  jobs.ts, cron, not run yet
//   stock sync      jobs.ts, every 1s, times 6, finished, the third run failed
// The recording is a few minutes old when the test runs, so a countdown is `in ...` or already `due`.
test.describe('Jobs page in the demo dashboard', () => {
    let dashboardPath: string

    test.beforeEach(({ baseURL }) => {
        dashboardPath = baseURL !== 'http://localhost:8080' ? '/dashboard-demo' : '/dashboard'
    })

    const open = async (page: Page, name: string) => {
        const jobs = new JobsPageModel(page)
        await jobs.entries.filter({ hasText: name }).click()
        await expect(jobs.job.name).toHaveText(name)
        return jobs
    }

    test('lists the jobs of the shop with their schedule and what comes next', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs`)

        const jobs = new JobsPageModel(page)
        await expect(jobs.jobsTab).toHaveText('Jobs 4')
        await expect(jobs.entries).toHaveCount(4)
        await expect(jobs.name(jobs.entries)).toHaveText(['cleanup carts', 'kafka.ts', 'nightly report', 'stock sync'])
        await expect(jobs.schedule(jobs.entries)).toHaveText(['1h', '5m', '0 2 * * *', '1s'])
        await expect(jobs.next(jobs.entries)).toHaveText([/^(in |due)/, /^(in |due)/, /^(in |due)/, 'Finished'])
    })

    test('marks the job whose last run failed and lists only that job with Only failed', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs`)

        const jobs = new JobsPageModel(page)
        await expect(jobs.failed(jobs.entries)).toHaveCount(1)
        await expect(jobs.failed(jobs.entries.filter({ hasText: 'kafka.ts' }))).toBeVisible()

        await jobs.onlyFailed.click()

        await expect(jobs.name(jobs.entries)).toHaveText(['kafka.ts'])
    })

    test('shows the runs that failed last with their reason and the next runs', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs`)

        const jobs = new JobsPageModel(page)
        await expect(jobs.failedRuns).toHaveCount(2)
        await expect(jobs.failedRuns.filter({ hasText: 'stock sync' })).toContainText('warehouse API did not answer within 5000 ms')
        await expect(jobs.failedRuns.filter({ hasText: 'kafka.ts' })).toContainText('could not enrich message 1 with customer data')
        await expect(jobs.nextRunRows.locator('.next-run-name')).toHaveCount(3)
        await expect(jobs.nextRunRows.filter({ hasText: 'stock sync' })).toHaveCount(0)
    })

    test('a failed run in the overview opens the run', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs`)
        const jobs = new JobsPageModel(page)

        await jobs.failedRuns.filter({ hasText: 'stock sync' }).getByRole('link').click()

        await expect(page).toHaveURL(/\/jobs\?job=[\w-]+$/)
        await expect(new JobLogModel(page).panel.element).toContainText('warehouse API did not answer within 5000 ms')
    })

    test('a finished job shows its bars with the failed run and says why it stopped', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs`)

        const jobs = await open(page, 'stock sync')

        await expect(jobs.job.fact('Runs')).toHaveText('6 / 6')
        await expect(jobs.job.fact('Next run')).toHaveText('Finished')
        await expect(jobs.job.note).toContainText('All 6 runs are done')
        await expect(jobs.job.bars).toHaveAccessibleName('1 of the last 6 runs failed')
        await expect(jobs.job.bar).toHaveCount(6)
        await expect(new JobLogModel(page).rows).toHaveCount(6)
    })

    test('a click on a bar opens the failed run with the runs of the job beside it', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs`)
        const jobs = await open(page, 'stock sync')

        await jobs.job.bar.nth(2).click()

        const log = new JobLogModel(page)
        await expect(log.entryChip).toHaveText('Job: stock sync')
        await expect(log.rows).toHaveCount(6)
        await expect(log.panel.element.locator('.run-logs > div.error')).toContainText('warehouse API did not answer within 5000 ms')
    })

    test('a scheduled job with one run has no bars and shows its warning', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs`)

        const jobs = await open(page, 'cleanup carts')

        await expect(jobs.job.fact('Runs')).toHaveText('1')
        await expect(jobs.job.fact('team')).toHaveText('shop')
        await expect(jobs.job.fact('Next run')).toContainText(/\((in |due)/)
        await expect(jobs.job.bar).toHaveCount(0)
        await expect(new JobLogModel(page).rows).toHaveCount(1)
        await expect(new JobLogModel(page).said(new JobLogModel(page).rows)).toContainText('2 carts are locked by a payment in progress')
    })

    // the recording is a few minutes old when the test runs, so the clock moves far away to make the next runs past
    test('a next run that is past is due', async ({ page }) => {
        await page.clock.install({ time: new Date('2100-01-01T00:00:00Z') })
        await page.goto(`${dashboardPath}/jobs`)

        const jobs = new JobsPageModel(page)
        await expect(jobs.next(jobs.entries)).toHaveText(['due', 'due', 'due', 'Finished'])
    })

    test('a job that has not run says so', async ({ page }) => {
        await page.goto(`${dashboardPath}/jobs`)

        const jobs = await open(page, 'nightly report')

        await expect(jobs.job.notRunYet).toBeVisible()
        await expect(jobs.job.fact('Runs')).toHaveText('0')
        await expect(jobs.job.bar).toHaveCount(0)
    })
})
