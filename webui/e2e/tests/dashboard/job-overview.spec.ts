import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'
import { JobLogModel } from '../models/job'
import { JobsPageModel } from '../models/job-overview'
import { pauseClock } from '../helpers/clock'
import { countdownSeconds } from '../helpers/countdown'
import { formatDateTime } from '../helpers/format'

// The jobs of the mock (e2e/mocks/jobs.ts, `jobList`) in the order of the API (the backend sorts them by name, then file), which the
// list shows as sent. The runs of the mock belong to them by the trait `jobId`:
//   0 cleanup  cron.js   30m         0 runs, scheduled, no last run (same name as row 1)
//   1 cleanup  every.js  24h         1, scheduled, own tag team, last run 7004 success
//   2 cron     cron.js   0 * * * *   4, scheduled, next run in 1 hour, 6 runs in the store (8234, 7003, 7005, 7007, 7009, 7011)
//   3 cron     cron.js   3s          2 / 2, finished, last run 8134 error (same name as rows 2 and 4)
//   4 cron     cron.js   1h          1, cancelled, last run 81344 warning
//   5 every    every.js  1m          3 / 10, scheduled, next run in 2 hours, 5 runs in the store (7001, 7002 error, 7006, 7008, 7010)
//   6 sync     playground:///orders.ts  10m  1, scheduled, last run without event id (the event could not be stored)
const cronKey = '6f5cab53-9f51-4bbe-bb32-fe41ee71d542'
const everyKey = '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21'
const playgroundKey = '5d8e2c71-3b0a-4f6e-9c14-7a2b6e0d1f35'
const jobIds = {
    cleanupOfCron: `${cronKey}-3`,
    cleanupOfEvery: `${everyKey}-1`,
    scheduledCron: `${cronKey}-0`,
    finishedCron: `${cronKey}-1`,
    cancelledCron: `${cronKey}-2`,
    every: `${everyKey}-0`,
    sync: `${playgroundKey}-2`,
}
const names = ['cleanup', 'cleanup', 'cron', 'cron', 'cron', 'every', 'sync']
const schedules = ['30m', '24h', '0 * * * *', '3s', '1h', '1m', '10m']
const countdown = /^in /

const jobsPath = '/dashboard/jobs'
const jobPath = (id: string) => `${jobsPath}?entry=${id}`
const withRoom = (room: number) => ({ width: room + 56 + 280, height: 800 })

test.use({ viewport: { width: 1400, height: 800 } })

function useJobsPage(page: Page) {
    return { ...layoutLocators(page), jobs: new JobsPageModel(page), log: new JobLogModel(page) }
}

// The response of the mock API, changed by the test.
async function serveJobs(page: Page, change: () => (jobs: JobInfo[]) => JobInfo[]) {
    await page.route('**/api/jobs', async route => {
        const response = await route.fetch()
        return route.fulfill({ response, json: change()(await response.json()) })
    })
}

// Runs the clock for `ms` and waits until the page has taken in the answer of the next reload of the jobs, so that what the answer
// changes (or must not change) has happened before the test looks.
async function runUntilJobsReloaded(page: Page, ms: number) {
    const reloaded = page.waitForResponse(response => response.url().endsWith('/api/jobs'))
    await page.clock.runFor(ms)
    await (await reloaded).finished()
    await page.evaluate(() => Promise.resolve().then(() => undefined))
}

// `count` more jobs that run in the future, named so that they come after the jobs of the mock.
function moreJobs(jobs: JobInfo[], count: number): JobInfo[] {
    const extra = Array.from({ length: count }, (_, i): JobInfo => ({
        ...jobs[2],
        id: `${cronKey}-${100 + i}`,
        name: `zeta-${String(i).padStart(2, '0')}`,
        tags: { ...jobs[2].tags, name: `zeta-${String(i).padStart(2, '0')}` },
    }))
    return [...jobs, ...extra]
}

