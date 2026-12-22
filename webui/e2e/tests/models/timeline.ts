import type { Locator, Page } from '@playwright/test'

// The Timeline of the dashboard: region "Timeline", its table of roots and effects, and the detail
// panel of the selected row, which is the panel of the row's protocol (its name is passed to `panel`).
// The columns are Time, Protocol, Event, Status, Source and Chain.
export class TimelineModel {
    readonly region: Locator
    readonly table: Locator
    readonly rows: Locator
    readonly roots: Locator
    readonly selectedRow: Locator
    readonly protocols: Locator
    readonly onlyChains: Locator
    readonly pause: Locator
    readonly resume: Locator
    readonly paused: Locator
    readonly paging: Locator

    constructor(private page: Page) {
        this.region = page.getByRole('region', { name: 'Timeline' })
        this.table = this.region.getByRole('table', { name: 'Timeline' })
        this.rows = this.table.locator('tbody tr')
        this.roots = this.table.locator('tbody tr[data-depth="0"]')
        this.selectedRow = this.table.getByRole('row', { selected: true })
        this.protocols = this.region.getByRole('button', { name: /^Protocols/ })
        this.onlyChains = this.region.getByRole('switch', { name: 'Only chains' })
        this.pause = this.region.getByRole('button', { name: 'Pause', exact: true })
        this.resume = this.region.getByRole('button', { name: 'Resume', exact: true })
        this.paused = this.region.getByText('Paused', { exact: true })
        this.paging = this.region.getByText(/Showing \d+ of \d+ root events/)
    }

    // The row of an event, found by the link to its full view.
    row(href: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="${href}"]`) })
    }

    // The next `count` rows below a root: its effects, as long as the chain has that many.
    effects(root: Locator, count: number): Locator {
        return root.locator(`xpath=following-sibling::tr[position() <= ${count}]`)
    }

    cells(row: Locator): Locator {
        return row.getByRole('cell')
    }

    // The group of checkboxes of the Protocols menu.
    protocolMenu(): Locator {
        return this.region.getByRole('group', { name: 'Protocols' })
    }

    panel(name: string): Locator {
        return this.page.getByRole('region', { name })
    }
}
