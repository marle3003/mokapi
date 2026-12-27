import type { Locator, Page } from '@playwright/test'
import { EventLogModel } from './log'

// The log of the runs on the Jobs page: region "Recent Jobs", panel "Job details". The log on the left of the page (tab Runs) has the
// chip of its job and two lines per row, the log in a job has one line.
export class JobLogModel extends EventLogModel<'Name'> {
    constructor(page: Page) {
        super(page, { log: 'Recent Jobs', panel: 'Job details' })
    }

    // The row of a run, found by the link to its full view.
    row(id: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="/jobs/${id}"]`) })
    }

    // The first line of a row in a job: what the run said, the reason of its failure or its last log message.
    said(row: Locator): Locator {
        return row.locator('.log-entry .log-name')
    }
}