test.describe('Jobs page: tabs', () => {
    test('shows the tabs Jobs with the number of jobs and Runs, with no card, and the overview beside the list', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)

        await expect(jobs.jobsTab).toHaveText(/^Jobs\s*7$/)
        await expect(jobs.jobsTab).toHaveAttribute('aria-selected', 'true')
        await expect(jobs.runsTab).toHaveAttribute('aria-selected', 'false')
        await expect(jobs.entries).toHaveCount(7)
        await expect(jobs.right).toHaveAttribute('aria-label', 'Overview')
        await expect(page.getByRole('main').locator('.card')).toHaveCount(0)
    })

    test('#tab-runs shows the runs of all jobs on the left and the overview on the right', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(`${jobsPath}#tab-runs`)

        await expect(jobs.runsTab).toHaveAttribute('aria-selected', 'true')
        await expect(log.rows).toHaveCount(14)
        await expect(jobs.list).toHaveCount(0)
        await expect(jobs.failedLast).toBeVisible()
        await expect(jobs.runsTab).toHaveText('Runs')
    })

    test('the tabs switch the left side and set the hash', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(jobsPath)

        await jobs.runsTab.click()
        await expect(page).toHaveURL(/#tab-runs$/)
        await expect(log.rows).toHaveCount(14)

        await jobs.jobsTab.click()
        await expect(page).toHaveURL(/#tab-jobs$/)
        await expect(jobs.entries).toHaveCount(7)
        await expect(log.log).toHaveCount(0)
    })

    test('a selected run (?job=) opens Runs with its run on the right', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(`${jobsPath}?job=8134`)

        await expect(jobs.runsTab).toHaveAttribute('aria-selected', 'true')
        await expect(log.panel.element).toBeVisible()
        await expect(log.selectedRow).toHaveCount(1)
    })

    test('a selected run shows Runs, whatever the hash says', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(`${jobsPath}?job=8134#tab-jobs`)

        await expect(jobs.runsTab).toHaveAttribute('aria-selected', 'true')
        await expect(log.selectedRow).toHaveCount(1)
    })

    test('the tab Jobs leaves a selected job and run', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(`${jobPath(jobIds.every)}&job=7002`)

        await jobs.jobsTab.click()

        await expect(jobs.entries).toHaveCount(7)
        await expect(page).not.toHaveURL(/job=|entry=/)
        await expect(jobs.right).toHaveAttribute('aria-label', 'Overview')
    })

    test('the tab Runs leaves a selected job, it shows the runs of all jobs', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))

        await jobs.runsTab.click()

        await expect(page).toHaveURL(/#tab-runs$/)
        await expect(page).not.toHaveURL(/entry=/)
        await expect(log.rows).toHaveCount(14)
        await expect(log.entryChip).toHaveCount(0)
    })

    test('the tabs move with the arrow keys', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)
        await jobs.jobsTab.focus()

        await page.keyboard.press('ArrowRight')

        await expect(jobs.runsTab).toBeFocused()
        await expect(jobs.runsTab).toHaveAttribute('aria-selected', 'true')
    })
})

test.describe('Jobs page: list', () => {
    test('shows one line per job in the order of the API, with its schedule and what comes next', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)

        await expect(jobs.entries).toHaveCount(7)
        await expect(jobs.name(jobs.entries)).toHaveText(names)
        await expect(jobs.schedule(jobs.entries)).toHaveText(schedules)
        await expect(jobs.next(jobs.entries)).toHaveText([countdown, countdown, countdown, 'Finished', 'Cancelled', countdown, countdown])
    })

    test('says failed for a job whose last run failed and counts them', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)

        await expect(jobs.failed(jobs.entries)).toHaveCount(1)
        await expect(jobs.failed(jobs.entry(jobIds.finishedCron))).toHaveText('failed')
        await expect(jobs.onlyFailed).toHaveText('Only failed 1')
    })

    test('Only failed lists the jobs whose last run failed', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)

        await jobs.onlyFailed.click()

        await expect(jobs.onlyFailed).toHaveAttribute('aria-pressed', 'true')
        await expect(jobs.entries).toHaveCount(1)
        await expect(jobs.name(jobs.entries)).toHaveText('cron')
        await expect(jobs.schedule(jobs.entries)).toHaveText('3s')
    })

    test('the text filter looks at the name and at the script file', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)

        await jobs.filter.fill('swe')
        await expect(jobs.entries).toHaveCount(0)

        await jobs.filter.fill('SYN')
        await expect(jobs.name(jobs.entries)).toHaveText(['sync'])

        await jobs.filter.fill('every.js')
        await expect(jobs.name(jobs.entries)).toHaveText(['cleanup', 'every'])
    })

    test('says that nothing matches the filter and clears it', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)
        await jobs.onlyFailed.click()
        await jobs.filter.fill('every')

        await expect(jobs.list.getByRole('heading', { name: 'Nothing matches the filter' })).toBeVisible()
        await jobs.list.getByRole('button', { name: 'Clear filter' }).click()

        await expect(jobs.entries).toHaveCount(7)
        await expect(jobs.filter).toHaveValue('')
        await expect(jobs.onlyFailed).toHaveAttribute('aria-pressed', 'false')
    })

    test('does not save the filter of the list', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)
        await jobs.onlyFailed.click()
        await jobs.filter.fill('cron')

        await page.reload()

        await expect(jobs.entries).toHaveCount(7)
        await expect(jobs.filter).toHaveValue('')
    })

    test('a click on a job shows it on the right and marks it, the list stays', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)

        await jobs.entry(jobIds.every).click()

        await expect(page).toHaveURL(new RegExp(`${jobsPath}\\?entry=${jobIds.every}$`))
        await expect(jobs.entry(jobIds.every)).toHaveAttribute('aria-current', 'page')
        await expect(jobs.job.name).toHaveText('every')
        await expect(jobs.entries).toHaveCount(7)
    })

    test('marks the right one of two jobs with the same name', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)

        await jobs.entry(jobIds.finishedCron).click()

        await expect(jobs.list.locator('[aria-current]')).toHaveCount(1)
        await expect(jobs.entry(jobIds.finishedCron)).toHaveAttribute('aria-current', 'page')
        await expect(jobs.entry(jobIds.scheduledCron)).not.toHaveAttribute('aria-current', 'page')
    })

    test('moves the focus with the arrow keys and opens a job with Enter, only while the list has the focus', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)
        await jobs.entry(jobIds.cleanupOfCron).focus()

        await page.keyboard.press('ArrowDown')
        await expect(jobs.entry(jobIds.cleanupOfEvery)).toBeFocused()
        await page.keyboard.press('ArrowUp')
        await expect(jobs.entry(jobIds.cleanupOfCron)).toBeFocused()
        await page.keyboard.press('ArrowDown')
        await page.keyboard.press('Enter')

        await expect(page).toHaveURL(new RegExp(`entry=${jobIds.cleanupOfEvery}$`))
        await expect(jobs.entry(jobIds.cleanupOfEvery)).toHaveAttribute('aria-current', 'page')
    })

    test('has one stop for the Tab key, at the selected job', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))

        await expect(jobs.entry(jobIds.every)).toHaveAttribute('tabindex', '0')
        await expect(jobs.list.locator('a.entry-link[tabindex="0"]')).toHaveCount(1)
    })

    test('keeps the filter, the scroll position and the focus of the list for another job', async ({ page }) => {
        await serveJobs(page, () => jobs => moreJobs(jobs, 50))
        await page.goto(jobsPath)
        const { jobs } = useJobsPage(page)
        await jobs.filter.fill('zeta')
        await expect(jobs.entries).toHaveCount(50)
        await jobs.scrollTo(300)
        await expect.poll(() => jobs.scrollTop()).toBeGreaterThan(250)
        const scrolled = await jobs.scrollTop()

        await jobs.entry(`${cronKey}-112`).click()
        await expect(jobs.job.name).toHaveText('zeta-12')
        await jobs.entry(`${cronKey}-114`).click()

        await expect(jobs.job.name).toHaveText('zeta-14')
        await expect(jobs.filter).toHaveValue('zeta')
        expect(Math.abs(await jobs.scrollTop() - scrolled)).toBeLessThan(2)
        await expect(jobs.entry(`${cronKey}-114`)).toBeFocused()
    })

    test('cuts a long name and keeps its schedule in view', async ({ page }) => {
        const long = 'warehouse-basel-inventory-reconciliation-with-partner-integration-and-a-few-more-words'
        await serveJobs(page, () => jobs => jobs.map(job => job.id === jobIds.every ? { ...job, name: long } : job))
        await page.goto(jobsPath)
        const { jobs } = useJobsPage(page)
        const entry = jobs.entry(jobIds.every)

        const name = (await jobs.name(entry).boundingBox())!
        const schedule = (await jobs.schedule(entry).boundingBox())!
        const row = (await entry.boundingBox())!

        expect(schedule.x + schedule.width).toBeLessThanOrEqual(row.x + row.width)
        expect(name.x + name.width).toBeLessThanOrEqual(schedule.x + 1)
        await expect(jobs.name(entry)).toHaveCSS('text-overflow', 'ellipsis')
        await expect(jobs.schedule(entry)).toBeInViewport()
    })
})

