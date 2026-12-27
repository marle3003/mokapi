import type { Locator, Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'
import { JobLogModel } from '../models/job'
import { JobsPageModel } from '../models/job-overview'
import { useJobs } from '../components/job'
import { pauseClock } from '../helpers/clock'
import { formatDateTime } from '../helpers/format'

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
const every = { tags: { name: 'every', file: 'every.js', fileKey: '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21' } }
const plain = '8234'
const errorRun = '8134'
const warningRun = '81344'
const everyRun = { id: '7001', time: '2025-05-01T09:00:00Z' }
const everyError = { id: '7002', time: '2025-05-01T08:59:00Z' }
const zeroNextRun = '7003'
const customTags = '7004'

const jobsPath = '/dashboard/jobs'
// The log is the Runs tab of the Jobs page; without the hash the page opens the list of jobs.
const runsPath = `${jobsPath}#tab-runs`
// The runs of the job `every` of the mock, newest first: 7001, 7002 (error), 7006, 7008, 7010. Its id is the trait jobId of the runs.
const everyJob = '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21-0'
const everyPath = `${jobsPath}?entry=${everyJob}`
const cleanupOfEvery = '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21-1'
const jobPath = (id: string) => `/dashboard/jobs/${id}`

// The value of a fact of a run (the facts are a `dl`)
const fact = (parent: Locator, label: string) =>
    parent.locator('dt', { hasText: new RegExp(`^${label}$`) }).locator('xpath=following-sibling::dd[1]')

function useJobLog(page: Page) {
    return { ...layoutLocators(page), jobs: new JobsPageModel(page), log: new JobLogModel(page) }
}

// More than one page: the log has 14 runs.
async function usePageSize(page: Page, size: number) {
    await page.addInitScript(value => localStorage.setItem('page_size', value), String(size))
}
const usePageSize10 = (page: Page) => usePageSize(page, 10)

// A value of localStorage only on the first load of the tab, so a reload shows what the dashboard saved.
async function seedStorage(page: Page, key: string, value: unknown) {
    await page.addInitScript(([k, v]) => {
        if (!sessionStorage.getItem(`seeded-${k}`)) {
            sessionStorage.setItem(`seeded-${k}`, 'true')
            localStorage.setItem(k, v)
        }
    }, [key, JSON.stringify(value)])
}

test.use({
    viewport: { width: 1400, height: 720 },
})

test.describe('Job log: page', () => {
    test('shows the log with paging, chip, Pause and no collapse rows', async ({ page }) => {
        const { log } = useJobLog(page)
        await usePageSize10(page)
        await page.goto(`${jobsPath}?refresh=1#tab-runs`)

        await expect(log.rows).toHaveCount(10)
        await expect(log.log.getByText('Showing 10 of 14 runs')).toBeVisible()
        await expect(log.addFilter).toBeVisible()
        await expect(log.pause).toBeVisible()
        await expect(log.table.locator('.collapse-row')).toHaveCount(0)
        await expect(log.table.locator('[data-bs-toggle="collapse"]')).toHaveCount(0)
    })

    test('the log stays when a filter has no result', async ({ page }) => {
        const { log } = useJobLog(page)
        await seedStorage(page, 'job-jobs-filter', { name: 'unknown' })
        await page.goto(runsPath)

        await expect(log.log).toBeVisible()
        await expect(log.chips).toHaveText(['Name: unknown'])
        await expect(log.rows).toHaveCount(0)
    })

    test('Only failed without a failed run says Nothing matches the filter, and Clear filter keeps the chip of the job and shows the runs', async ({ page }) => {
        const { log } = useJobLog(page)
        // cleanup (every.js) has one run, which succeeded
        await page.goto(`${jobsPath}?entry=${cleanupOfEvery}&job=${customTags}#tab-runs`)
        await log.onlyFailed.click()

        await expect(log.log.getByRole('heading', { name: 'Nothing matches the filter' })).toBeVisible()
        await expect(log.log.getByRole('heading', { name: 'Nothing failed' })).toHaveCount(0)
        await log.log.getByRole('button', { name: 'Clear filter' }).click()

        await expect(log.onlyFailed).toHaveAttribute('aria-pressed', 'false')
        await expect(page.locator('.entry-chip-label')).toHaveText('Job: cleanup')
        await expect(log.rows).toHaveCount(1)
    })

    test('opens in a tab named Jobs', async ({ page }) => {
        const { tabs } = useJobLog(page)
        await page.goto(runsPath)

        await expect(tabs).toHaveText(['Jobs'])
    })

    test('the log can be pinned', async ({ page }) => {
        const { tabs, sidebar } = useJobLog(page)
        await page.goto(runsPath)

        await tabs.first().getByRole('button', { name: 'Pin Jobs' }).click()

        await expect(sidebar.getByRole('list', { name: 'Pinned' }).getByRole('listitem')).toHaveText(['Jobs'])
    })
})

test.describe('Job log: table', () => {
    // the left side is 520 px wide at most, which is too narrow for the duration (see `@container event-log`), the log in a job has it
    test('has the columns Time, Run and Status on the left, with no Duration and no Next Run', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Run', 'Status'])
    })

    test('a run shows its name with the schedule, then its last log message, and status and time', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        const row = log.row(everyRun.id)
        await expect(row.locator('.log-name')).toHaveText('every')
        await expect(row.locator('.log-schedule')).toHaveText('1m')
        await expect(log.detail(row)).toHaveText('fetched 12 items from https://mokapi.io/api')
        await expect(log.cellOf(row, 'status')).toHaveText('Success')
        await expect(log.time(row)).toHaveAttribute('title', formatDateTime(everyRun.time))
    })

    test('a run without logs says so in its second line', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await expect(log.detail(log.row(plain))).toHaveText('no logs')
        await expect(log.detail(log.row(customTags))).toHaveText('no logs')
    })

    test('a failed run shows its error in the row, a warning shows its message in the color of a warning, and is no failure', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await expect(log.reason(log.row(everyError.id))).toHaveText('connection refused')
        await expect(log.cellOf(log.row(everyError.id), 'status')).toHaveText('Error')
        await expect(log.cellOf(log.row(warningRun), 'status')).toHaveText('Warning')
        await expect(log.reason(log.row(warningRun))).toHaveText('a warning message, see https://mokapi.io')
        await expect(log.reason(log.row(warningRun))).toHaveClass(/warning/)
        await expect(log.onlyFailed).toHaveText('Only failed 2')
    })

    test('a row has exactly one link, the name, to the full view', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await expect(log.row(plain).getByRole('link')).toHaveCount(1)
        await expect(log.row(plain).getByRole('link')).toHaveText('cron3s')
        await expect(log.row(plain).getByRole('link')).toHaveAttribute('href', jobPath(plain))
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
    })

    test('a click on the name selects the row instead of leaving the log', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.row(errorRun).getByRole('link').click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`\\?job=${errorRun}#tab-runs$`))
    })

    test('the panel of a failed run starts with status and reason', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.time(log.row(everyError.id)).click()

        const why = log.panel.element.locator('.problem-why')
        await expect(why).toContainText('Error')
        await expect(why).toContainText('connection refused')
    })

    test('the head shows the number of the run with its limit and the name of the job', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.time(log.row(everyRun.id)).click()

        const panel = log.panel.element
        await expect(panel.locator('.job-kind')).toHaveText('Run 3 / 10')
        await expect(panel.getByRole('heading', { name: 'every', level: 2 })).toBeVisible()
    })

    test('the number of a run of a job without a limit is a plain number', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.time(log.row(plain)).click()
        await expect(log.panel.element.locator('.job-kind')).toHaveText('Run 1')

        await log.time(log.row(zeroNextRun)).click()
        await expect(log.panel.element.locator('.job-kind')).toHaveText('Run 4')
    })

    test('the facts show status, time, duration, schedule and the script of a run', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.time(log.row(everyRun.id)).click()

        const panel = log.panel.element
        await expect(fact(panel, 'Status')).toHaveText('Success')
        await expect(fact(panel, 'Time')).toHaveText(formatDateTime(everyRun.time))
        await expect(fact(panel, 'Duration')).toHaveText('1.5 s')
        await expect(fact(panel, 'Schedule')).toHaveText('every 1m')
        await expect(fact(panel, 'Script').getByRole('link', { name: 'every.js' })).toHaveAttribute('href', `/dashboard/config/${every.tags.fileKey}`)
    })

    test('a failed run has no status in its facts, its error box says it', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.time(log.row(everyError.id)).click()

        const panel = log.panel.element
        await expect(panel.locator('.problem-why')).toContainText('Error')
        await expect(fact(panel, 'Status')).toHaveCount(0)
        await expect(fact(panel, 'Time')).toHaveText(formatDateTime(everyError.time))
    })

    test('has no sub tabs, the logs follow the facts on the same page', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.time(log.row(plain)).click()

        await expect(log.panel.element.getByRole('tab')).toHaveCount(0)
        await expect(log.panel.element.getByRole('region', { name: 'Logs' })).toBeVisible()
    })

    test('shows the error once, above the facts, and the logs with their level as text and links in messages', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.time(log.row(errorRun)).click()

        const panel = log.panel.element
        await expect(panel.getByText('There was an error')).toHaveCount(1)
        await expect(panel.locator('.problem-why')).toContainText('There was an error')
        await expect(panel.locator('.run-logs > div > b')).toHaveText(['error'])
        await expect(panel.locator('.run-logs > div > span')).toContainText('an error message, see')
        await expect(panel.getByRole('link', { name: 'https://mokapi.io' })).toHaveAttribute('href', 'https://mokapi.io')
        const boxTop = (await panel.locator('.problem-why').boundingBox())!.y
        const factsTop = (await panel.locator('dl.job-facts').boundingBox())!.y
        expect(boxTop).toBeLessThan(factsTop)
    })

    test('shows a warning as the status and its log line with the level warn', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.time(log.row(warningRun)).click()

        const panel = log.panel.element
        await expect(fact(panel, 'Status')).toHaveText('Warning')
        await expect(panel.locator('.run-logs > div.warn > b')).toHaveText('warn')
        await expect(panel.getByText('a warning message, see')).toBeVisible()
        await expect(panel.getByRole('link', { name: 'https://mokapi.io' })).toBeVisible()
        await expect(panel.locator('.problem-why')).toHaveCount(0)
    })

    test('shows info and debug messages with their level as text', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.time(log.row(everyRun.id)).click()

        const logs = log.panel.element.locator('.run-logs > div')
        await expect(logs.locator('b')).toHaveText(['info', 'debug'])
        await expect(logs.locator('span')).toHaveText(['sync started', 'fetched 12 items from https://mokapi.io/api'])
    })

    test('shows the hint on console.log() for a run without logs', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.time(log.row(plain)).click()
        await expect(log.panel.element.getByText('This run logged nothing')).toBeVisible()
        await expect(log.panel.element.getByText('console.log()')).toBeVisible()

        await log.time(log.row(customTags)).click()
        await expect(log.panel.element.getByText('This run logged nothing')).toBeVisible()
        await expect(log.panel.element.getByRole('heading', { name: 'cleanup', level: 2 })).toBeVisible()
    })

    test('shows the error of a run with `logs: null` and the hint', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.time(log.row(everyError.id)).click()

        await expect(log.panel.element.locator('.problem-why')).toContainText('connection refused')
        await expect(log.panel.element.getByText('This run logged nothing')).toBeVisible()
    })

    test('Show in Timeline opens the Timeline with the run selected', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)
        await log.time(log.row(errorRun)).click()

        await log.panel.element.getByRole('link', { name: 'Show in Timeline' }).click()

        await expect(page).toHaveURL(new RegExp(`/dashboard/timeline\\?event=${errorRun}$`))
    })

    test('Full details replaces the log tab with a plain click', async ({ page }) => {
        const { tabs, log } = useJobLog(page)
        await page.goto(runsPath)
        await log.time(log.row(errorRun)).click()

        await log.panel.fullDetails.click()

        await expect(tabs).toHaveText(['Job'])
        await expect(page).toHaveURL(new RegExp(`/jobs/${errorRun}$`))
    })

    test('the full view opens from a row with the helper', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await useJobs(page).openFullView(log.time(log.row(everyRun.id)))

        await expect(page).toHaveURL(new RegExp(`/jobs/${everyRun.id}$`))
        await expect(page.getByRole('main').getByRole('heading', { name: 'every', level: 2 })).toBeVisible()
    })

    test('a run that does not exist shows the not found state in the panel', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(`${jobsPath}?job=unknown`)

        await expect(log.panel.element.getByRole('heading', { name: 'Run not found' })).toBeVisible()
        await expect(log.rows).toHaveCount(14)
    })
})

