import type { Locator, Page } from '@playwright/test'

// The accessible names of a log: the region (and table) of the log and the region of its detail panel.
export interface LogNames {
    log: string | RegExp
    panel: string
    // where the chips and Pause are, if not inside the log region
    toolbar?: (page: Page) => Locator
}

// A log with its detail panel, filter chips and Pause button, the same for every protocol. The
// accessible names are the contract of the UI: the log region (table, chips, Pause), the panel
// region beside it, list "Active filters", button "Add filter". `Field` are the names of the
// filter fields in the "Add filter" menu.
export class LogModel<Field extends string = string> {
    readonly log: Locator
    readonly table: Locator
    readonly rows: Locator
    readonly selectedRow: Locator
    readonly panel: LogPanelModel
    readonly chips: Locator
    readonly addFilter: Locator
    readonly addFilterMenu: Locator
    readonly pause: Locator
    readonly resume: Locator
    readonly paused: Locator

    constructor(protected page: Page, names: LogNames) {
        this.log = page.getByRole('region', { name: names.log })
        this.table = this.log.getByRole('table', { name: names.log })
        this.rows = this.table.locator('tbody tr')
        this.selectedRow = this.table.getByRole('row', { selected: true })
        this.panel = new LogPanelModel(page.getByRole('region', { name: names.panel }))
        const toolbar = names.toolbar?.(page) ?? this.log
        this.chips = toolbar.getByRole('list', { name: 'Active filters' }).getByRole('listitem')
        this.addFilter = toolbar.getByRole('button', { name: 'Add filter' })
        this.addFilterMenu = page.getByRole('menu')
        this.pause = toolbar.getByRole('button', { name: 'Pause', exact: true })
        this.resume = toolbar.getByRole('button', { name: 'Resume', exact: true })
        this.paused = toolbar.getByText('Paused', { exact: true })
    }

    chip(label: string): FilterChipModel {
        return new FilterChipModel(this.chips.filter({ hasText: label }), label)
    }

    // Opens the popover of a field through "Add filter". The popover is a dialog named like the field.
    async openAddFilter(field: Field): Promise<Locator> {
        await this.addFilter.click()
        await this.addFilterMenu.getByRole('menuitem', { name: field, exact: true }).click()
        return this.page.getByRole('dialog', { name: field, exact: true })
    }
}

// A log built on EventLog.vue: the HTTP request log, the protocol logs and the job log. Its toolbar is
// above the log region. The client logs have no "Only failed", and `entry`, `detail` and `reason` are of
// the two-line rows, which the HTTP request log doesn't have.
export class EventLogModel<Field extends string = string> extends LogModel<Field> {
    readonly onlyFailed: Locator
    // the log on the left of a service: the entry that it is filtered by (a path, a webhook, a topic) with its x, and the icon that opens it as a tab
    readonly entryChip: Locator
    readonly removeEntry: Locator
    readonly openAsTab: Locator

    constructor(page: Page, names: Omit<LogNames, 'toolbar'>) {
        const eventLog = (p: Page) => p.locator('.event-log').filter({ has: p.getByRole('region', { name: names.log }) })
        const toolbar = (p: Page) => eventLog(p).locator('.log-toolbar')
        super(page, { ...names, toolbar })
        this.onlyFailed = toolbar(page).getByRole('button', { name: /^Only failed/ })
        this.entryChip = eventLog(page).locator('.entry-chip')
        this.removeEntry = this.entryChip.getByRole('button', { name: /^Remove / })
        this.openAsTab = toolbar(page).getByRole('link', { name: 'Open as tab' })
    }

    // The cells of a row by their class: columns that are hidden for lack of room would shift positions.
    cellOf(row: Locator, column: 'time' | 'main' | 'service' | 'status' | 'duration'): Locator {
        return row.locator(`td.log-${column}`)
    }

    time(row: Locator): Locator {
        return this.cellOf(row, 'time')
    }

    // The first line of a row: its link or button.
    entry(row: Locator): Locator {
        return row.locator('.log-entry')
    }

    // The second line of a row, and the reason that takes its place for a failed entry.
    detail(row: Locator): Locator {
        return row.locator('.log-detail')
    }

    reason(row: Locator): Locator {
        return row.locator('.log-reason')
    }
}

export class LogPanelModel {
    readonly closeButton: Locator
    readonly fullDetails: Locator
    readonly tabs: Locator
    readonly content: Locator

    constructor(readonly element: Locator) {
        this.closeButton = element.getByRole('button', { name: 'Close', exact: true })
        this.fullDetails = element.getByRole('link', { name: 'Full details' })
        this.tabs = element.getByRole('tab')
        this.content = element.getByRole('tabpanel')
    }

    tab(name: string): Locator {
        return this.element.getByRole('tab', { name, exact: true })
    }
}

export class FilterChipModel {
    readonly edit: Locator
    readonly remove: Locator

    constructor(readonly element: Locator, label: string) {
        this.edit = element.getByRole('button', { name: label, exact: true })
        this.remove = element.getByRole('button', { name: `Remove ${label}`, exact: true })
    }
}