test.describe('Jobs page: overview', () => {
    test('shows the runs that failed last with their reason and the next runs', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)

        await expect(jobs.failedRuns).toHaveCount(2)
        await expect(jobs.failedRuns.nth(0)).toContainText('cron')
        await expect(jobs.failedRuns.nth(0)).toContainText('There was an error')
        await expect(jobs.failedRuns.nth(1)).toContainText('every')
        await expect(jobs.failedRuns.nth(1)).toContainText('connection refused')
        await expect(jobs.nextRunRows).toHaveCount(5)
    })

    test('lists the next runs by time, with their schedule and countdown', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)

        await expect(jobs.nextRunRows.locator('.next-run-name')).toHaveText(['sync', 'cleanup', 'cron', 'every', 'cleanup'])
        await expect(jobs.nextRunRows.locator('.next-run-schedule')).toHaveText(['10m', '30m', '0 * * * *', '1m', '24h'])
        await expect(jobs.nextRunRows.locator('.next-run-countdown')).toHaveText([countdown, countdown, countdown, countdown, countdown])
        await expect(jobs.nextRunRows.locator('.next-run-time').first()).toHaveText(/^\d{2}:\d{2}:\d{2}$/)
    })

    test('a failed run leads to the run with the runs of all jobs on the left', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(jobsPath)

        await jobs.failedRuns.nth(1).getByRole('link').click()

        await expect(page).toHaveURL(new RegExp(`${jobsPath}\\?job=7002$`))
        await expect(jobs.runsTab).toHaveAttribute('aria-selected', 'true')
        await expect(log.entryChip).toHaveCount(0)
        await expect(log.rows).toHaveCount(14)
        await expect(log.selectedRow.locator('a[href$="/jobs/7002"]')).toHaveCount(1)
        await expect(log.panel.element).toContainText('connection refused')
    })

    test('a next run leads to the job', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)

        await jobs.nextRunRows.nth(3).getByRole('link').click()

        await expect(page).toHaveURL(new RegExp(`entry=${jobIds.every}$`))
        await expect(jobs.job.name).toHaveText('every')
        await expect(jobs.entry(jobIds.every)).toHaveAttribute('aria-current', 'page')
    })

    test('says that no run failed', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.route('**/api/events?*failed=true*', route => route.fulfill({ json: { items: [], total: 0 } }))
        await page.goto(jobsPath)

        await expect(jobs.failedLast.getByText('No run failed.')).toBeVisible()
    })

    test('says that nothing is scheduled', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await serveJobs(page, () => list => list.map(job => ({ ...job, state: 'finished', nextRun: undefined })))
        await page.goto(jobsPath)

        await expect(jobs.nextRuns.getByText('Nothing is scheduled.')).toBeVisible()
    })
})