test.describe('Job log: full view', () => {
    test('shows the number of the run, the name, the error once, the facts and the logs', async ({ page }) => {
        await page.goto(jobPath(errorRun))

        const main = page.getByRole('main')
        await expect(main.locator('.job-kind')).toHaveText('Run 1 / 10')
        await expect(main.getByRole('heading', { name: 'cron', level: 2 })).toBeVisible()
        await expect(main.getByText('There was an error')).toHaveCount(1)
        await expect(main.locator('.problem-why')).toContainText('There was an error')
        await expect(fact(main, 'Status')).toHaveCount(0)
        await expect(main.getByRole('region', { name: 'Logs' }).getByText('an error message, see')).toBeVisible()
        await expect(fact(main, 'Schedule')).toHaveText('every 3s')
        await expect(fact(main, 'Duration')).toHaveText('2.3 s')
        await expect(fact(main, 'Script').getByRole('link', { name: 'cron.js' })).toHaveAttribute('href', `/dashboard/config/${cron.tags.fileKey}`)
        await expect(main.getByRole('link', { name: 'Show in Timeline' })).toBeVisible()
    })

    test('shows Jobs and the job name as breadcrumb, Jobs links to the job list', async ({ page }) => {
        const { breadcrumb } = useJobLog(page)
        await page.goto(jobPath(errorRun))

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Jobs', 'cron'])
        await expect(breadcrumb.getByRole('link', { name: 'Jobs' })).toHaveAttribute('href', jobsPath)
        await expect(breadcrumb.getByRole('link', { name: 'cron' })).toHaveCount(0)
    })

    test('shows the hint on console.log() for a run without logs', async ({ page }) => {
        await page.goto(jobPath(plain))

        await expect(page.getByRole('main').getByText('This run logged nothing')).toBeVisible()
    })

    test('an unknown run shows a message', async ({ page }) => {
        await page.goto(jobPath('unknown'))

        await expect(page.getByText('Run not found')).toBeVisible()
    })

    test('the tab is named Job and can be pinned', async ({ page }) => {
        const { tabs, sidebar } = useJobLog(page)
        await page.goto(jobPath(errorRun))
        await expect(tabs).toHaveText(['Job'])

        await tabs.first().getByRole('button', { name: 'Pin Job' }).click()

        const pinned = sidebar.getByRole('list', { name: 'Pinned' })
        await expect(pinned.getByRole('listitem')).toHaveText(['Job'])
        await expect(pinned.getByRole('link', { name: 'Job' })).toHaveAttribute('href', new RegExp(`${jobPath(errorRun)}$`))
    })

    test('the Jobs entry of the activity bar stays highlighted', async ({ page }) => {
        const { activityBar } = useJobLog(page)
        await page.goto(jobPath(errorRun))

        await expect(activityBar.getByRole('link', { name: 'Jobs' })).toHaveClass(/router-link-active/)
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
    })

    test('has no Name filter while the chip names the job', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(`${everyPath}&job=7002`)

        await expect(log.entryChip).toHaveText('Job: every')
        await expect(log.addFilter).toHaveCount(0)
    })

    test('the chip can only be removed: the run stays and the left side shows the runs of all jobs', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(`${everyPath}&job=7002`)
        await expect(log.rows).toHaveCount(5)

        await log.removeEntry.click()

        await expect(page).toHaveURL(new RegExp(`${jobsPath}\\?job=7002$`))
        await expect(log.entryChip).toHaveCount(0)
        await expect(log.rows).toHaveCount(14)
        await expect(log.selectedRow.locator('a[href$="/jobs/7002"]')).toHaveCount(1)
        await expect(log.panel.element).toContainText('connection refused')
    })

    test('the button back leads to the job, which shows its runs again', async ({ page }) => {
        const { jobs, log } = useJobLog(page)
        await page.goto(everyPath)
        await log.said(log.row('7002')).click()

        await log.panel.element.getByRole('button', { name: 'every' }).click()

        await expect(page).toHaveURL(new RegExp(`entry=${everyJob}$`))
        await expect(jobs.job.name).toHaveText('every')
        await expect(log.rows).toHaveCount(5)
        await expect(log.selectedRow).toHaveCount(0)
        await expect(jobs.entry(everyJob)).toHaveAttribute('aria-current', 'page')
    })

    test('Back leads to the job, too', async ({ page }) => {
        const { jobs, log } = useJobLog(page)
        await page.goto(everyPath)
        await log.said(log.row('7001')).click()
        await expect(log.panel.element).toBeVisible()

        await page.goBack()

        await expect(page).toHaveURL(new RegExp(`entry=${everyJob}$`))
        await expect(jobs.job.name).toBeVisible()
    })

    test('shows the runs of all jobs for a run whose job is not registered', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(`${jobsPath}?entry=gone&job=8134`)

        await expect(log.entryChip).toHaveCount(0)
        await expect(log.rows).toHaveCount(14)
        await expect(log.panel.element).toContainText('There was an error')
    })

    test('the arrow keys, Newer and Older step through the runs of the job', async ({ page }) => {
        const { log } = useJobLog(page)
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
    })

    test('Older and Newer are disabled at the ends of the runs of the job', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(`${everyPath}&job=7010`)

        await expect(log.panel.element.getByRole('button', { name: 'Older' })).toBeDisabled()
        await expect(log.panel.element.getByRole('button', { name: 'Newer' })).toBeEnabled()
    })

    test('Escape closes the run and shows the job, on a job without a run it does nothing', async ({ page }) => {
        const { jobs, log } = useJobLog(page)
        await page.goto(`${everyPath}&job=7002`)
        await expect(log.panel.element).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(log.panel.element).toHaveCount(0)
        await expect(page).not.toHaveURL(/job=/)
        await expect(jobs.job.name).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(page).toHaveURL(new RegExp(`entry=${everyJob}$`))
        await expect(jobs.job.name).toBeVisible()
    })

    test('stays on the page of the log: Newer and Older go on from the page that the click opened', async ({ page }) => {
        await usePageSize(page, 2)
        const { log } = useJobLog(page)
        await page.goto(everyPath)
        await page.locator('.page-link', { hasText: /^2$/ }).click()

        await log.said(log.rows.first()).click()
        await expect(page).toHaveURL(/job=7006$/)
        await expect(log.rows).toHaveCount(2)
        await log.panel.element.getByRole('button', { name: 'Older' }).click()

        await expect(page).toHaveURL(/job=7008$/)
        await expect(log.rows).toHaveCount(2)
    })

    test('Show in Timeline of a run of a job opens the Timeline with the run', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(`${everyPath}&job=7002`)

        await log.panel.element.getByRole('link', { name: 'Show in Timeline' }).click()

        await expect(page).toHaveURL(/\/dashboard\/timeline\?event=7002$/)
    })
})

