import type { Locator, Page } from '@playwright/test'

export type Noun = 'paths' | 'webhooks' | 'topics' | 'channels' | 'mailboxes'

// The list of a service on its left side (paths, webhooks, topics, channels, mailboxes): one link per entry.
export class EntryListModel {
    readonly region: Locator
    readonly filter: Locator
    readonly scroller: Locator
    readonly links: Locator

    constructor(page: Page, noun: Noun = 'paths') {
        const label = noun.charAt(0).toUpperCase() + noun.slice(1)
        this.region = page.getByRole('region', { name: label, exact: true })
        this.filter = page.getByRole('searchbox', { name: `Filter ${noun}` })
        this.scroller = this.region.locator('.entry-scroll')
        this.links = this.region.getByRole('link')
    }

    // The link of an entry by its name. The name is followed by "deprecated", "2 failed" or the count.
    entry(name: string): Locator {
        const escaped = name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
        return this.links.filter({ hasText: new RegExp(`^\\s*${escaped}(\\s|$)`) })
    }

    async scrollTop(): Promise<number> {
        return this.scroller.evaluate(el => el.scrollTop)
    }

    async scrollTo(top: number): Promise<void> {
        await this.scroller.evaluate((el, value) => { el.scrollTop = value }, top)
    }
}

// The two sides of a service: the right side with the entry or the overview, and its button back.
export class ServiceSidesModel {
    readonly left: Locator
    readonly right: Locator
    readonly back: Locator

    constructor(page: Page, service: string) {
        this.left = page.getByRole('region', { name: service, exact: true })
        this.right = page.locator('.detail-side')
        this.back = this.right.locator('.detail-back')
    }
}
