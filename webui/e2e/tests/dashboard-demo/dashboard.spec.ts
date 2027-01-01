import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-website'
import { DashboardModel } from '../models/dashboard'
import { OverviewModel } from '../models/overview'

test.use({ colorScheme: 'light' })
// reset storage state
test.use({ storageState: { cookies: [], origins: [] } });

test('Visit Dashboard Demo Overview', async ({ page, baseURL }) => {
    if (baseURL === 'http://localhost:8080') {
        await page.goto('/dashboard')
    } else {
        await page.goto('/dashboard-demo')
    }

    await test.step('Verify uptime and memory', async () => {
        await expect(new DashboardModel(page).tabBar.locator('a[aria-current="page"]')).toHaveText('Overview');

        const { runtime } = new OverviewModel(page)
        await expect(runtime).toContainText(/Uptime\s*(a|an|a few|\d+) (seconds|minutes?|hours?) since \d/)
        await expect(runtime).toContainText(/Memory\s*[\d.]+ [kMG]B/)
    })

    // the live dashboard (baseURL :8080) is served below /dashboard, the demo below /dashboard-demo
    const base = baseURL === 'http://localhost:8080' ? '/dashboard' : '/dashboard-demo'
    const overview = new OverviewModel(page)

    await test.step('Verify the overview shows what failed and why', async () => {
        await expect(overview.heading).toHaveText(/^\s*\d+ problems$/)
        // no services tables, the only table is the one of the problems
        await expect(page.getByRole('table')).toHaveCount(1)
        await expect(overview.table).toBeVisible()
        await overview.showAll.or(overview.rows.first()).first().waitFor()
        if (await overview.showAll.isVisible()) {
            await overview.showAll.click()
        }
        await expect(overview.rows.filter({ hasText: 'shipments.eu.updates' })).toContainText('Rejected')
        await expect(overview.rows.filter({ hasText: '/user/login' })).not.toHaveCount(0)
    })

    for (const { label, value, route } of [
        { label: 'HTTP requests', value: '18', route: 'http' },
        { label: 'Kafka messages', value: '6', route: 'kafka' },
        { label: 'Mails', value: '2', route: 'mail' },
        { label: 'LDAP requests', value: '10', route: 'ldap' },
    ]) {
        await test.step(`Verify the ${label} tile shows ${value} and links to ${route}`, async () => {
            const tile = overview.tile(label)
            await expect(tile.locator('.overview-tile-count')).toHaveText(value)
            await expect(tile).toHaveAttribute('href', `${base}/${route}`)
        })
    }

    await test.step('Verify a problem opens with its details', async () => {
        await overview.rows.filter({ hasText: 'shipments.eu.updates' }).getByRole('cell').last().click()

        await expect(overview.panel.locator('.problem-why')).toContainText('Rejected')
        await expect(overview.panel).toContainText('LOST')
        await expect(overview.panel.getByRole('link', { name: 'Full details' })).toBeVisible()
    })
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
        await expect(new OverviewModel(page).runtime).toContainText('Uptime')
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
        // the request log says that it has nothing to show
        const log = page.getByRole('region', { name: 'Recent Requests' })
        await expect(log.getByRole('alert')).toContainText('Requests could not be loaded')
        await expect(log.getByRole('table')).toHaveCount(0)
    })
})

test.describe('Demo dashboard layout', () => {
    test('shows activity bar, sidebar and tab bar', async ({ page }) => {
        const { activityBar, sidebar, tabBar } = new DashboardModel(page)
        await page.goto('/dashboard-demo')

        await expect(activityBar).toBeVisible()
        await expect(sidebar).toBeVisible()
        await expect(tabBar).toBeVisible()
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

test('the Configs view shows the files in their folders and the content of a file', async ({ page, baseURL }) => {
    await page.goto(baseURL === 'http://localhost:8080' ? '/dashboard/configs' : '/dashboard-demo/configs')

    await page.getByRole('tree', { name: 'Configs' }).getByRole('treeitem', { name: 'kafka.ts' }).click()

    const config = page.getByRole('region', { name: 'Config', exact: true })
    await expect(config.getByRole('heading', { level: 2 })).toHaveText('kafka.ts')
    await expect(config.getByRole('region', { name: 'Source' })).toContainText('mokapi/kafka')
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