test.describe('Jobs page: a job', () => {
    test('shows the facts of a scheduled job', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))

        await expect(jobs.right).toHaveAttribute('aria-label', 'Job')
        await expect(jobs.job.kind).toHaveText('Job')
        await expect(jobs.job.name).toHaveText('every')
        await expect(jobs.job.fact('Schedule')).toHaveText('every 1m')
        await expect(jobs.job.fact('Next run')).toHaveText(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} \(in /)
        await expect(jobs.job.fact('Runs')).toHaveText('3 / 10')
        await expect(jobs.job.fact('Script').getByRole('link', { name: 'every.js' })).toHaveAttribute('href', `/dashboard/config/${everyKey}`)
        await expect(jobs.job.note).toHaveCount(0)
    })

    test('shows the runs without a limit as a plain number and the own tags of the job', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.cleanupOfEvery))

        await expect(jobs.job.fact('Runs')).toHaveText('1')
        await expect(jobs.job.fact('team')).toHaveText('platform')
        await expect(jobs.job.fact('fileKey')).toHaveCount(0)
    })

    test('explains a job that is finished', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.finishedCron))

        await expect(jobs.job.fact('Next run')).toHaveText('Finished')
        await expect(jobs.job.fact('Runs')).toHaveText('2 / 2')
        await expect(jobs.job.note).toHaveText('All 2 runs are done (times: 2). It starts again when the script is reloaded.')
    })

    test('explains a job that is cancelled', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.cancelledCron))

        await expect(jobs.job.fact('Next run')).toHaveText('Cancelled')
        await expect(jobs.job.note).toHaveText('The job was cancelled. It starts again when the script is reloaded.')
    })

    test('says that a job has not run yet and shows no bars and no log', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(jobPath(jobIds.cleanupOfCron))

        await expect(jobs.job.notRunYet).toHaveText(/^Not run yet\. The first run starts at \d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\.$/)
        await expect(jobs.job.bars).toHaveCount(0)
        await expect(log.log).toHaveCount(0)
    })

    test('shows only the runs of the job, also when another job has the same name', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(jobPath(jobIds.scheduledCron))

        await expect(log.rows).toHaveCount(6)
        for (const id of ['8234', '7003', '7005', '7007', '7009', '7011']) {
            await expect(log.row(id)).toHaveCount(1)
        }

        await jobs.entry(jobIds.finishedCron).click()

        await expect(log.rows).toHaveCount(1)
        await expect(log.row('8134')).toHaveCount(1)
        await expect(log.entryChip).toHaveCount(0)
    })

    test('shows a run in one line: what it said, its duration and its status', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))

        await expect(log.rows).toHaveCount(5)
        await expect(log.said(log.row('7002'))).toHaveText('connection refused')
        await expect(log.said(log.row('7001'))).toHaveText('fetched 12 items from https://mokapi.io/api')
        await expect(log.cellOf(log.row('7002'), 'status')).toHaveText('Error')
        await expect(log.cellOf(log.row('7001'), 'duration')).toHaveText('1.5 s')
        await expect(log.detail(log.row('7001'))).toHaveCount(0)
        await expect(log.reason(log.row('7002'))).toHaveCount(0)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Run', 'Duration', 'Status'])
        await expect(jobs.job.runs).toBeVisible()
    })

    test('says that older runs are no longer kept, not with Only failed', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))

        await expect(jobs.job.olderGone).toBeVisible()
        await log.onlyFailed.click()

        await expect(log.rows).toHaveCount(1)
        await expect(jobs.job.olderGone).toHaveCount(0)
    })

    test('says nothing about older runs for a job whose runs are all there', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(jobPath(jobIds.cancelledCron))

        await expect(log.rows).toHaveCount(1)
        await expect(jobs.job.olderGone).toHaveCount(0)
    })

    test('mounts the job again for another job and starts it at the top', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))
        await expect(jobs.job.name).toHaveText('every')

        await jobs.entry(jobIds.cancelledCron).click()

        await expect(jobs.job.name).toHaveText('cron')
        await expect(jobs.job.fact('Next run')).toHaveText('Cancelled')
    })
})

