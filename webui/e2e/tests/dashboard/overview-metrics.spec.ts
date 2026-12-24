import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'
import { OverviewModel } from '../models/overview'

test.use({ layout: 'new' })

// the tiles of the active services of the mock in today's order, with the page each of them links to
const tiles = [
    { label: 'HTTP requests', route: 'http' },
    { label: 'Kafka messages', route: 'kafka' },
    { label: 'MQTT messages', route: 'mqtt' },
    { label: 'WebSocket messages', route: 'websocket' },
    { label: 'Mails', route: 'mail' },
    { label: 'LDAP requests', route: 'ldap' },
    { label: 'Job runs', route: 'jobs' },
]

const newTab = { modifiers: ['ControlOrMeta' as const] }

function useOverview(page: Page) {
    const overview = new OverviewModel(page)
    return {
        ...layoutLocators(page),
        overview,
        tile: (label: string) => overview.tile(label),
        tiles: overview.tiles,
    }
}

// a failed job run has a Jobs tile even without a counted run, so these tests need no failed events
const noFailedEvents = (page: Page) => page.route(/\/api\/events\?.*failed=true/,
    route => route.fulfill({ json: { items: [], page: 1, size: 1000, total: 0 } }))

// Number of tiles per row and the sizes of all tiles, read from the layout.
async function readGrid(tiles: ReturnType<typeof useOverview>['tiles']) {
    const boxes = (await tiles.all()).map(async t => (await t.boundingBox())!)
    const all = await Promise.all(boxes)
    const perRow = all.filter(b => Math.abs(b.y - all[0].y) < 1).length
    return { perRow, widths: all.map(b => Math.round(b.width)), heights: all.map(b => Math.round(b.height)) }
}

test.describe('Overview: new layout without services cards', () => {
    test('shows no services tables', async ({ page }) => {
        await page.goto('/dashboard')
        await expect(useOverview(page).tiles).toHaveCount(tiles.length)

        for (const name of ['HTTP APIs', 'Kafka Clusters', 'MQTT Clusters', 'Websocket Services', 'Mail Servers', 'LDAP Servers']) {
            await expect(page.getByRole('table', { name })).toHaveCount(0)
        }
        for (const testId of ['http-service-list', 'kafka-service-list', 'mail-service-list']) {
            await expect(page.getByTestId(testId)).toHaveCount(0)
        }
    })

    test('keeps uptime and memory above the tiles and not clickable', async ({ page }) => {
        const { overview, tiles: links } = useOverview(page)
        await page.goto('/dashboard')

        await expect(overview.runtime).toContainText(/Uptime\s*\d+ years since \d{4}-\d\d-\d\d/)
        await expect(overview.runtime).toContainText('Memory')
        await expect(overview.runtime.getByRole('link')).toHaveCount(0)
        await expect(links.filter({ hasText: /Uptime|Memory/ })).toHaveCount(0)
        const runtime = (await overview.runtime.boundingBox())!
        const first = (await links.first().boundingBox())!
        expect(runtime.y).toBeLessThan(first.y)
    })

    test('shows the Jobs tile only when jobs ran', async ({ page }) => {
        const { tile, tiles: links } = useOverview(page)
        await noFailedEvents(page)
        await page.route('**/api/metrics/app', route => route.fulfill({ json: [] }))
        await page.goto('/dashboard')

        await expect(tile('HTTP requests')).toBeVisible()
        await expect(tile('Job runs')).toHaveCount(0)
        await expect(links).toHaveCount(tiles.length - 1)
    })
})

