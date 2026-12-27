import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { OverviewModel } from '../models/overview'

const failedEvents = /\/api\/events\?.*failed=true/

const t = (minutesAgo: number) => new Date(Date.now() - minutesAgo * 60_000).toISOString()

// a request of the Petstore that failed, `n` is its id and its age in minutes
function failedRequest(n: number, path: string, failure = { status: '404 Not Found', reason: 'no matching endpoint found' }, method = 'GET') {
    return {
        id: `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`,
        traits: { namespace: 'http', type: 'request', name: 'Swagger Petstore', method, path },
        time: t(n),
        failure,
        data: {
            duration: 4,
            request: { method, url: `http://localhost${path}`, contentType: 'application/json', body: method === 'POST' ? '{"quantity":"two"}' : undefined },
            response: { statusCode: 404, headers: {} },
        },
    }
}

type FailedEvent = ReturnType<typeof failedRequest>

async function serveProblems(page: Page, events: () => FailedEvent[]) {
    await page.route(failedEvents, route => {
        const items = events()
        return route.fulfill({ json: { items, page: 1, size: 1000, total: items.length } })
    })
}

// Services and counters of a Mokapi without traffic, the HTTP service has counted `requests`.
async function serveServices(page: Page, { requests = 0 } = {}) {
    const service = (name: string) => ({ name, type: 'http', metrics: { requests_total: requests, requests_errors_total: 0, request_timestamp: 0 } })
    await page.route('**/api/info', route => route.fulfill({
        json: { version: '0.11.0', activeServices: ['http'], search: { enabled: true }, playground: { enabled: false } },
    }))
    await page.route('**/api/services', route => route.fulfill({ json: [service('Shop'), service('Books')] }))
    await page.route('**/api/metrics/app', route => route.fulfill({ json: [
        { name: 'app_start_timestamp', value: Math.floor(Date.now() / 1000) - 38 * 60 },
        { name: 'app_memory_usage_bytes', value: 58_100_000 },
    ] }))
    await page.route('**/api/jobs', route => route.fulfill({ json: [] }))
}

async function openOverview(page: Page, path = '/dashboard') {
    await page.goto(path)
    return new OverviewModel(page)
}

const fullDate = /^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d$/

test.describe('Overview: problems', () => {

    test('lists the failed events of all protocols, 5 rows until all are asked for', async ({ page }) => {
        const overview = await openOverview(page)

        await expect(overview.heading).toHaveText('14 problems')
        await expect(overview.rows).toHaveCount(5)

        await overview.showAll.click()
        await expect(overview.rows).toHaveCount(14)
        await expect(overview.table).toContainText('unknown topic mokapi.shop.payments')

        await overview.showLatest.click()
        await expect(overview.rows).toHaveCount(5)
    })

    test('a long reason is cut after two lines in the table', async ({ page }) => {
        await serveProblems(page, () => [failedRequest(1, '/a', { status: '400 Bad Request', reason: 'a long validation message\n'.repeat(12) })])
        const overview = await openOverview(page)

        const height = (await overview.rows.first().locator('.problem-failure').boundingBox())!.height
        expect(height).toBeLessThan(50)
    })

    test('has uptime and memory in the line of the heading, without cards', async ({ page }) => {
        await serveServices(page, { requests: 1 })
        await serveProblems(page, () => [])
        const overview = await openOverview(page)

        await expect(overview.runtime).toContainText(/Uptime\s*38 minutes since \d/)
        await expect(overview.runtime.locator('[title]')).toHaveAttribute('title', fullDate)
        await expect(overview.runtime).toContainText(/Memory\s*58.10 MB/)
        const heading = (await overview.heading.boundingBox())!
        const runtime = (await overview.runtime.boundingBox())!
        expect(Math.abs(heading.y + heading.height / 2 - (runtime.y + runtime.height / 2))).toBeLessThan(8)
        expect(runtime.x).toBeGreaterThan(heading.x + heading.width)
    })
})

const petstore = () => [
    failedRequest(1, '/pet'),
    failedRequest(2, '/store/order', { status: '400 Bad Request', reason: 'invalid request body' }, 'POST'),
    failedRequest(3, '/pet'),
]