test.describe('Jobs page: bars', () => {
    test('shows a bar for each of the last runs, the newest on the right, as one image with a name', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))

        await expect(jobs.job.bars).toHaveAccessibleName('1 of the last 5 runs failed')
        await expect(jobs.job.bar).toHaveCount(5)
        await expect(jobs.job.bar).toHaveClass([/low/, /low/, /low/, /full/, /low/])
        await expect(jobs.job.barsNote).toHaveText('Last 5 runs, newest on the right')
    })

    test('the height repeats the color: low, medium and full', async ({ page }) => {
        await page.route('**/api/events?*traits%5BjobId%5D=*', async route => {
            const response = await route.fetch()
            const body = await response.json()
            const items = (body.items as { id: string, data: JobExecution }[]).map(item => item.id === '7006'
                ? { ...item, data: { ...item.data, logs: [{ level: 'warn', message: 'slow response' }] } } : item)
            return route.fulfill({ response, json: { ...body, items } })
        })
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))

        await expect(jobs.job.bar).toHaveClass([/low/, /low/, /medium/, /full/, /low/])
        const heights = await jobs.job.bar.evaluateAll(bars => bars.map(bar => Math.round(bar.getBoundingClientRect().height)))
        expect(heights[0]).toBeLessThan(heights[2])
        expect(heights[2]).toBeLessThan(heights[3])
    })

    test('the tooltip has time, status and reason', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))

        await expect(jobs.job.bar.nth(3)).toHaveAttribute('title', `${formatDateTime('2025-05-01T08:59:00Z')} Error: connection refused`)
        await expect(jobs.job.bar.nth(4)).toHaveAttribute('title', `${formatDateTime('2025-05-01T09:00:00Z')} Success`)
    })

    test('shows no bars for a job with fewer than two runs', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.cancelledCron))

        await expect(jobs.job.runs).toBeVisible()
        await expect(jobs.job.bars).toHaveCount(0)
        await expect(jobs.job.bar).toHaveCount(0)
    })

    test('a click on a bar opens its run on the right and the runs of the job on the left', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))

        await jobs.job.bar.nth(3).click()

        await expect(page).toHaveURL(new RegExp(`entry=${jobIds.every}&job=7002$`))
        await expect(jobs.runsTab).toHaveAttribute('aria-selected', 'true')
        await expect(log.entryChip).toHaveText('Job: every')
        await expect(log.selectedRow.locator('a[href$="/jobs/7002"]')).toHaveCount(1)
        await expect(log.panel.element).toContainText('connection refused')
    })

    test('the bars ignore Only failed and the page of the log', async ({ page }) => {
        await page.addInitScript(() => localStorage.setItem('page_size', '2'))
        const { jobs, log } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))
        await expect(log.rows).toHaveCount(2)
        await expect(jobs.job.bar).toHaveCount(5)

        await page.locator('.page-link', { hasText: /^3$/ }).click()
        await expect(log.rows).toHaveCount(1)
        await expect(jobs.job.bar).toHaveCount(5)

        await log.onlyFailed.click()
        await expect(log.rows).toHaveCount(1)
        await expect(log.said(log.rows.first())).toHaveText('connection refused')
        await expect(jobs.job.bar).toHaveCount(5)
        await expect(jobs.job.bars).toHaveAccessibleName('1 of the last 5 runs failed')
    })

    test('a bar of a run that did not fail switches Only failed off and opens the page of its run', async ({ page }) => {
        await page.addInitScript(() => localStorage.setItem('page_size', '2'))
        const { jobs, log } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))
        await log.onlyFailed.click()
        await expect(log.rows).toHaveCount(1)

        // the oldest run of the job, on the third page of the log
        await jobs.job.bar.first().click()

        await expect(page).toHaveURL(/job=7010$/)
        await expect(log.onlyFailed).toHaveAttribute('aria-pressed', 'false')
        await expect(log.selectedRow.locator('a[href$="/jobs/7010"]')).toHaveCount(1)
        await expect(log.panel.element).toBeVisible()
    })
})

test.describe('Jobs page: address', () => {
    test('keeps the selected job after a reload', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.finishedCron))
        await expect(jobs.job.fact('Runs')).toHaveText('2 / 2')

        await page.reload()

        await expect(jobs.job.fact('Runs')).toHaveText('2 / 2')
        await expect(jobs.entry(jobIds.finishedCron)).toHaveAttribute('aria-current', 'page')
    })

    test('keeps the selected job in view of the list for a direct link', async ({ page }) => {
        await serveJobs(page, () => jobs => [...jobs.slice(0, 2), ...moreJobs(jobs, 60).slice(7), ...jobs.slice(2)])
        await page.goto(jobPath(`${cronKey}-155`))
        const { jobs } = useJobsPage(page)

        await expect(jobs.entry(`${cronKey}-155`)).toHaveAttribute('aria-current', 'page')
        await expect(jobs.entry(`${cronKey}-155`)).toBeInViewport()
    })

    test('says that a job is not there and the list still works', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath('gone'))

        await expect(jobs.job.notFound).toBeVisible()
        await expect(jobs.right).toContainText('script')
        await expect(jobs.entries).toHaveCount(7)
        await expect(jobs.list.locator('[aria-current]')).toHaveCount(0)

        await jobs.entry(jobIds.every).click()

        await expect(jobs.job.name).toHaveText('every')
    })

    test('goes back and forward through the selected jobs', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)
        await jobs.entry(jobIds.every).click()
        await jobs.entry(jobIds.finishedCron).click()
        await expect(page).toHaveURL(new RegExp(`entry=${jobIds.finishedCron}$`))

        await page.goBack()

        await expect(page).toHaveURL(new RegExp(`entry=${jobIds.every}$`))
        await expect(jobs.entry(jobIds.every)).toHaveAttribute('aria-current', 'page')
        await expect(jobs.job.name).toHaveText('every')
    })

    test('keeps the list for another job', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobPath(jobIds.every))
        await jobs.filter.fill('c')
        await jobs.list.evaluate(el => { el.dataset.mounted = 'yes' })

        await jobs.entry(jobIds.scheduledCron).click()

        await expect(jobs.job.fact('Runs')).toHaveText('4')
        await expect(jobs.list).toHaveAttribute('data-mounted', 'yes')
        await expect(jobs.filter).toHaveValue('c')
    })

    test('a tab shows the job in its own dashboard tab, Ctrl click opens another one', async ({ page }) => {
        const { jobs, tabs } = useJobsPage(page)
        await page.goto(jobsPath)

        await jobs.entry(jobIds.every).click()
        await expect(tabs).toHaveText(['Jobs'])

        await jobs.entry(jobIds.finishedCron).click({ modifiers: ['ControlOrMeta'] })

        await expect(tabs).toHaveText(['Jobs', 'Jobs'])
    })
})

