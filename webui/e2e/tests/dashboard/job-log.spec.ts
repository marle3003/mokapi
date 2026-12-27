import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'
import { JobLogModel } from '../models/job'
import { JobsPageModel } from '../models/job-overview'
import { pauseClock } from '../helpers/clock'

// The job runs of the mock (e2e/mocks/jobs.ts) in the order of the log. There are 14 runs of three jobs:
//   8234  cron     no logs, a next run in 1 hour (countdown), runs 1 without limit
//   8134  cron     an error with an error log (with a link), runs 1 / 10
//   81344 cron     a warning (with a link)
//   7001  every    info and debug logs (with a link), runs 3 / 10, a next run in 2 hours
//   7002  every    an error and `logs: null`, a past next run
//   7003  cron     the zero time as next run, no limit (0)
//   7004  cleanup  custom tags (team), `logs: null`
//   7005 to 7011 more runs of cron (7005, 7007, ...) and every (7006, 7008, ...) with a debug log, past next run
// cron has 8 runs, every 5 and cleanup 1.
const cron = { tags: { name: 'cron', file: 'cron.js', fileKey: '6f5cab53-9f51-4bbe-bb32-fe41ee71d542' } }
const errorRun = '8134'
const everyRun = '7001'

const jobsPath = '/dashboard/jobs'
// The log is the Runs tab of the Jobs page; without the hash the page opens the list of jobs.
const runsPath = `${jobsPath}#tab-runs`
// The runs of the job `every` of the mock, newest first: 7001, 7002 (error), 7006, 7008, 7010. Its id is the trait jobId of the runs.
const everyJob = '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21-0'
const everyPath = `${jobsPath}?entry=${everyJob}`
const jobPath = (id: string) => `/dashboard/jobs/${id}`

function useJobLog(page: Page) {
    return { ...layoutLocators(page), jobs: new JobsPageModel(page), log: new JobLogModel(page) }
}

test.use({
    viewport: { width: 1400, height: 720 },
})

test.describe('Job log: page', () => {
    test('opens in a tab named Jobs', async ({ page }) => {
        const { tabs, log } = useJobLog(page)
        await page.goto(runsPath)

        await expect(tabs).toHaveText(['Jobs'])

        // the left side is 520 px wide at most, which is too narrow for the duration (see `@container event-log`), the log in a job has it
        await test.step('has the columns Time, Run and Status on the left, with no Duration and no Next Run', async () => {
            await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Run', 'Status'])
        })
    })
})

test.describe('Job log: detail panel', () => {
    test('a click on a row opens the panel and highlights the row', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)
        await expect(log.panel.element).toHaveCount(0)

        await log.time(log.row(errorRun)).click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.selectedRow.locator(`a[href$="/jobs/${errorRun}"]`)).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`${jobsPath}\\?job=${errorRun}#tab-runs$`))

        await test.step('a click on the name selects the row instead of leaving the log', async () => {
            await log.row(everyRun).getByRole('link').click()

            await expect(log.panel.element).toBeVisible()
            await expect(page).toHaveURL(new RegExp(`\\?job=${everyRun}#tab-runs$`))
        })
    })

    test('Full details replaces the log tab with a plain click', async ({ page }) => {
        const { tabs, log } = useJobLog(page)
        await page.goto(runsPath)
        await log.time(log.row(errorRun)).click()

        await log.panel.fullDetails.click()

        await expect(tabs).toHaveText(['Job'])
        await expect(page).toHaveURL(new RegExp(`/jobs/${errorRun}$`))

        await test.step('the full view opens from a row and names the job', async () => {
            await expect(page.getByRole('main').getByRole('heading', { name: 'cron', level: 2 })).toBeVisible()
        })
    })
})

