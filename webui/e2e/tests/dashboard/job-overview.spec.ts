import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'
import { JobLogModel } from '../models/job'
import { JobsPageModel } from '../models/job-overview'
import { pauseClock } from '../helpers/clock'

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
const jobIds = {
    cleanupOfCron: `${cronKey}-3`,
    cleanupOfEvery: `${everyKey}-1`,
    finishedCron: `${cronKey}-1`,
    every: `${everyKey}-0`,
}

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
})

test.describe('Jobs page: list', () => {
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

    test('a click on a job shows it on the right and marks it, the list stays', async ({ page }) => {
        const { jobs } = useJobsPage(page)
        await page.goto(jobsPath)

        await jobs.entry(jobIds.every).click()

        await expect(page).toHaveURL(new RegExp(`${jobsPath}\\?entry=${jobIds.every}$`))
        await expect(jobs.entry(jobIds.every)).toHaveAttribute('aria-current', 'page')
        await expect(jobs.job.name).toHaveText('every')
        await expect(jobs.entries).toHaveCount(7)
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

test.describe('Jobs page: bars', () => {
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
})

test.describe('Jobs page: address', () => {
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
})

test.describe('Jobs page: states', () => {
    test('the Activity Bar shows Jobs without a job metric', async ({ page }) => {
        const { activityBar, jobs } = useJobsPage(page)
        await page.route('**/api/metrics/app', route => route.fulfill({ json: [] }))
        await page.route('**/api/jobs', route => route.fulfill({ json: [] }))
        await page.goto('/dashboard')

        await activityBar.getByRole('link', { name: 'Jobs' }).click()

        await expect(page).toHaveURL(/\/dashboard\/jobs/)
        await expect(jobs.emptyState).toBeVisible()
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
})

test.describe('Jobs page: live update', () => {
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
})

test.describe('Jobs page: room', () => {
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

    test('leaves the duration out of the log of a job in a narrow right side', async ({ page }) => {
        const { log } = useJobsPage(page)
        await page.setViewportSize(withRoom(760))
        await page.goto(jobPath(jobIds.every))

        await expect(log.rows).toHaveCount(5)
        await expect(log.table.getByRole('columnheader', { name: 'Duration' })).toBeHidden()
        await expect(log.cellOf(log.row('7001'), 'status')).toBeVisible()
    })
})