// Problems of their own, /p1 is the latest
const many = (count: number) => Array.from({ length: count }, (_, i) => failedRequest(i + 1, `/p${i + 1}`))

async function openPetstore(page: Page, path?: string) {
    await serveProblems(page, petstore)
    const overview = await openOverview(page, path)
    await expect(overview.rows).toHaveCount(2)
    return overview
}

// the row is selected by a click outside of its link, like a user who aims at the row
const clickRow = (overview: OverviewModel, index: number) => overview.rows.nth(index).getByRole('cell').last().click()

test.describe('Overview: details', () => {

    test('one click on a row opens the panel with everything about the failed request', async ({ page }) => {
        const overview = await openPetstore(page)

        await clickRow(overview, 1)

        const panel = overview.panel
        await expect(panel.getByRole('heading', { level: 3 })).toHaveText(/^POST\s*\/store\/order$/)
        await expect(panel.locator('.problem-why')).toContainText('400 Bad Request')
        await expect(panel.locator('.problem-why')).toContainText('invalid request body')
        await expect(panel.getByRole('link', { name: 'Full details' })).toHaveAttribute('href', /\/dashboard\/http\/requests\/00000000-0000-4000-8000-000000000002$/)
        await expect(panel.getByRole('link', { name: 'Swagger Petstore' })).toHaveAttribute('href', /\/dashboard\/http\/services\/Swagger%20Petstore$/)
        await expect(panel.locator('.problem-facts')).toContainText(/Time\s*\d{4}-\d\d-\d\d \d\d:\d\d:\d\d/)
        await expect(panel.locator('.problem-facts')).toContainText('4 [ms]')
        await expect(panel.getByText('Body', { exact: true })).toBeVisible()
        await expect(panel).toContainText('quantity')
        await expect(overview.selectedRow).toHaveCount(1)
        await expect(overview.table.getByRole('columnheader')).toHaveText(['What failed and why', 'Times', 'Last'])
        await expect(page).toHaveURL(/\?event=00000000-0000-4000-8000-000000000002$/)
    })

    test('works with Tab, Enter, the arrow keys and Escape, the focus stays with the rows', async ({ page }) => {
        const overview = await openPetstore(page)
        const first = overview.link(overview.rows.nth(0))
        const second = overview.link(overview.rows.nth(1))

        await first.focus()
        await page.keyboard.press('Enter')
        await expect(overview.panel).toBeVisible()
        await expect(first).toBeFocused()

        await page.keyboard.press('ArrowDown')
        await expect(overview.panel.getByRole('heading', { level: 3 })).toContainText('/store/order')
        await expect(second).toBeFocused()

        await page.keyboard.press('ArrowUp')
        await expect(first).toBeFocused()

        await page.keyboard.press('Escape')
        await expect(overview.panel).toHaveCount(0)
        await expect(first).toBeFocused()
    })

    test('gives the focus back to the row when the panel is closed', async ({ page }) => {
        const overview = await openPetstore(page)
        await clickRow(overview, 1)

        await overview.panel.getByRole('button', { name: 'Close' }).click()

        await expect(overview.panel).toHaveCount(0)
        await expect(overview.link(overview.rows.nth(1))).toBeFocused()
    })

    test('the panel belongs to the view: another view closes it', async ({ page }) => {
        const overview = await openPetstore(page)
        await clickRow(overview, 0)
        await expect(overview.panel).toBeVisible()

        await page.getByRole('link', { name: 'Swagger Petstore' }).first().click()

        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Swagger%20Petstore/)
        await expect(overview.panel).toHaveCount(0)

        await page.goBack()

        await expect(page).toHaveURL(/\/dashboard\?event=00000000-0000-4000-8000-000000000001$/)
        await expect(overview.panel).toBeVisible()
    })

    test('a live update keeps selection, expanded list, focus and scroll position', async ({ page }) => {
        let events = many(14)
        await serveProblems(page, () => events)
        await page.setViewportSize({ width: 1400, height: 500 })
        const overview = await openOverview(page, '/dashboard?refresh=1')
        await overview.showAll.click()
        const link = overview.link(overview.rows.nth(9))
        await link.click()
        await expect(overview.selectedRow).toContainText('/p10')
        const view = page.locator('.dashboard-view')
        const scrollTop = await view.evaluate(e => e.scrollTop)
        expect(scrollTop).toBeGreaterThan(0)

        // the selected problem happens again and moves to the top
        events = [failedRequest(100, '/p10'), ...many(14)].map((e, i) => i === 0 ? { ...e, time: t(0) } : e)

        await expect(overview.rows.first()).toContainText('/p10')
        await expect(overview.rows).toHaveCount(14)
        await expect(overview.selectedRow).toContainText('/p10')
        await expect(overview.link(overview.selectedRow)).toBeFocused()
        await expect(page).toHaveURL(/event=00000000-0000-4000-8000-000000000010/)
        await expect(overview.panel.getByText('Same problem 2 times')).toBeVisible()
        // the selected event is no longer kept, its problem still is
        events = [{ ...failedRequest(100, '/p10'), time: t(0) }, ...many(9)]

        await expect(page).toHaveURL(/event=00000000-0000-4000-8000-000000000100/)
        await expect(overview.selectedRow).toContainText('/p10')
        await expect(overview.rows).toHaveCount(10)
    })
})