test.describe('Job log: old links', () => {
    test('?job=<id> shows the run with the runs of all jobs', async ({ page }) => {
        const { jobs, log } = useJobLog(page)
        await page.goto(`${jobsPath}?job=${errorRun}`)

        await expect(jobs.runsTab).toHaveAttribute('aria-selected', 'true')
        await expect(log.rows).toHaveCount(14)
        await expect(log.panel.element).toContainText('There was an error')
    })

    test('#tab-jobs shows the list of jobs and #tab-runs the runs', async ({ page }) => {
        const { jobs, log } = useJobLog(page)
        await page.goto(`${jobsPath}#tab-jobs`)
        await expect(jobs.entries).toHaveCount(7)

        await page.goto(runsPath)

        await expect(log.rows).toHaveCount(14)
    })

    test('/dashboard/jobs/:id is the full view of the run', async ({ page }) => {
        await page.goto(jobPath(errorRun))

        await expect(page.getByRole('main').getByRole('heading', { name: 'cron', level: 2 })).toBeVisible()
        await expect(page.getByRole('main').locator('.job-kind')).toHaveText('Run 1 / 10')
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

    test('the popover suggests the names of the loaded rows', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)
        await expect(log.rows).toHaveCount(14)

        const popover = await log.openAddFilter('Name')

        const names = await popover.locator('datalist option').evaluateAll(options => options.map(o => (o as HTMLOptionElement).value))
        expect(names).toEqual(['cleanup', 'cron', 'every'])
    })

    test('the suggestions follow the loaded rows', async ({ page }) => {
        const { log } = useJobLog(page)
        await seedStorage(page, 'job-jobs-filter', { name: 'cron' })
        await page.goto(runsPath)
        await expect(log.rows).toHaveCount(8)

        await log.chip('Name: cron').edit.click()

        const names = await page.getByRole('dialog', { name: 'Name', exact: true }).locator('datalist option')
            .evaluateAll(options => options.map(o => (o as HTMLOptionElement).value))
        expect(names).toEqual(['cron'])
    })

    test('the Name chip is the only filter on offer', async ({ page }) => {
        const { log } = useJobLog(page)
        await page.goto(runsPath)

        await log.addFilter.click()

        await expect(log.addFilterMenu.getByRole('menuitem')).toHaveText(['Name'])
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