test.describe('Jobs page: states', () => {
    test('says that no job is defined, what a job is and where to read on', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.route('**/api/jobs', route => route.fulfill({ json: [] }))
        await page.goto(jobsPath)

        await expect(jobs.emptyState).toBeVisible()
        await expect(page.getByText('A job is a function that a script runs on a schedule')).toBeVisible()
        await expect(page.getByRole('main').locator('pre')).toContainText('every')
        await expect(jobs.entries).toHaveCount(0)
        await expect(page.getByRole('link', { name: 'mokapi.every' })).toHaveAttribute('href', '/docs/javascript-api/mokapi/every')
        await expect(page.getByRole('link', { name: 'mokapi.cron' })).toHaveAttribute('href', '/docs/javascript-api/mokapi/cron')
    })

    test('shows the runs of jobs that are gone when no job is registered, from the tab Runs and from a link to a run', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.route('**/api/jobs', route => route.fulfill({ json: [] }))
        await page.goto(`${jobsPath}#tab-runs`)

        await expect(jobs.runsTab).toHaveAttribute('aria-selected', 'true')
        await expect(log.rows).toHaveCount(14)
        await expect(jobs.right).toHaveAttribute('aria-label', 'Overview')
        await expect(jobs.emptyState).toHaveCount(0)

        await page.goto(`${jobsPath}?job=8134`)

        await expect(log.rows).toHaveCount(14)
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.panel.element).toBeVisible()

        await jobs.jobsTab.click()

        await expect(jobs.emptyState).toBeVisible()
    })

    test('the Activity Bar shows Jobs without a job metric', async ({ page }) => {
        const { activityBar, jobs } = useJobsPage(page)
        await page.route('**/api/metrics/app', route => route.fulfill({ json: [] }))
        await page.route('**/api/jobs', route => route.fulfill({ json: [] }))
        await page.goto('/dashboard')

        await activityBar.getByRole('link', { name: 'Jobs' }).click()

        await expect(page).toHaveURL(/\/dashboard\/jobs/)
        await expect(jobs.emptyState).toBeVisible()
    })

    test('says that the jobs are loading', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        let release = () => {}
        const gate = new Promise<void>(resolve => { release = resolve })
        await page.route('**/api/jobs', async route => {
            await gate
            await route.fallback()
        })
        await page.goto(jobsPath)

        await expect(jobs.loading).toBeVisible()
        await expect(jobs.entries).toHaveCount(0)
        release()

        await expect(jobs.entries).toHaveCount(7)
        await expect(jobs.loading).toHaveCount(0)
    })

    test('says that the jobs could not be loaded and loads them again', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        let failing = true
        await page.route('**/api/jobs', route => failing
            ? route.fulfill({ status: 502, body: 'upstream connect error' })
            : route.fallback())
        await page.goto(jobsPath)

        await expect(jobs.loadFailed).toBeVisible()
        await expect(page.getByRole('alert')).toContainText('upstream connect error')
        await expect(jobs.entries).toHaveCount(0)
        failing = false
        await page.getByRole('button', { name: 'Try again' }).click()

        await expect(jobs.entries).toHaveCount(7)
        await expect(jobs.loadFailed).toHaveCount(0)
    })

    test('keeps the jobs and the runs when a reload fails, the notice is above them', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        let failing = false
        await page.route('**/api/jobs', route => failing
            ? route.fulfill({ status: 502, body: 'upstream connect error' })
            : route.fallback())
        await page.clock.install()
        await page.goto(`${jobPath(jobIds.every)}&refresh=1`)
        await expect(jobs.entries).toHaveCount(7)
        await pauseClock(page)

        failing = true
        await page.clock.runFor(1000)

        await expect(jobs.loadFailed).toBeVisible()
        await expect(page.getByRole('alert')).toContainText('the last successful load')
        await expect(jobs.entries).toHaveCount(7)
        await expect(jobs.job.name).toHaveText('every')
        const notice = (await jobs.loadFailed.boundingBox())!
        const list = (await jobs.list.boundingBox())!
        expect(notice.y).toBeLessThan(list.y)

        failing = false
        await page.getByRole('button', { name: 'Try again' }).click()
        await page.clock.runFor(1000)

        await expect(jobs.loadFailed).toHaveCount(0)
    })

    test('says that the runs could not be loaded in the log, the list of jobs stays', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.route('**/api/events?*', route => route.fulfill({ status: 500, body: 'store failure' }))
        await page.goto(`${jobsPath}#tab-runs`)

        await expect(log.log.getByRole('heading', { name: 'Runs could not be loaded' })).toBeVisible()
        await expect(jobs.runsTab).toBeVisible()
    })
})

