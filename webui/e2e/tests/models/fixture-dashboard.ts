import { test as base } from '@playwright/test'
import { DashboardModel } from './dashboard'

type DashboardFixture = {
    dashboard: DashboardModel
}

export { expect } from '@playwright/test'

export const test = base.extend<DashboardFixture>({
    page: async ({ page }, use) => {
        await use(page)
        // polling route handlers may still be awaiting route.fetch when the test ends
        await page.unrouteAll({ behavior: 'ignoreErrors' })
    },
    dashboard: async ({page}, use) => {
        const dashboard = new DashboardModel(page)
        await use(dashboard)
    },
})
