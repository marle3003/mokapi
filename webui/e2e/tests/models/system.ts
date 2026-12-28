import type { Locator, Page } from '@playwright/test'
import { layoutLocators } from './layout'

// The System view: the memory of Mokapi and how it was started. It sits at the bottom of the activity bar and is one view for
// the overview, every store and the startup values (`/dashboard/system`, `/dashboard/system/stores/...`, `/dashboard/system/startup`).
// Two sides like a service: on the left (region "System") the header, the tabs Memory and Startup and the list, on the right
// (`.detail-side`) the overview, an API or the default size.
export class SystemModel {
    readonly layout: ReturnType<typeof layoutLocators>
    readonly icon
    readonly left: Locator
    readonly right: Locator
    readonly back: Locator
    readonly entries: Locator
    readonly scroller: Locator
    readonly overviewEntry: Locator
    readonly titleLink: Locator
    readonly memoryTab: Locator
    readonly startupTab: Locator
    readonly refresh: Locator

    constructor(private page: Page) {
        this.layout = layoutLocators(page)
        this.icon = this.layout.activityBar.getByRole('link', { name: 'System' })
        this.left = page.getByRole('region', { name: 'System', exact: true })
        this.right = page.locator('.detail-side')
        this.back = this.right.locator('.detail-back')
        this.entries = this.left.locator('a.entry-link')
        this.scroller = this.left.locator('.entry-scroll')
        this.overviewEntry = this.entry('overview')
        this.titleLink = this.left.getByRole('heading', { level: 2 }).getByRole('link', { name: 'System', exact: true })
        this.memoryTab = this.left.getByRole('tab', { name: 'Memory', exact: true })
        this.startupTab = this.left.getByRole('tab', { name: 'Startup', exact: true })
        this.refresh = this.left.getByRole('button', { name: 'Refresh' })
    }

    // An entry of the list by its key: `overview`, `<type>/<name>` of an API, or the store (`default`, `logs`, `jobs`, ...).
    // An arrow function, so that a spec can take it out of the model.
    readonly entry = (key: string): Locator => this.left.locator(`a.entry-link[data-entry="${key}"]`)

    // The names in the list, from the top, as the user reads them
    async names(): Promise<string[]> {
        return this.entries.locator('.entry-name').allInnerTexts()
    }

    // The warning of the overview: it says that the event stores can outgrow the container, and its button leads to the API that grows the most.
    get warning(): Locator {
        return this.right.getByRole('status').filter({ hasText: 'Event stores can outgrow the container' })
    }

    // Change size of an API or of the default size
    get changeSize(): Locator {
        return this.right.getByRole('region', { name: 'Change size', exact: true })
    }

    get newSize(): Locator {
        return this.right.getByRole('textbox', { name: 'New size' })
    }

    // the snippet that is shown, and the forms to choose from
    get snippet(): Locator {
        return this.changeSize.locator('pre')
    }

    get copy(): Locator {
        return this.changeSize.locator('.system-snippet button')
    }

    form(name: 'Config file' | 'CLI' | 'Environment'): Locator {
        return this.changeSize.getByRole('button', { name, exact: true })
    }

    // an arrow function, so that a spec can take it out of the model
    readonly heading = (name: string | RegExp) => this.right.getByRole('heading', { level: 2, name })

    async scrollTop(): Promise<number> {
        return this.scroller.evaluate(el => el.scrollTop)
    }

    async scrollTo(top: number): Promise<void> {
        await this.scroller.evaluate((el, value) => { el.scrollTop = value }, top)
    }
}
