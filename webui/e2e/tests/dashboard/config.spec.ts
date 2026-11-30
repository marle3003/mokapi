import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'

// The config of the job file cron.js (e2e/mocks/jobs.ts, `config`)
const cronKey = '6f5cab53-9f51-4bbe-bb32-fe41ee71d542'
const configPath = `/dashboard/config/${cronKey}`

test.describe('Config: breadcrumb', () => {
    test('shows Configs and the file name, Configs links to the config list', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(configPath)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Configs', 'cron.js'])
        await expect(breadcrumb.getByRole('link', { name: 'Configs' })).toHaveAttribute('href', '/dashboard/configs')
        await expect(breadcrumb.getByRole('link', { name: 'cron.js' })).toHaveCount(0)
    })

    test('shows no breadcrumb for an unknown config', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto('/dashboard/config/unknown')

        await expect(page.getByText('Config not found')).toBeVisible()
        await expect(breadcrumb).toHaveCount(0)
    })
})
