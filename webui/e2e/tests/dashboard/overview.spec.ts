import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'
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

// a rejected Kafka message, its key and value are only in `binary`
function rejectedMessage(n: number, key: string) {
    const reason = 'invalid message: missing property id'
    return {
        id: `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`,
        traits: { namespace: 'kafka', type: 'message', name: 'Kafka World', topic: 'orders' },
        time: t(n),
        failure: { status: 'Rejected', reason },
        data: { topic: 'orders', offset: -1, key: { binary: btoa(key) }, message: { binary: btoa('{}') }, error: reason },
    }
}

type FailedEvent = ReturnType<typeof failedRequest> | ReturnType<typeof rejectedMessage>

async function serveProblems(page: Page, events: () => FailedEvent[]) {
    await page.route(failedEvents, route => {
        const items = events()
        return route.fulfill({ json: { items, page: 1, size: 1000, total: items.length } })
    })
}

// Services and counters of a Mokapi without traffic, the HTTP service has counted `requests` and `errors`.
async function serveServices(page: Page, { requests = 0, errors = 0, activeServices = ['http'] } = {}) {
    const service = (name: string) => ({ name, type: 'http', metrics: { requests_total: requests, requests_errors_total: errors, request_timestamp: 0 } })
    await page.route('**/api/info', route => route.fulfill({
        json: { version: '0.11.0', activeServices, search: { enabled: true }, playground: { enabled: false } },
    }))
    await page.route('**/api/services', route => route.fulfill({ json: activeServices.length ? [service('Shop'), service('Books')] : [] }))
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

    test('the last activity of a tile has the full date as tooltip', async ({ page }) => {
        const overview = await openOverview(page)

        await expect(overview.tile('HTTP requests').locator('[title]')).toHaveAttribute('title', fullDate)
    })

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

    test('a row has title, status and reason, service, times and last', async ({ page }) => {
        const events = [failedRequest(2, '/pet'), failedRequest(9, '/pet'), failedRequest(20, '/store', { status: '500 Internal Server Error', reason: '' }, 'POST')]
        await serveProblems(page, () => events)
        const overview = await openOverview(page)

        await expect(overview.heading).toHaveText('2 problems')
        await expect(overview.table.getByRole('columnheader')).toHaveText(['What failed and why', 'Service', 'Times', 'Last'])
        const cells = overview.rows.first().getByRole('cell')
        await expect(cells.nth(0)).toContainText('404 Not Found no matching endpoint found')
        await expect(overview.link(overview.rows.first())).toHaveText(/^GET\s*\/pet$/)
        await expect(overview.link(overview.rows.first())).toHaveAccessibleName(/GET\s*\/pet/)
        await expect(overview.link(overview.rows.first())).toHaveAccessibleDescription('404 Not Found no matching endpoint found')
        await expect(cells.nth(1)).toHaveText('Swagger Petstore')
        await expect(cells.nth(2)).toHaveText('2')
        await expect(cells.nth(3)).toHaveText('2 min ago')
        await expect(cells.nth(3)).toHaveAttribute('title', fullDate)
        // an empty reason leaves the status alone
        await expect(overview.rows.nth(1).locator('.problem-failure')).toHaveText('500 Internal Server Error')
    })

    test('marks a 4xx as warning and other failures as error', async ({ page }) => {
        await serveProblems(page, () => [failedRequest(1, '/a'), failedRequest(2, '/b', { status: 'Script error', reason: 'x' })])
        const overview = await openOverview(page)

        await expect(overview.rows.nth(0).locator('.problem-status')).toHaveClass(/warning/)
        await expect(overview.rows.nth(1).locator('.problem-status')).toHaveClass(/error/)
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

    test('switches between the events of a problem', async ({ page }) => {
        const overview = await openPetstore(page)
        await clickRow(overview, 0)

        await expect(overview.panel.getByText('Same problem 2 times')).toBeVisible()
        const times = overview.panel.getByRole('group').getByRole('button')
        await expect(times).toHaveCount(2)
        await expect(times.first()).toHaveAttribute('aria-pressed', 'true')

        await times.last().click()

        await expect(page).toHaveURL(/\?event=00000000-0000-4000-8000-000000000003$/)
        await expect(times.last()).toHaveAttribute('aria-pressed', 'true')
        await expect(overview.selectedRow).toContainText('/pet')
    })

    test('Kafka messages with different keys share a row, the panel shows the key of the selected one', async ({ page }) => {
        await serveProblems(page, () => [rejectedMessage(1, 'order-1'), rejectedMessage(2, 'order-2')])
        const overview = await openOverview(page)
        await expect(overview.rows).toHaveCount(1)

        await clickRow(overview, 0)

        await expect(overview.panel.getByRole('heading', { level: 3 })).toHaveText(/^Kafka\s*orders$/)
        const facts = overview.panel.locator('.problem-facts')
        await expect(facts).toContainText(/Key\s*order-1/)

        await overview.panel.getByRole('group').getByRole('button').last().click()

        await expect(facts).toContainText(/Key\s*order-2/)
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

    for (const [name, options] of [['Ctrl/Cmd+click', { modifiers: ['ControlOrMeta' as const] }], ['a middle click', { button: 'middle' as const }]] as const) {
        test(`${name} on a title opens the full view in a new tab`, async ({ page }) => {
            const overview = await openPetstore(page)
            const { tabs } = layoutLocators(page)
            await expect(tabs).toHaveCount(1)

            await overview.link(overview.rows.first()).click(options)

            // like every new tab of the dashboard, it is shown right away, the Overview keeps its own tab
            await expect(tabs).toHaveCount(2)
            await expect(page).toHaveURL(/\/dashboard\/http\/requests\//)
            await expect(overview.panel).toHaveCount(0)
        })
    }

    test('the panel belongs to the view: another view closes it', async ({ page }) => {
        const overview = await openPetstore(page)
        await clickRow(overview, 0)
        await expect(overview.panel).toBeVisible()

        await page.getByRole('link', { name: 'Swagger Petstore' }).first().click()

        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Swagger%20Petstore/)
        await expect(overview.panel).toHaveCount(0)
    })

    test('a rejected mail has no full view, its title opens the panel', async ({ page }) => {
        const overview = await openOverview(page)
        await overview.showAll.click()

        await overview.link(overview.rows.filter({ hasText: 'Mail rejected by rule spam' })).click()

        await expect(overview.panel.locator('.problem-why')).toContainText('Mail rejected by rule spam')
        await expect(overview.panel.getByRole('link', { name: 'Full details' })).toHaveCount(0)
    })

    test('a link to an event that is not kept says so', async ({ page }) => {
        const overview = await openPetstore(page, '/dashboard?event=gone')

        await expect(overview.panel).toContainText('Event not found')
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

    for (const width of [1400, 1100, 700]) {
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
        const overview = await openOverview(page, '/dashboard?event=00000000-0000-4000-8000-000000000002')

        await expect(overview.panel.getByRole('heading', { level: 3 })).toContainText('/p2')
        await expect(overview.tiles.first()).toBeAttached()
        expect(await scrollTop(page)).toBe(0)
    })

    test('does not scroll after a click on a row when the panel is beside the table', async ({ page }) => {
        await serveProblems(page, () => many(5))
        await page.setViewportSize({ width: 1400, height: 500 })
        const overview = await openOverview(page)

        await clickRow(overview, 1)

        await expect(overview.panel.getByRole('heading', { level: 3 })).toContainText('/p2')
        expect(await scrollTop(page)).toBe(0)
    })

    test('the panel is docked at the right edge at full height, beside the table', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 700 })
        const overview = await openPetstore(page)
        await clickRow(overview, 0)

        const table = (await overview.table.boundingBox())!
        const panel = (await overview.panel.boundingBox())!
        const view = (await page.locator('.dashboard-view').boundingBox())!
        expect(panel.x).toBeGreaterThan(table.x + table.width)
        expect(panel.x + panel.width).toBeCloseTo(1400, 0)
        expect(panel.y).toBeCloseTo(view.y, 0)
        expect(panel.height).toBeCloseTo(view.height, 0)
    })

    test('where the view is too narrow the panel covers it, Problems leads back to the row', async ({ page }) => {
        await page.setViewportSize({ width: 1100, height: 700 })
        const overview = await openPetstore(page)
        await clickRow(overview, 1)

        await expect(overview.panel).toBeVisible()
        await expect(overview.table).toBeHidden()
        await expect(overview.panel.getByRole('button', { name: 'Close' })).toBeHidden()
        expect((await overview.panel.boundingBox())!.width).toBeGreaterThan(600)

        await overview.panel.getByRole('button', { name: 'Problems' }).click()

        await expect(overview.panel).toHaveCount(0)
        await expect(overview.table).toBeVisible()
        await expect(overview.link(overview.rows.nth(1))).toBeFocused()
    })

    test('while the panel covers the view the arrow keys step through the problems and Escape closes it', async ({ page }) => {
        await page.setViewportSize({ width: 1100, height: 700 })
        const overview = await openPetstore(page)
        await clickRow(overview, 1)
        await expect(overview.panel.getByRole('heading', { level: 3 })).toContainText('/store/order')

        await page.keyboard.press('ArrowUp')

        await expect(overview.panel.getByRole('heading', { level: 3 })).toContainText('/pet')
        await expect(overview.table).toBeHidden()

        await page.keyboard.press('Escape')

        await expect(overview.panel).toHaveCount(0)
        await expect(overview.link(overview.rows.nth(0))).toBeFocused()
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

test.describe('Overview: protocol tiles', () => {

    test('has a tile per protocol with its failed events that links to its page', async ({ page }) => {
        const overview = await openOverview(page)

        await expect(overview.tiles.locator('.overview-tile-label')).toHaveText([
            'HTTP requests', 'Kafka messages', 'MQTT messages', 'WebSocket messages', 'Mails', 'LDAP requests', 'Job runs',
        ])
        await expect(overview.tile('HTTP requests')).toContainText('4 failed')
        await expect(overview.tile('Mails')).toContainText('3 failed')
        await expect(overview.tile('Job runs')).toContainText('2 failed')
        // the runs of the job log, so more runs than failed ones
        await expect(overview.tile('Job runs').locator('.overview-tile-count')).toHaveText('14')

        await overview.tile('Kafka messages').click()
        await expect(page).toHaveURL(/\/dashboard\/kafka$/)
    })

    test('a middle click on a tile opens it in a new tab', async ({ page }) => {
        const overview = await openOverview(page)
        const { tab } = layoutLocators(page)

        await overview.tile('Mails').click({ button: 'middle' })

        await expect(tab('Mail')).toHaveCount(1)
        await expect(tab('Overview')).toHaveCount(1)
        await expect(page).toHaveURL(/\/dashboard\/mail$/)
    })
})

test.describe('Overview: states', () => {

    test('says that there are no problems', async ({ page }) => {
        await serveServices(page, { requests: 5 })
        await serveProblems(page, () => [])
        const overview = await openOverview(page)

        await expect(overview.heading).toHaveText('No problems')
        await expect(page.getByText('Failed requests, invalid messages and job errors show up here with their reason.')).toBeVisible()
        await expect(page.getByText('Older errors are no longer kept.')).toHaveCount(0)
        await expect(overview.table).toHaveCount(0)
        await expect(overview.tile('HTTP requests')).toContainText('10')
    })

    test('says that older errors are no longer kept', async ({ page }) => {
        await serveServices(page, { requests: 5, errors: 2 })
        await serveProblems(page, () => [])
        const overview = await openOverview(page)

        await expect(overview.heading).toHaveText('No problems')
        await expect(page.getByText('Older errors are no longer kept.')).toBeVisible()
    })

    test('waits for traffic', async ({ page }) => {
        await serveServices(page)
        await serveProblems(page, () => [])
        const overview = await openOverview(page)

        await expect(overview.heading).toHaveText('Waiting for traffic')
        await expect(page.getByText('2 services are ready. Requests, messages and jobs show up here as soon as they arrive.')).toBeVisible()
        await expect(overview.tile('HTTP requests')).toContainText('0')
        await expect(overview.tile('HTTP requests')).toContainText('no activity')
    })

    test('without a service says how to start', async ({ page }) => {
        await serveServices(page, { activeServices: [] })
        await serveProblems(page, () => [])
        const overview = await openOverview(page)

        await expect(overview.heading).toHaveText('No service available')
        await expect(page.getByText('mokapi ./petstore.yaml')).toBeVisible()
        await expect(overview.tiles).toHaveCount(0)
        await page.locator('.overview-page').getByRole('link', { name: 'Configs' }).click()
        await expect(page).toHaveURL(/\/dashboard\/configs$/)
    })

    test('claims nothing before the events are there', async ({ page }) => {
        let release = () => {}
        const answered = new Promise<void>(resolve => { release = resolve })
        await page.route(failedEvents, async route => {
            await answered
            await route.fulfill({ json: { items: [], page: 1, size: 1000, total: 0 } })
        })
        const overview = await openOverview(page)

        await expect(page.locator('.overview-page').getByRole('status')).toHaveText('Loading...')
        await expect(overview.heading).toHaveCount(0)
        await expect(overview.tiles).toHaveCount(0)

        release()
        await expect(overview.heading).toHaveText('No problems')
    })

    test('says when the problems could not be loaded', async ({ page }) => {
        await page.route(failedEvents, route => route.fulfill({ status: 500, body: 'broken' }))
        const overview = await openOverview(page)

        await expect(page.getByText('The problems could not be loaded.')).toBeVisible()
        await expect(overview.heading).toHaveCount(0)
    })

    test('says when the metrics could not be loaded and recovers with the next reload', async ({ page }) => {
        await serveServices(page, { requests: 3 })
        await serveProblems(page, () => [])
        let broken = true
        await page.route('**/api/metrics/app', route => broken ? route.fulfill({ status: 500, body: 'broken' }) : route.fallback())
        const overview = await openOverview(page, '/dashboard?refresh=1')

        await expect(page.getByRole('alert')).toHaveText('The metrics could not be loaded. Reload the page to try again.')
        await expect(overview.tiles).toHaveCount(0)

        broken = false
        await expect(overview.heading).toHaveText('No problems')
        await expect(page.getByRole('alert')).toHaveCount(0)
    })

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
