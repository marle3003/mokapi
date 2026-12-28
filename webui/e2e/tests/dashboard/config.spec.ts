import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'

// The config of the job file cron.js (e2e/mocks/jobs.ts, `config`)
const cronKey = '6f5cab53-9f51-4bbe-bb32-fe41ee71d542'

// The header Configs of the list leads back, so a file has no breadcrumb. The view itself is in configs.spec.ts.
test('shows a file without a breadcrumb', async ({ page }) => {
    const { breadcrumb } = layoutLocators(page)

    await page.goto(`/dashboard/config/${cronKey}`)

    await expect(page.getByRole('region', { name: 'Config', exact: true }).getByRole('heading', { level: 2 })).toHaveText('cron.js')
    await expect(breadcrumb).toHaveCount(0)
})