test.describe('Job log: the runs of a job', () => {
    test('a click on a run in a job shows it on the right and the runs of the job on the left, under the chip', async ({ page }) => {
        const { jobs, log } = useJobLog(page)
        await page.goto(everyPath)

        await log.said(log.row('7002')).click()

        await expect(page).toHaveURL(new RegExp(`entry=${everyJob}&job=7002$`))
        await expect(jobs.runsTab).toHaveAttribute('aria-selected', 'true')
        await expect(log.entryChip).toHaveText('Job: every')
        await expect(log.rows).toHaveCount(5)
        await expect(log.selectedRow.locator('a[href$="/jobs/7002"]')).toHaveCount(1)
        await expect(log.row('7001').locator('.log-name')).toHaveText('every')
        await expect(log.row('7001').locator('.log-schedule')).toHaveText('1m')
        await expect(log.panel.element.locator('.job-kind')).toHaveText('Run 2 / 10')
        await expect(log.panel.element.locator('.problem-why')).toContainText('connection refused')

        await test.step('Back leads to the job, too', async () => {
            await page.goBack()

            await expect(page).toHaveURL(new RegExp(`entry=${everyJob}$`))
            await expect(jobs.job.name).toBeVisible()
        })
    })

    test('the arrow keys, Newer and Older step through the runs of the job', async ({ page }) => {
        const { jobs, log } = useJobLog(page)
        await page.goto(`${everyPath}&job=7001`)
        const newer = log.panel.element.getByRole('button', { name: 'Newer' })
        const older = log.panel.element.getByRole('button', { name: 'Older' })
        await expect(newer).toBeDisabled()

        await older.click()
        await expect(page).toHaveURL(/job=7002$/)
        await page.keyboard.press('ArrowDown')
        await expect(page).toHaveURL(/job=7006$/)
        await page.keyboard.press('ArrowUp')
        await expect(page).toHaveURL(/job=7002$/)
        await newer.click()

        await expect(page).toHaveURL(/job=7001$/)
        await expect(log.selectedRow.locator('a[href$="/jobs/7001"]')).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`entry=${everyJob}`))

        await test.step('Escape closes the run and shows the job, on a job without a run it does nothing', async () => {
            await page.keyboard.press('Escape')

            await expect(log.panel.element).toHaveCount(0)
            await expect(page).not.toHaveURL(/job=/)
            await expect(jobs.job.name).toBeVisible()

            await page.keyboard.press('Escape')

            await expect(page).toHaveURL(new RegExp(`entry=${everyJob}$`))
            await expect(jobs.job.name).toBeVisible()
        })
    })
})

test.describe('Job log: old links', () => {
    test('/dashboard/jobs/:id is the full view of the run', async ({ page }) => {
        const { breadcrumb, activityBar } = useJobLog(page)
        await page.goto(jobPath(errorRun))

        await expect(page.getByRole('main').getByRole('heading', { name: 'cron', level: 2 })).toBeVisible()
        await expect(page.getByRole('main').locator('.job-kind')).toHaveText('Run 1 / 10')

        await test.step('shows Jobs and the job name as breadcrumb, Jobs links to the job list', async () => {
            await expect(breadcrumb.getByRole('listitem')).toHaveText(['Jobs', 'cron'])
            await expect(breadcrumb.getByRole('link', { name: 'Jobs' })).toHaveAttribute('href', jobsPath)
            await expect(breadcrumb.getByRole('link', { name: 'cron' })).toHaveCount(0)
        })

        await test.step('the Jobs entry of the activity bar stays highlighted', async () => {
            await expect(activityBar.getByRole('link', { name: 'Jobs' })).toHaveClass(/router-link-active/)
        })
    })
})

test.describe('Job log: filter chips', () => {
    test('the name is entered in the popover', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        const popover = await log.openAddFilter('Name')
        await popover.locator('input').fill('every')
        await page.keyboard.press('Escape')

        await expect(log.chip('Name: every').element).toBeVisible()
        await expect(log.rows).toHaveCount(5)
        await expect(log.table.locator('.log-entry .log-name').filter({ hasText: /^every$/ })).toHaveCount(5)
    })
})

const arrivingJob = {
    id: '9001',
    traits: { namespace: 'job', name: 'cron' },
    time: new Date().toISOString(),
    data: { schedule: '3s', maxRuns: -1, runs: 11, nextRun: '2025-05-01T09:00:00Z', duration: 1000, logs: [], ...cron },
}

async function serveArrivingJob(page: Page) {
    let arrived = false
    let loads = 0
    await page.route('**/api/events?*', async route => {
        const url = new URL(route.request().url())
        // the failures in the overview on the right (`Failed last`) reload on their own, they have nothing to do with the log
        const ofOverview = url.searchParams.get('failed') === 'true' && url.searchParams.get('size') === '5'
        if (!ofOverview) {
            loads++
        }
        const response = await route.fetch()
        if (!arrived || ofOverview) {
            return route.fulfill({ response })
        }
        const body = await response.json()
        return route.fulfill({ response, json: { ...body, items: [arrivingJob, ...body.items], total: body.total + 1 } })
    })
    return {
        arrive: () => { arrived = true },
        loads: () => loads,
    }
}

test.describe('Job log: Pause', () => {
    // The log reloads every second (?refresh=1). The clock stays paused after the page has loaded,
    // so only runFor() lets a reload happen.
    async function openRefreshingLog(page: Page) {
        const { log } = useJobLog(page)
        const events = await serveArrivingJob(page)
        await page.clock.install()
        await page.goto(`${jobsPath}?refresh=1#tab-runs`)
        await expect(log.rows).toHaveCount(14)
        await pauseClock(page)
        return { log, events }
    }

    test('Pause stops reloading and shows Paused', async ({ page }) => {
        const { log, events } = await openRefreshingLog(page)
        await expect(log.paused).toHaveCount(0)

        await log.pause.click()

        await expect(log.paused).toBeVisible()
        await expect(log.resume).toBeVisible()
        await expect(log.pause).toHaveCount(0)
        const before = events.loads()
        events.arrive()
        await page.clock.runFor(3000)
        expect(events.loads()).toBe(before)
        await expect(log.rows).toHaveCount(14)
    })
})
