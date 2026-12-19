import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-website'
import { DashboardModel } from '../models/dashboard'

test.use({ colorScheme: 'light' })
// reset storage state
test.use({ storageState: { cookies: [], origins: [] } });

test('Visit Dashboard Demo Overview', async ({ page, baseURL }) => {
    if (baseURL === 'http://localhost:8080') {
        await page.goto('/dashboard')
    } else {
        await page.goto('/dashboard-demo')
    }

    await test.step('Verify app metrics', async () => {
        const main = page.locator('main')

        await expect(new DashboardModel(page).tabBar.locator('a[aria-current="page"]')).toHaveText('Overview');

        await expect(main.getByLabel('Uptime Since')).not.toHaveText('-')
        await expect(main.getByLabel('Started at')).not.toHaveText('-')
    })

    // the live dashboard (baseURL :8080) is served below /dashboard, the demo below /dashboard-demo
    const base = baseURL === 'http://localhost:8080' ? '/dashboard' : '/dashboard-demo'
    const dashboard = new DashboardModel(page)

    await test.step('Verify the overview shows metrics and no services tables', async () => {
        await expect(dashboard.metricTile('HTTP Requests / Errors')).toBeVisible()
        await expect(page.getByRole('table')).toHaveCount(0)
    })

    for (const { title, value, route } of [
        { title: 'HTTP Requests / Errors', value: '12 / 1', route: 'http' },
        { title: 'Kafka Messages', value: '4', route: 'kafka' },
        { title: 'SMTP Mails', value: '2', route: 'mail' },
        { title: 'LDAP Searches', value: '10', route: 'ldap' },
    ]) {
        await test.step(`Verify the ${title} tile shows ${value} and links to ${route}`, async () => {
            const tile = dashboard.metricTile(title)
            await expect(tile.locator('.card-text')).toHaveText(value)
            await expect(tile).toHaveAttribute('href', `${base}/${route}`)
        })
    }
})

test.describe('Connection to Mokapi', () => {
    // the live dashboard (baseURL :8080) monitors the connection, only the demo dashboard doesn't
    test.skip(({ baseURL }) => baseURL === 'http://localhost:8080')

    const expectNoConnectionLost = async (page: Page) => {
        await expect(new DashboardModel(page).connectionLostBanner).toHaveCount(0)
        await expect(page.locator('main')).not.toHaveClass(/connection-lost/)
    }

    test('Demo dashboard sends no heartbeat', async ({ page }) => {
        await page.clock.install()
        const infoRequests: string[] = []
        page.on('request', r => {
            if (r.url().endsWith('/api/info')) infoRequests.push(r.url())
        })

        await page.goto('/dashboard-demo')
        await expect(page.locator('main').getByLabel('Uptime Since')).not.toHaveText('-')
        await page.clock.runFor(10000)

        expect(infoRequests).toHaveLength(0)
        await expectNoConnectionLost(page)
    })

    test('Demo dashboard shows no banner and no endless spinner when the recording cannot be loaded', async ({ page }) => {
        await page.route('**/demo/dashboard.json', r => r.abort('connectionrefused'))
        const failed = page.waitForEvent('requestfailed')

        await page.goto('/dashboard-demo/http')
        await failed

        await expectNoConnectionLost(page)
        await expect(page.locator('main .spinner-border')).toHaveCount(0)
        // the page shows its empty request table instead
        await expect(page.getByRole('heading', { name: 'Recent Requests' })).toBeVisible()
        await expect(page.getByRole('table', { name: 'Recent Requests' }).locator('tbody tr')).toHaveCount(0)
    })
})

