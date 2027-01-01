import { test, expect } from '../models/fixture-website'
import { TimelineModel } from '../models/timeline'

test.use({ colorScheme: 'light' })
// reset storage state
test.use({ storageState: { cookies: [], origins: [] } });

test.describe('Timeline in the demo dashboard', () => {
    test('the order request is a chain with both Kafka messages of its handler as effects', async ({ page, baseURL }) => {
        const dashboardPath = baseURL === 'http://localhost:8080' ? '/dashboard' : '/dashboard-demo'
        // every chain on one page
        await page.addInitScript(() => localStorage.setItem('page_size', '1000'))
        await page.goto(`${dashboardPath}/timeline`)
        const timeline = new TimelineModel(page)

        // POST /store/order of the Petstore script produces to order-topic and, after 2 s, to shipments.eu.updates
        // the other POST /store/order was rejected by its schema and caused nothing
        const entry = timeline.entries.filter({ hasText: 'POST /store/order' }).filter({ hasText: '→ Kafka' })
        await expect(entry).toHaveCount(1)
        await expect(timeline.secondLine(entry)).toHaveText('→ Kafka 2')

        await entry.locator('.log-entry').click()

        await expect(timeline.steps).toHaveCount(3)
        await expect(timeline.steps.locator('.chain-offset')).toHaveText(['start', /^\+\d+ ms$/, /^\+2\.\d s$/])
        await expect(timeline.steps.locator('.badge')).toHaveText(['HTTP', 'Kafka', 'Kafka'])
        await expect(timeline.steps.locator('.chain-name')).toHaveText(['POST /store/order', /^order-topic/, /^shipments\.eu\.updates/])
        await expect(timeline.secondLine(timeline.steps)).toHaveText([/./, 'petstore.ts', 'petstore.ts'])
    })

    test('the Timeline has an entry in the Activity Bar', async ({ page, baseURL }) => {
        const dashboardPath = baseURL === 'http://localhost:8080' ? '/dashboard' : '/dashboard-demo'
        await page.goto(dashboardPath)

        await page.getByRole('navigation', { name: 'Activity bar' }).getByRole('link', { name: 'Timeline' }).click()

        await expect(page).toHaveURL(new RegExp(`${dashboardPath}/timeline$`))
        await expect(new TimelineModel(page).left).toBeVisible()
    })
})