test.describe('Overview: metric tiles', () => {
    test('link to their page', async ({ page }) => {
        const { tile } = useOverview(page)
        await page.goto('/dashboard')

        for (const { label, route } of tiles) {
            await expect(tile(label)).toHaveAttribute('href', `/dashboard/${route}`)
        }
    })

    test('keep their values', async ({ page }) => {
        const { tile } = useOverview(page)
        await page.goto('/dashboard')

        await expect(tile('HTTP requests').locator('.overview-tile-count')).toHaveText('4')
        await expect(tile('HTTP requests')).toContainText('4 failed')
        await expect(tile('Kafka messages').locator('.overview-tile-count')).toHaveText('12')
        await expect(tile('Mails').locator('.overview-tile-count')).toHaveText('12')
    })

    test('a click opens the page in the active tab', async ({ page }) => {
        const { tile, tabs } = useOverview(page)
        await page.goto('/dashboard')

        await tile('Kafka messages').click()

        await expect(page).toHaveURL(/\/dashboard\/kafka$/)
        await expect(tabs).toHaveCount(1)
    })

    test('a click on the HTTP failed count opens the HTTP page', async ({ page }) => {
        const { tile } = useOverview(page)
        await page.goto('/dashboard')

        await tile('HTTP requests').locator('.error').click()

        await expect(page).toHaveURL(/\/dashboard\/http$/)
    })

    test('Ctrl/Cmd+click opens a new tab', async ({ page }) => {
        const { tile, tabs, activeTab } = useOverview(page)
        await page.goto('/dashboard')

        await tile('MQTT messages').click(newTab)

        await expect(tabs).toHaveCount(2)
        await expect(page).toHaveURL(/\/dashboard\/mqtt$/)
        await expect(activeTab).not.toHaveText('Overview')
    })

    test('can be focused with the keyboard and open with Enter', async ({ page }) => {
        const { tile } = useOverview(page)
        await page.goto('/dashboard')

        await tile('Job runs').focus()
        await expect(tile('Job runs')).toBeFocused()
        await page.keyboard.press('Enter')

        await expect(page).toHaveURL(/\/dashboard\/jobs$/)
    })

    test('show on hover that they are clickable', async ({ page }) => {
        const { tile } = useOverview(page)
        await page.goto('/dashboard')

        await tile('Kafka messages').hover()

        await expect(tile('Kafka messages')).toHaveCSS('cursor', 'pointer')
    })
})

test.describe('Overview: grid', () => {
    test('has all tiles in one row in a wide window, all the same size', async ({ page }) => {
        const { tiles: links } = useOverview(page)
        await page.setViewportSize({ width: 1600, height: 900 })
        await page.goto('/dashboard')
        await expect(links).toHaveCount(tiles.length)

        const { perRow, widths, heights } = await readGrid(links)

        expect(perRow).toBe(tiles.length)
        expect(new Set(widths).size).toBe(1)
        expect(new Set(heights).size).toBe(1)
    })

    test('has 3 tiles per row in a narrow window, all the same size', async ({ page }) => {
        const { tiles: links } = useOverview(page)
        await page.setViewportSize({ width: 600, height: 900 })
        await page.goto('/dashboard')
        await expect(links).toHaveCount(tiles.length)

        const { perRow, widths, heights } = await readGrid(links)

        expect(perRow).toBe(3)
        expect(new Set(widths).size).toBe(1)
        expect(new Set(heights).size).toBe(1)
    })

    test('has the same gap between tiles as between the problems and the panel', async ({ page }) => {
        const { overview, tiles: links } = useOverview(page)
        await page.setViewportSize({ width: 600, height: 900 })
        await page.goto('/dashboard')
        await expect(links).toHaveCount(tiles.length)
        await overview.rows.first().getByRole('cell').last().click()
        await expect(overview.panel).toBeVisible()

        const problems = (await page.getByRole('region', { name: 'Problems' }).boundingBox())!
        const panel = (await overview.panel.boundingBox())!
        const first = (await links.nth(0).boundingBox())!
        const second = (await links.nth(1).boundingBox())!
        const fourth = (await links.nth(3).boundingBox())!
        const cardGap = panel.y - (problems.y + problems.height)

        expect(cardGap).toBeGreaterThan(0)
        expect(second.x - (first.x + first.width)).toBeCloseTo(cardGap, 0)
        expect(fourth.y - (first.y + first.height)).toBeCloseTo(cardGap, 0)
        expect(first.x).toBeCloseTo(problems.x, 0)
    })

    test('does not stretch a single tile', async ({ page }) => {
        const { tiles: links, overview } = useOverview(page)
        await page.route('**/api/info', route => route.fulfill({
            json: { version: '0.11.0', activeServices: ['kafka'], search: { enabled: true } }
        }))
        await noFailedEvents(page)
        await page.route('**/api/metrics/app', route => route.fulfill({ json: [] }))
        await page.setViewportSize({ width: 1600, height: 900 })
        await page.goto('/dashboard')
        await expect(links).toHaveCount(1)

        const listWidth = (await overview.tileList.boundingBox())!.width
        const tileWidth = (await links.first().boundingBox())!.width
        expect(tileWidth).toBeLessThan(listWidth / 5)
    })
})

test.describe('Protocol page', () => {
    test('keeps the services table and shows tiles that are not links', async ({ page, dashboard }) => {
        await page.goto('/dashboard/http')

        await expect(page.locator('.metric-grid .card-title')).toHaveText(['Requests', 'Errors', 'Last Request'])
        await expect(dashboard.http.serviceList).toBeVisible()
        await expect(page.locator('.metric-grid a')).toHaveCount(0)
    })
})
