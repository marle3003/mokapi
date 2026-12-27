import type { Locator, Page } from '@playwright/test'

// The Jobs page: two sides like a service. On the left (region "Jobs and runs") the tabs Jobs with their number and Runs, then the
// list of jobs (region "Jobs", one link per job) or the log of the runs (`JobLogModel`). On the right (`.detail-side`) the
// overview, a job or a run.
export class JobsPageModel {
    readonly left: Locator
    readonly jobsTab: Locator
    readonly runsTab: Locator
    readonly list: Locator
    readonly filter: Locator
    readonly onlyFailed: Locator
    readonly entries: Locator
    readonly scroller: Locator
    readonly overviewLink: Locator
    readonly right: Locator
    readonly back: Locator
    readonly failedLast: Locator
    readonly failedRuns: Locator
    readonly nextRuns: Locator
    readonly nextRunRows: Locator
    readonly loading: Locator
    readonly loadFailed: Locator
    readonly emptyState: Locator
    readonly job: JobViewModel

    constructor(private page: Page) {
        this.left = page.getByRole('region', { name: 'Jobs and runs', exact: true })
        this.jobsTab = this.left.getByRole('tab', { name: /^Jobs/ })
        this.runsTab = this.left.getByRole('tab', { name: 'Runs', exact: true })
        this.list = this.left.getByRole('region', { name: 'Jobs', exact: true })
        this.filter = this.list.getByRole('searchbox', { name: 'Filter jobs' })
        this.onlyFailed = this.list.getByRole('button', { name: /^Only failed/ })
        this.entries = this.list.locator('a.entry-link')
        this.scroller = this.list.locator('.entry-scroll')
        this.overviewLink = this.left.getByRole('button', { name: /^Overview/ })
        this.right = page.locator('.detail-side')
        this.back = this.right.locator('.detail-back')
        this.failedLast = this.right.getByRole('region', { name: 'Failed last' })
        this.failedRuns = this.failedLast.locator('li.failed-row')
        this.nextRuns = this.right.getByRole('region', { name: 'Next runs' })
        this.nextRunRows = this.nextRuns.getByRole('listitem')
        this.loading = page.getByText('Loading jobs...')
        this.loadFailed = page.getByRole('heading', { name: 'Jobs could not be loaded' })
        this.emptyState = page.getByText('No jobs defined')
        this.job = new JobViewModel(this.right)
    }

    // The link of a job in the list, found by its id (two jobs can have the same name).
    entry(id: string): Locator {
        return this.list.locator(`a.entry-link[data-entry="${id}"]`)
    }

    name(entry: Locator): Locator {
        return entry.locator('.job-row-name')
    }

    schedule(entry: Locator): Locator {
        return entry.locator('.job-row-schedule')
    }

    failed(entry: Locator): Locator {
        return entry.locator('.entry-failed')
    }

    next(entry: Locator): Locator {
        return entry.locator('.job-row-next')
    }

    async scrollTop(): Promise<number> {
        return this.scroller.evaluate(el => el.scrollTop)
    }

    async scrollTo(top: number): Promise<void> {
        await this.scroller.evaluate((el, value) => { el.scrollTop = value }, top)
    }
}

// A job on the right side: name, facts, the bars of its last runs and the log of its runs (`JobLogModel`).
export class JobViewModel {
    readonly kind: Locator
    readonly name: Locator
    readonly note: Locator
    readonly runs: Locator
    readonly bars: Locator
    readonly bar: Locator
    readonly barsNote: Locator
    readonly olderGone: Locator
    readonly notRunYet: Locator
    readonly notFound: Locator

    constructor(private side: Locator) {
        this.kind = side.locator('.job-kind')
        this.name = side.locator('h2.job-name')
        this.note = side.locator('.job-state-note')
        this.runs = side.getByRole('region', { name: 'Runs', exact: true })
        this.bars = side.getByRole('img', { name: /runs failed$/ })
        this.bar = side.locator('.run-bar')
        this.barsNote = side.locator('.run-bars-note')
        this.olderGone = side.getByText('Older runs are no longer kept.')
        this.notRunYet = side.getByText(/^Not run yet\./)
        this.notFound = side.getByRole('heading', { name: 'Job not found' })
    }

    // The value of a fact (`dt` and `dd`) of the job or run.
    fact(label: string): Locator {
        return this.side.locator('dt', { hasText: new RegExp(`^${label}$`) }).locator('xpath=following-sibling::dd[1]')
    }
}
