import type { Locator, Page } from '@playwright/test'

// The Timeline of the dashboard: the list of chains on the left (region "Timeline", its table "Chains") and on the right the
// selected chain (region "Chain") with the details of one of its events, which are the panel of the event's protocol (its name is
// passed to `panel`). An entry of the list is a chain, shown by its root. A step is an event of the chain.
export class TimelineModel {
    readonly left: Locator
    readonly table: Locator
    readonly entries: Locator
    readonly selectedEntry: Locator
    readonly protocols: Locator
    readonly paging: Locator
    readonly right: Locator
    readonly chain: Locator
    readonly steps: Locator
    readonly currentStep: Locator
    readonly newer: Locator
    readonly older: Locator
    readonly back: Locator

    constructor(private page: Page) {
        this.left = page.getByRole('region', { name: 'Timeline', exact: true })
        this.table = this.left.getByRole('table', { name: 'Chains' })
        this.entries = this.table.locator('tbody tr')
        this.selectedEntry = this.table.getByRole('row', { selected: true })
        this.protocols = this.left.getByRole('button', { name: /^Protocols/ })
        this.paging = this.left.getByText(/Showing \d+ of \d+ chains/)
        this.right = page.getByRole('region', { name: 'Chain', exact: true })
        this.chain = this.right.getByRole('list', { name: 'Events of the chain' })
        this.steps = this.chain.getByRole('listitem')
        this.currentStep = this.chain.locator('[aria-current="true"]')
        this.newer = this.right.getByRole('button', { name: 'Newer' })
        this.older = this.right.getByRole('button', { name: 'Older' })
        this.back = this.right.getByRole('button', { name: 'Timeline' })
    }

    // The entry of a chain, found by the link to the full view of its root.
    entry(href: string): Locator {
        return this.entries.filter({ has: this.page.locator(`a[href$="${href}"]`) })
    }

    // The line below the first line of an entry or a step: why it failed, or what it is.
    secondLine(row: Locator): Locator {
        return row.locator('.log-reason, .log-detail')
    }

    // The group of checkboxes of the Protocols menu.
    protocolMenu(): Locator {
        return this.left.getByRole('group', { name: 'Protocols' })
    }

    // The details of the selected event.
    panel(name: string): Locator {
        return this.right.getByRole('region', { name })
    }

    // The scroll area of the right side.
    get rightScroll(): Locator {
        return this.page.locator('.detail-scroll')
    }
}