test.describe('Jobs page: live update', () => {
    const arrivingRun = {
        id: '9001',
        traits: { namespace: 'job', name: 'every', jobId: jobIds.every },
        time: new Date().toISOString(),
        data: {
            schedule: '1m', maxRuns: 10, runs: 16, nextRun: '2025-05-01T09:00:00Z', duration: 1000, logs: [],
            tags: { name: 'every', file: 'every.js', fileKey: everyKey },
        },
    }

    // A new run of `every` in the answers of the events of that job, once `arrive()` was called. `loads()` counts the requests.
    async function serveArrivingRun(page: Page) {
        let arrived = false
        let loads = 0
        await page.route('**/api/events?*', async route => {
            loads++
            const response = await route.fetch()
            const url = new URL(route.request().url())
            if (!arrived || url.searchParams.get('traits[jobId]') !== jobIds.every || url.searchParams.has('failed')) {
                return route.fulfill({ response })
            }
            const body = await response.json()
            return route.fulfill({ response, json: { ...body, items: [arrivingRun, ...body.items], total: body.total + 1 } })
        })
        return { arrive: () => { arrived = true }, loads: () => loads }
    }

    test('shows a new job and keeps the selection, the filter, the focus and the scroll position', async ({ page }) => {
        let more = 50
        await serveJobs(page, () => jobs => moreJobs(jobs, more))
        await page.clock.install()
        await page.goto(`${jobPath(`${cronKey}-112`)}&refresh=1`)
        const { jobs } = useJobsPage(page)
        await jobs.filter.fill('zeta')
        await expect(jobs.entries).toHaveCount(50)
        await jobs.scrollTo(300)
        await expect.poll(() => jobs.scrollTop()).toBeGreaterThan(250)
        const scrolled = await jobs.scrollTop()
        await jobs.entry(`${cronKey}-112`).focus()
        await pauseClock(page)

        more = 51
        await page.clock.runFor(1000)

        await expect(jobs.entries).toHaveCount(51)
        await expect(jobs.entry(`${cronKey}-112`)).toHaveAttribute('aria-current', 'page')
        await expect(jobs.job.name).toHaveText('zeta-12')
        await expect(jobs.filter).toHaveValue('zeta')
        expect(Math.abs(await jobs.scrollTop() - scrolled)).toBeLessThan(2)
        await expect(jobs.entry(`${cronKey}-112`)).toBeFocused()
    })

    test('adds a new run at the top of the log of the job and on the right of the bars', async ({ page }) => {
        const events = await serveArrivingRun(page)
        const { jobs, log } = useJobsPage(page)
        await page.clock.install()
        await page.goto(`${jobPath(jobIds.every)}&refresh=1`)
        await expect(log.rows).toHaveCount(5)
        await expect(jobs.job.bar).toHaveCount(5)
        await pauseClock(page)

        events.arrive()
        await page.clock.runFor(1000)

        await expect(log.rows).toHaveCount(6)
        await expect(log.rows.first().locator('a[href$="/jobs/9001"]')).toHaveCount(1)
        await expect(jobs.job.bar).toHaveCount(6)
        await expect(jobs.job.bars).toHaveAccessibleName('1 of the last 6 runs failed')
        await expect(jobs.job.name).toHaveText('every')
    })

    test('Pause stops the log and the bars of the job, the countdown goes on', async ({ page }) => {
        const events = await serveArrivingRun(page)
        const { jobs, log } = useJobsPage(page)
        await page.clock.install()
        await page.goto(`${jobPath(jobIds.scheduledCron)}&refresh=1`)
        await expect(log.rows).toHaveCount(6)
        await expect(jobs.job.fact('Next run')).toContainText('(in ')
        await pauseClock(page)
        const before = countdownSeconds(await jobs.job.fact('Next run').textContent())

        await log.pause.click()
        await expect(log.paused).toBeVisible()
        await expect(log.resume).toBeVisible()
        const loads = events.loads()
        events.arrive()
        await runUntilJobsReloaded(page, 3000)

        expect(events.loads()).toBe(loads)
        await expect(log.paused).toBeVisible()
        await expect(log.rows).toHaveCount(6)
        await expect.poll(async () => countdownSeconds(await jobs.job.fact('Next run').textContent())).toBe(before - 3)
    })

    test('Pause of the job stands when the list of jobs reloads', async ({ page }) => {
        const events = await serveArrivingRun(page)
        const { jobs, log } = useJobsPage(page)
        await page.clock.install()
        await page.goto(`${jobPath(jobIds.every)}&refresh=1`)
        await expect(jobs.job.bar).toHaveCount(5)
        await pauseClock(page)
        await log.pause.click()
        const loads = events.loads()
        events.arrive()

        await runUntilJobsReloaded(page, 3000)

        await expect(log.paused).toBeVisible()
        expect(events.loads()).toBe(loads)
        await expect(jobs.job.bar).toHaveCount(5)
    })

    test('the countdown of the next run ticks every second', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.clock.install()
        await page.goto(jobPath(jobIds.scheduledCron))
        const nextRun = jobs.job.fact('Next run')
        await expect(nextRun).toContainText('(in ')
        await pauseClock(page)
        const before = countdownSeconds(await nextRun.textContent())

        await page.clock.runFor(3000)

        await expect.poll(async () => countdownSeconds(await nextRun.textContent())).toBe(before - 3)
    })

    test('the countdown of a job in the list and of the next runs ticks as well', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.clock.install()
        await page.goto(jobsPath)
        const seconds = async (text: string | null) => countdownSeconds(`(${text})`)
        const listed = jobs.next(jobs.entry(jobIds.scheduledCron))
        const next = jobs.nextRuns.locator('.next-run-countdown').nth(2)
        await expect(listed).toHaveText(countdown)
        await pauseClock(page)
        const before = await seconds(await listed.textContent())

        await page.clock.runFor(2000)

        await expect.poll(async () => seconds(await listed.textContent())).toBe(before - 2)
        await expect.poll(async () => seconds(await next.textContent())).toBe(before - 2)
    })

    test('says due when the time of a next run has come and no new data arrived', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await serveJobs(page, () => list => list.map(job => job.id === jobIds.every ? { ...job, nextRun: new Date(Date.now() + 2000).toISOString() } : job))
        await page.clock.install()
        await page.goto(jobsPath)
        await expect(jobs.next(jobs.entry(jobIds.every))).toHaveText(countdown)
        await pauseClock(page)

        await page.clock.runFor(4000)

        await expect(jobs.next(jobs.entry(jobIds.every))).toHaveText('due')
    })
})

