import { test, expect } from '../models/fixture-website'
import { TimelineModel } from '../models/timeline'

test.use({ colorScheme: 'light' })
// reset storage state
test.use({ storageState: { cookies: [], origins: [] } });

test.describe('Timeline in the demo dashboard', () => {
    test('the order request shows both Kafka messages of its handler as effects', async ({ page, baseURL }) => {
        const dashboardPath = baseURL === 'http://localhost:8080' ? '/dashboard' : '/dashboard-demo'
        // every root on one page
        await page.addInitScript(() => localStorage.setItem('page_size', '1000'))
        await page.goto(`${dashboardPath}/timeline`)
        const timeline = new TimelineModel(page)

        // POST /store/order of the Petstore script produces to order-topic and, after 2 s, to shipments.eu.updates
        const root = timeline.roots.filter({ hasText: 'POST /store/order' })
        await expect(root).toHaveCount(1)
        await expect(timeline.cells(root).nth(5)).toHaveText('3 events')
        const effects = timeline.effects(root, 2)
        await expect(effects.locator('td:nth-child(2)')).toHaveText(['Kafka', 'Kafka'])
        await expect(effects.locator('td:nth-child(3)')).toHaveText([/^order-topic/, /^shipments\.eu\.updates/])
        await expect(effects.nth(0).locator('td:first-child')).toHaveText(/^\+\d+ ms$/)
        await expect(effects.nth(1).locator('td:first-child')).toHaveText(/^\+2\.\d s$/)
        await expect(effects.locator('td:nth-child(5)')).toHaveText(['petstore.ts', 'petstore.ts'])
    })

    test('the Timeline has an entry in the Activity Bar', async ({ page, baseURL }) => {
        const dashboardPath = baseURL === 'http://localhost:8080' ? '/dashboard' : '/dashboard-demo'
        await page.goto(dashboardPath)

        await page.getByRole('navigation', { name: 'Activity bar' }).getByRole('link', { name: 'Timeline' }).click()

        await expect(page).toHaveURL(new RegExp(`${dashboardPath}/timeline$`))
        await expect(new TimelineModel(page).region).toBeVisible()
    })
})