test.describe('Demo dashboard layout', () => {
    // the live dashboard (baseURL :8080) can switch to Classic view, only the demo dashboard can't
    test.skip(({ baseURL }) => baseURL === 'http://localhost:8080')

    test('shows the new layout without a Classic view switch', async ({ page }) => {
        const { activityBar, sidebar, tabBar } = new DashboardModel(page)
        await page.goto('/dashboard-demo')

        await expect(activityBar).toBeVisible()
        await expect(sidebar).toBeVisible()
        await expect(tabBar).toBeVisible()
        await expect(page.getByRole('banner').getByRole('button', { name: /Classic view|New view/ })).toHaveCount(0)
    })

    test('does not hide the layout behind the demo banner', async ({ page }) => {
        const { activityBar, tabBar } = new DashboardModel(page)
        await page.goto('/dashboard-demo')

        const banner = await page.getByRole('heading', { name: 'Demo Dashboard' }).boundingBox()
        const activity = await activityBar.boundingBox()
        const tabs = await tabBar.boundingBox()
        expect(banner!.y + banner!.height).toBeLessThanOrEqual(activity!.y)
        expect(banner!.y + banner!.height).toBeLessThanOrEqual(tabs!.y)
        const viewport = page.viewportSize()!
        expect(activity!.y + activity!.height).toBeLessThanOrEqual(viewport.height)
    })

    test('has no Search icon and / does nothing', async ({ page }) => {
        const { activityBar, sidebar } = new DashboardModel(page)
        await page.goto('/dashboard-demo')
        await expect(sidebar).toBeVisible()

        await expect(activityBar.getByRole('button', { name: 'Search' })).toHaveCount(0)
        await page.keyboard.press('/')

        await expect(page.getByRole('complementary', { name: 'Search' })).toHaveCount(0)
        await expect(sidebar).toBeVisible()
        await expect(page).toHaveURL(/\/dashboard-demo$/)
    })

    test('the start URL shows the tab that was active last time and adds no tab', async ({ page }) => {
        const { tabBar } = new DashboardModel(page)
        await page.addInitScript(value => localStorage.setItem('dashboard-demo-tabs', value), JSON.stringify({
            tabs: [
                { id: 1, path: '/dashboard-demo', lastActive: 1 },
                { id: 2, path: '/dashboard-demo/configs', lastActive: 2 },
            ],
            active: 2,
        }))

        await page.goto('/dashboard-demo')

        await expect(tabBar.locator('a[aria-current="page"]')).toHaveText('Configs')
        await expect(tabBar.getByRole('list', { name: 'Open tabs' }).getByRole('listitem')).toHaveText(['Overview', 'Configs'])
        await expect(page).toHaveURL(/\/dashboard-demo\/configs$/)
    })
})

test('the demo dashboard links to GitHub in the header but shows no star hint', async ({ page, baseURL }) => {
    test.skip(baseURL === 'http://localhost:8080', 'the live dashboard shows the hint from the 3rd day')
    await page.addInitScript(() => {
        localStorage.setItem('dashboard-github-star-hint', JSON.stringify({ days: ['2020-01-01', '2020-01-02', '2020-01-03'], dismissed: false }))
    })

    await page.goto('/dashboard-demo')

    await expect(page.getByRole('banner').locator('.star-link:visible')).toHaveAccessibleName('Star Mokapi on GitHub')
    await expect(page.getByRole('heading', { name: 'Demo Dashboard' })).toBeVisible()
    await expect(page.getByText('Enjoying Mokapi?')).toHaveCount(0)
})

test('the theme button switches the demo dashboard without reloading the page', async ({ page, baseURL }) => {
    await page.goto(baseURL === 'http://localhost:8080' ? '/dashboard' : '/dashboard-demo')
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
    await page.evaluate(() => { (window as unknown as { marker: string }).marker = 'same page' })

    await page.getByRole('banner').getByRole('button', { name: 'Switch to dark mode' }).click()

    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
    await expect(page.locator('html')).toHaveAttribute('data-bs-theme', 'dark')
    await expect(page.locator('html')).toHaveAttribute('style', /color-scheme:\s*dark/)
    expect(await page.evaluate(() => (window as unknown as { marker: string }).marker)).toBe('same page')
})
