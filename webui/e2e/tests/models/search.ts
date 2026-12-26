import type { Locator, Page } from '@playwright/test'

// The search of the dashboard: the input, the chips and the results in the region "Search" on the left, and on the right
// the region "Result" with Previous, Next and Open as tab above the view of the selected result.
export class SearchModel {
    readonly left: Locator
    readonly input: Locator
    readonly clear: Locator
    readonly searchAgain: Locator
    // the live region above the list, it is there before the first notice (empty)
    readonly notice: Locator
    // the button of the notice, outside of the live region
    readonly show: Locator
    readonly chips: Locator
    readonly protocol: Locator
    readonly scroller: Locator
    readonly rows: Locator
    readonly selectedRow: Locator
    readonly tipsToggle: Locator
    readonly tips: Locator
    readonly examples: Locator
    // what the list says instead of results: Searching..., nothing found, a failure, a text that can't be read
    readonly alert: Locator
    readonly right: Locator
    readonly previous: Locator
    readonly next: Locator
    readonly openAsTab: Locator
    readonly back: Locator
    // the name of what is shown on the right: a topic, a channel, an entry of a directory, a path (not the heading, whose name is its kind)
    readonly title: Locator

    constructor(private page: Page) {
        this.left = page.getByRole('region', { name: 'Search', exact: true })
        this.input = this.left.getByRole('textbox', { name: 'Search' })
        this.clear = this.left.getByRole('button', { name: 'Clear search' })
        this.searchAgain = this.left.getByRole('button', { name: 'Search again' })
        this.notice = this.left.locator('.search-notice').getByRole('status')
        this.show = this.left.getByRole('button', { name: 'Show new results' })
        this.chips = this.left.getByRole('group', { name: 'What to show' })
        this.protocol = this.left.getByRole('combobox', { name: 'Protocol' })
        this.scroller = this.left.locator('.search-scroll')
        this.rows = this.left.locator('a.search-item')
        this.selectedRow = this.left.locator('a.search-item[aria-current="true"]')
        this.tipsToggle = this.left.getByRole('button', { name: /search tips$/i })
        this.tips = this.left.getByRole('region', { name: 'Search tips' })
        this.examples = this.left.getByRole('list', { name: 'Example queries' }).getByRole('button')
        this.alert = this.left.getByRole('alert')
        this.right = page.getByRole('region', { name: 'Result', exact: true })
        this.previous = this.right.getByRole('button', { name: 'Previous' })
        this.next = this.right.getByRole('button', { name: 'Next' })
        this.openAsTab = this.right.getByRole('link', { name: 'Open as tab' })
        this.back = this.right.getByRole('button', { name: 'Results' })
        this.title = this.right.locator('.detail-name, .path-title')
    }

    chip(name: string): Locator {
        return this.chips.getByRole('button', { name: new RegExp(`^${name}`) })
    }

    // the row of a result by its title (the first line), the title of a request is its path and query
    row(title: string | RegExp, badge?: string): Locator {
        const rows = this.rows.filter({ has: this.page.locator('.search-item-title', { hasText: title }) })
        return badge ? rows.filter({ has: this.page.locator('.badge', { hasText: new RegExp(`^${badge}$`) }) }) : rows
    }

    group(name: string): Locator {
        return this.left.getByRole('region', { name, exact: true })
    }

    async scrollTop(): Promise<number> {
        return this.scroller.evaluate(el => el.scrollTop)
    }

    // What a panel or view says without the actions above it (Full details, Previous, Next), to compare two places that show it
    async content(region: Locator, ...without: string[]): Promise<string> {
        return region.evaluate((el, selectors) => {
            const copy = el.cloneNode(true) as HTMLElement
            for (const selector of selectors) {
                copy.querySelectorAll(selector).forEach(e => e.remove())
            }
            return (copy.textContent ?? '').replace(/\s+/g, ' ').trim()
        }, ['.log-detail-actions', '.search-detail-actions', ...without])
    }
}
