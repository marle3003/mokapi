import type { Locator, Page } from '@playwright/test'

// The overview of the new layout: heading with uptime and memory, the table of problems, the
// detail panel of the selected row and the tiles of the protocols.
export class OverviewModel {
    readonly heading: Locator
    readonly runtime: Locator
    readonly table: Locator
    readonly rows: Locator
    readonly selectedRow: Locator
    readonly showAll: Locator
    readonly showLatest: Locator
    readonly panel: Locator
    readonly tileList: Locator
    readonly tiles: Locator

    constructor(private page: Page) {
        const view = page.locator('.overview-page')
        this.heading = view.getByRole('heading', { level: 2 })
        this.runtime = view.locator('.overview-runtime')
        this.table = view.getByRole('table', { name: 'Problems' })
        this.rows = this.table.locator('tbody tr')
        this.selectedRow = this.table.getByRole('row', { selected: true })
        this.showAll = view.getByRole('button', { name: /^Show all \d+ problems$/ })
        this.showLatest = view.getByRole('button', { name: 'Show the latest 5' })
        this.panel = page.getByRole('region', { name: 'Problem details' })
        this.tileList = view.getByRole('navigation', { name: 'Protocols' })
        this.tiles = this.tileList.getByRole('link')
    }

    // The link of a row, which is its title.
    link(row: Locator): Locator {
        return row.getByRole('link')
    }

    tile(label: string): Locator {
        return this.tiles.filter({ has: this.page.getByText(label, { exact: true }) })
    }
}