test.describe('Jobs page: room', () => {
    test('shows both sides from 760 px', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.setViewportSize(withRoom(760))
        await page.goto(jobPath(jobIds.every))

        await expect(jobs.left).toBeVisible()
        await expect(jobs.job.name).toBeVisible()
        await expect(jobs.back).toHaveCount(0)
        await expect(jobs.overviewLink).toHaveCount(0)
    })

    test('shows the list below 760 px, with a link to the overview', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.setViewportSize(withRoom(759))
        await page.goto(jobsPath)

        await expect(jobs.entries).toHaveCount(7)
        await expect(jobs.right).toHaveCount(0)

        await jobs.overviewLink.click()

        await expect(jobs.failedLast).toBeVisible()
        await expect(jobs.left).toBeHidden()
        await jobs.back.click()
        await expect(jobs.entries).toHaveCount(7)
        await expect(jobs.right).toHaveCount(0)
    })

    test('shows a job in the full width below 760 px, with a button back to the jobs', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.setViewportSize(withRoom(759))
        await page.goto(jobsPath)

        await jobs.entry(jobIds.every).click()

        await expect(jobs.job.name).toBeVisible()
        await expect(jobs.left).toBeHidden()
        await expect(jobs.back).toHaveText('Jobs')
        await jobs.back.click()

        await expect(page).toHaveURL(new RegExp(`${jobsPath}(#tab-jobs)?$`))
        await expect(jobs.entries).toHaveCount(7)
        await expect(jobs.right).toHaveCount(0)
    })

    test('shows a run of a job in the full width below 760 px, with a button back to the job', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.setViewportSize(withRoom(759))
        await page.goto(jobPath(jobIds.every))

        await log.said(log.row('7002')).click()

        await expect(log.panel.element).toBeVisible()
        await expect(jobs.left).toBeHidden()
        const back = log.panel.element.getByRole('button', { name: 'every' })
        await expect(back).toBeVisible()
        await back.click()

        await expect(page).toHaveURL(new RegExp(`entry=${jobIds.every}$`))
        await expect(jobs.job.name).toBeVisible()
    })

    test('shows a run of the runs in the full width below 760 px, with a button back to the runs', async ({ page }) => {
        const { jobs, log } = useJobsPage(page)
        await page.setViewportSize(withRoom(759))
        await page.goto(`${jobsPath}#tab-runs`)

        await log.time(log.row('8134')).click()

        await expect(log.panel.element).toBeVisible()
        await expect(jobs.left).toBeHidden()
        const back = log.panel.element.getByRole('button', { name: 'Runs' })
        await expect(back).toBeVisible()
        await back.click()

        await expect(page).toHaveURL(new RegExp(`${jobsPath}#tab-runs$`))
        await expect(log.rows).toHaveCount(14)
        await expect(log.selectedRow).toHaveCount(0)
    })

    test('keeps the names of the next runs readable in a narrow overview', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.setViewportSize({ width: 390, height: 800 })
        await page.goto(jobsPath)
        await jobs.overviewLink.click()

        await expect(jobs.nextRunRows).toHaveCount(5)
        const names = jobs.nextRunRows.locator('.next-run-name')
        for (const name of await names.all()) {
            expect(await name.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
        }
    })

    test('has no button back to the runs where both sides are shown', async ({ page }) => {
        const { log } = useJobsPage(page)
        await page.setViewportSize(withRoom(760))
        await page.goto(`${jobsPath}?job=8134#tab-runs`)

        await expect(log.panel.element).toBeVisible()
        await expect(log.panel.element.getByRole('button', { name: 'Runs' })).toBeHidden()
    })

    test('leaves the duration out of the log of a job in a narrow right side', async ({ page }) => {
        const { log } = useJobsPage(page)
        await page.setViewportSize(withRoom(760))
        await page.goto(jobPath(jobIds.every))

        await expect(log.rows).toHaveCount(5)
        await expect(log.table.getByRole('columnheader', { name: 'Duration' })).toBeHidden()
        await expect(log.cellOf(log.row('7001'), 'status')).toBeVisible()
    })
})