test.describe('Overview: window sizes', () => {

    test('on a phone the tiles show their whole label', async ({ page }) => {
        await page.setViewportSize({ width: 375, height: 800 })
        const overview = await openOverview(page)
        await expect(overview.tiles).toHaveCount(7)

        const cut = await overview.tiles.locator('.overview-tile-label')
            .evaluateAll(labels => labels.filter(l => l.scrollWidth > l.clientWidth).map(l => l.textContent))
        expect(cut).toEqual([])
    })
    const tilesPerRow = async (overview: OverviewModel) => {
        const boxes = await Promise.all((await overview.tiles.all()).map(async tile => (await tile.boundingBox())!))
        return boxes.filter(box => Math.abs(box.y - boxes[0].y) < 1).length
    }

    // right edges of everything that spans the view, rounded to full pixels
    async function rightEdges(page: Page, overview: OverviewModel) {
        const elements = [page.locator('.overview-head'), overview.tileList, page.getByRole('region', { name: 'Problems' })]
        const boxes = await Promise.all(elements.map(async e => (await e.boundingBox())!))
        return boxes.map(box => Math.round(box.x + box.width))
    }

    test('the tiles stay in place between heading and table, whatever the table shows', async ({ page }) => {
        let events = many(9)
        await serveProblems(page, () => events)
        const overview = await openOverview(page)
        await expect(overview.rows).toHaveCount(5)
        const top = async () => (await overview.tileList.boundingBox())!.y
        const before = await top()

        expect(before).toBeGreaterThan((await overview.heading.boundingBox())!.y)
        expect((await overview.table.boundingBox())!.y).toBeGreaterThan(before)

        await overview.showAll.click()
        await expect(overview.rows).toHaveCount(9)
        expect(await top()).toBe(before)

        events = []
        await page.reload()
        await expect(overview.heading).toHaveText(/No problems/)
        await expect(overview.tiles.first()).toBeVisible()
        expect(await top()).toBe(before)
    })

    for (const width of [768, 767]) {
        test(`ends heading, table and tiles at the same edge at ${width} px`, async ({ page }) => {
            await page.setViewportSize({ width, height: 900 })
            const overview = await openPetstore(page)

            const [heading, tiles, table] = await rightEdges(page, overview)
            expect([tiles, table]).toEqual([heading, heading])
        })
    }

    test('keeps the text of the last column as far from the row edge as the first one', async ({ page }) => {
        const overview = await openPetstore(page)
        await clickRow(overview, 0)

        const insets = await overview.selectedRow.evaluate(row => {
            const textBox = (cell: Element) => {
                const range = document.createRange()
                range.selectNodeContents(cell)
                return range.getBoundingClientRect()
            }
            const box = row.getBoundingClientRect()
            const badge = row.querySelector('.badge')!.getBoundingClientRect()
            return { left: Math.round(badge.left - box.left), right: Math.round(box.right - textBox(row.lastElementChild!).right) }
        })
        expect(insets.right).toBe(insets.left)
    })

    const scrollTop = (page: Page) => page.locator('.dashboard-view').evaluate(e => e.scrollTop)

    test('does not scroll to the panel of a link that is opened', async ({ page }) => {
        await serveProblems(page, () => many(5))
        await page.setViewportSize({ width: 1400, height: 500 })
        const overview = await openOverview(page)

        await test.step('a click on a row, the panel is beside the table', async () => {
            await clickRow(overview, 1)

            await expect(overview.panel.getByRole('heading', { level: 3 })).toContainText('/p2')
            expect(await scrollTop(page)).toBe(0)
        })

        await test.step('the address of the row', async () => {
            await page.goto('/dashboard?event=00000000-0000-4000-8000-000000000002')

            await expect(overview.panel.getByRole('heading', { level: 3 })).toContainText('/p2')
            await expect(overview.tiles.first()).toBeAttached()
            expect(await scrollTop(page)).toBe(0)
        })
    })

    test('where the view is too narrow the panel covers it, Problems leads back to the row', async ({ page }) => {
        await page.setViewportSize({ width: 1100, height: 700 })
        const overview = await openPetstore(page)
        await clickRow(overview, 1)

        await test.step('the panel covers the table', async () => {
            await expect(overview.panel).toBeVisible()
            await expect(overview.table).toBeHidden()
            await expect(overview.panel.getByRole('button', { name: 'Close' })).toBeHidden()
            expect((await overview.panel.boundingBox())!.width).toBeGreaterThan(600)
            await expect(overview.panel.getByRole('heading', { level: 3 })).toContainText('/store/order')
        })

        await test.step('the arrow keys step through the problems and Escape closes the panel', async () => {
            await page.keyboard.press('ArrowUp')

            await expect(overview.panel.getByRole('heading', { level: 3 })).toContainText('/pet')
            await expect(overview.table).toBeHidden()

            await page.keyboard.press('Escape')

            await expect(overview.panel).toHaveCount(0)
            await expect(overview.link(overview.rows.nth(0))).toBeFocused()
        })

        await test.step('Problems leads back to the row', async () => {
            await clickRow(overview, 1)
            await expect(overview.panel).toBeVisible()

            await overview.panel.getByRole('button', { name: 'Problems' }).click()

            await expect(overview.panel).toHaveCount(0)
            await expect(overview.table).toBeVisible()
            await expect(overview.link(overview.rows.nth(1))).toBeFocused()
        })
    })

    test('below 768 px has uptime below the heading, no service column and 3 tiles per row', async ({ page }) => {
        await page.setViewportSize({ width: 700, height: 900 })
        const overview = await openPetstore(page)

        const heading = (await overview.heading.boundingBox())!
        const runtime = (await overview.runtime.boundingBox())!
        expect(runtime.y).toBeGreaterThanOrEqual(heading.y + heading.height)
        await expect(overview.table.getByRole('columnheader')).toHaveText(['What failed and why', 'Times', 'Last'])
        await expect.poll(() => tilesPerRow(overview)).toBe(3)
        expect(await page.locator('.dashboard-view').evaluate(e => e.scrollWidth - e.clientWidth)).toBe(0)
    })
})

test.describe('Overview: states', () => {

    test('dims table and tiles while the connection is lost', async ({ page, dashboard }) => {
        await page.clock.install()
        const overview = await openOverview(page)
        await expect(overview.rows).toHaveCount(5)

        await page.route('**/api/info', route => route.abort('connectionrefused'))
        await page.clock.runFor(5000)

        await expect(dashboard.connectionLostBanner).toBeVisible()
        await expect(overview.table).toHaveCSS('opacity', '0.5')
        await expect(overview.tiles.first().locator('.metric-value').first()).toHaveCSS('opacity', '0.5')
        await expect(overview.rows).toHaveCount(5)
    })
})
