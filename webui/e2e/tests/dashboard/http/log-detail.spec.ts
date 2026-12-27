import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { ServiceSidesModel } from '../../models/entry-list'
import { HttpRequestLogModel } from '../../models/http'
import { pauseClock } from '../../helpers/clock'
import { boxOf } from '../../helpers/log-layout'

// The requests of an API on the left, the selected request on the right (spec dashboard-list-detail-layout, part 2). This is the
// reference for the frame of a log: the other protocols test their chip and rows only.
//
// Books API of the mock, newest first. GET /books: 12, 10, 8, 6, 3, 2. POST /books: 11, 7, 4 (7 failed). GET /users: 9, 5, 1.
const id = (n: number) => `dd0000${String(n).padStart(2, '0')}-0000-4000-8000-0000000000${String(n).padStart(2, '0')}`

const books = '/dashboard/http/services/Books%20API'
const booksPath = `${books}/paths/books`
const booksPost = `${booksPath}/post`
const serviceLog = `${books}#tab-requests`
const withRequest = (n: number, base = serviceLog) => base.includes('#') ? `${books}?request=${id(n)}#tab-requests` : `${base}?request=${id(n)}`

// Room of the area right of the sidebar (activity bar 56 px, sidebar 280 px)
const withRoom = (room: number) => ({ width: room + 56 + 280, height: 800 })

test.use({ viewport: { width: 1400, height: 900 } })

// the log on the left and the log of the path on the right, which show the same requests
function useLogs(page: Page, method = 'GET') {
    return {
        left: new HttpRequestLogModel(page),
        entryLog: new HttpRequestLogModel(page, `Requests for ${method}`),
        sides: new ServiceSidesModel(page, 'Books API'),
        scroll: page.locator('.detail-scroll'),
    }
}

const historyLength = (page: Page) => page.evaluate(() => history.length)
const scrollTop = (locator: ReturnType<Page['locator']>) => locator.evaluate(el => el.scrollTop)

test.describe('HTTP requests in a frame: from the log of a path', () => {
    test('a click on a row opens the log of the path on the left, with the request on the right', async ({ page }) => {
        const { left, entryLog, sides } = useLogs(page)
        const loads: string[] = []
        page.on('request', request => {
            const url = new URL(request.url())
            if (url.pathname === '/api/events' && url.searchParams.get('traits[path]') === '/books') {
                loads.push(url.search)
            }
        })
        await page.goto(booksPath)
        await expect(entryLog.rows).toHaveCount(6)
        const before = await historyLength(page)
        const loadsBefore = loads.length

        await entryLog.cell(entryLog.row(id(8)), 'Time').click()

        await test.step('the log of the path is on the left, the request on the right, in one step of the history', async () => {
            await expect(page).toHaveURL(new RegExp(`/paths/books\\?request=${id(8)}$`))
            await expect(sides.left.getByRole('tab', { name: 'Requests', exact: true })).toHaveAttribute('aria-selected', 'true')
            await expect(left.entryChip).toHaveText('Path: GET /books')
            await expect(left.rows).toHaveCount(6)
            // two logs show the requests of the path, but they were loaded once
            expect(loads).toHaveLength(loadsBefore)
            await expect(left.selectedRow.locator(`a[href$="/requests/${id(8)}"]`)).toHaveCount(1)
            await expect(left.panel.element).toBeVisible()
            await expect(sides.right.getByText('/books/{id}')).toHaveCount(0)
            expect(await historyLength(page)).toBe(before + 1)
        })

        await test.step('the panel is in the right side with Newer, Older and Full details, and no close button', async () => {
            await expect(sides.right.locator('.log-detail-panel')).toBeVisible()
            await expect(left.panel.element.getByRole('button', { name: 'Newer' })).toBeVisible()
            await expect(left.panel.element.getByRole('button', { name: 'Older' })).toBeVisible()
            await expect(left.panel.fullDetails).toBeVisible()
            await expect(left.panel.closeButton).toBeHidden()
            await expect(left.panel.element.getByRole('button', { name: '/books' })).toBeVisible()
        })

        await test.step('the path is hidden while its request is open: neither visible nor reachable', async () => {
            await expect(page.getByTestId('http-path')).toBeHidden()
            await expect(page.getByRole('heading', { name: 'Requests for GET' })).toBeHidden()
            await expect(page.locator('.detail-scroll')).toBeHidden()
        })
    })

    test('the request keeps its page: a click on page 2 of the log opens the same page on the left', async ({ page }) => {
        const { left, entryLog } = useLogs(page)
        await page.addInitScript(() => localStorage.setItem('page_size', '2'))
        await page.goto(booksPath)
        await expect(entryLog.rows).toHaveCount(2)
        await entryLog.log.getByLabel('Next').click()
        await expect(entryLog.rows).toHaveCount(2)
        await expect(entryLog.rows.first().locator(`a[href$="/requests/${id(8)}"]`)).toHaveCount(1)

        await entryLog.cell(entryLog.row(id(8)), 'Time').click()

        await expect(left.selectedRow.locator(`a[href$="/requests/${id(8)}"]`)).toHaveCount(1)
        await expect(left.log.getByText('Showing 2 of 6 requests')).toBeVisible()
        // Newer is on the first page, Older is on this one
        await expect(left.panel.element.getByRole('button', { name: 'Newer' })).toHaveAttribute('aria-disabled', 'true')
        await left.panel.element.getByRole('button', { name: 'Older' }).click()
        await expect(page).toHaveURL(new RegExp(`request=${id(6)}`))
        await expect(left.panel.element.getByRole('button', { name: 'Newer' })).not.toHaveAttribute('aria-disabled', 'true')
        await left.panel.element.getByRole('button', { name: 'Newer' }).click()
        await expect(page).toHaveURL(new RegExp(`request=${id(8)}`))
    })

    test('uses the filter of the log of the path: Only failed stays on', async ({ page }) => {
        const { left, entryLog } = useLogs(page, 'POST')
        await page.goto(booksPost)
        await entryLog.onlyFailed.click()
        await expect(entryLog.rows).toHaveCount(1)

        await entryLog.cell(entryLog.rows.first(), 'Time').click()

        // the request of the log of a method names that method in the chip
        await expect(left.entryChip).toHaveText('Path: POST /books')
        await expect(left.onlyFailed).toHaveAttribute('aria-pressed', 'true')
        await expect(left.rows).toHaveCount(1)
    })
})

test.describe('HTTP requests in a frame: the way back', () => {
    // the path in a window that is low, so that its log is below the fold and the right side scrolls
    test.use({ viewport: { width: 1400, height: 600 } })

    // the last request of the path is below the fold
    const lastRequest = id(6)

    async function openRequestFromPath(page: Page) {
        const logs = useLogs(page)
        await page.goto(booksPath)
        await expect(logs.entryLog.rows).toHaveCount(6)
        await logs.entryLog.row(lastRequest).scrollIntoViewIfNeeded()
        const scrolled = await scrollTop(logs.scroll)
        expect(scrolled).toBeGreaterThan(0)
        await logs.entryLog.cell(logs.entryLog.row(lastRequest), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${lastRequest}`))
        await expect(logs.left.panel.element).toBeVisible()
        return { ...logs, scrolled }
    }

    async function expectEntryBack({ page, scroll, entryLog, scrolled }: Awaited<ReturnType<typeof openRequestFromPath>> & { page: Page }) {
        await expect(page).toHaveURL(booksPath)
        await expect(page.getByTestId('http-path')).toBeVisible()
        await expect.poll(() => scrollTop(scroll)).toBe(scrolled)
        await expect(entryLog.row(lastRequest).getByRole('link')).toBeFocused()
        await expect(page.getByRole('region', { name: 'Request details' })).toHaveCount(0)
    }

    test('Escape shows the path with its scroll position and the focus on the row', async ({ page }) => {
        const opened = await openRequestFromPath(page)

        await page.keyboard.press('Escape')

        await expectEntryBack({ ...opened, page })

        await test.step('the path is in the history once: another Back leaves it', async () => {
            await page.goBack()

            await expect(page).not.toHaveURL(/\/paths\/books/)
        })
    })

    test('Back does the same', async ({ page }) => {
        const opened = await openRequestFromPath(page)

        await page.goBack()

        await expectEntryBack({ ...opened, page })
    })

    test('the button back above the request does the same', async ({ page }) => {
        const opened = await openRequestFromPath(page)

        await opened.left.panel.element.getByRole('button', { name: '/books' }).click()

        await expectEntryBack({ ...opened, page })

        // the focus is on the link of the row, as expectEntryBack saw
        await test.step('opened with Enter on the link of the row, the button back has the focus and the service stays on the left', async () => {
            await page.keyboard.press('Enter')

            const back = opened.left.panel.element.getByRole('button', { name: '/books' })
            await expect(back).toBeVisible()
            await expect(back).toBeFocused()
            await expect(page.getByTestId('service-name')).toBeVisible()
        })
    })

    test('Forward shows the request again', async ({ page }) => {
        const opened = await openRequestFromPath(page)
        await page.goBack()
        await expectEntryBack({ ...opened, page })

        await page.goForward()

        await expect(page).toHaveURL(new RegExp(`request=${id(6)}`))
        await expect(opened.left.panel.element).toBeVisible()
        await expect(opened.left.entryChip).toHaveText('Path: GET /books')
    })
})

test.describe('HTTP requests in a frame: the chip of the path', () => {
    test('x shows the whole log, the request stays and so does Only failed', async ({ page }) => {
        const { left, entryLog } = useLogs(page, 'POST')
        await page.goto(booksPost)
        await entryLog.onlyFailed.click()
        await entryLog.cell(entryLog.rows.first(), 'Time').click()
        await expect(left.rows).toHaveCount(1)
        await expect(left.panel.element).toBeVisible()
        const log = await left.log.elementHandle()
        await log!.evaluate(el => el.setAttribute('data-mounted', 'yes'))
        // the observer counts how often the panel leaves the page from here on: x must not mount it again
        await left.panel.element.evaluate(el => {
            ;(window as unknown as { gone: number }).gone = 0
            new MutationObserver(() => { if (!el.isConnected) { (window as unknown as { gone: number }).gone++ } }).observe(document.body, { childList: true, subtree: true })
        })

        await left.removeEntry.click()

        await test.step('the whole log is on the left, the request and Only failed stay', async () => {
            await expect(page).toHaveURL(new RegExp(`/services/Books%20API\\?request=${id(7)}#tab-requests$`))
            await expect(left.entryChip).toHaveCount(0)
            await expect(left.onlyFailed).toHaveAttribute('aria-pressed', 'true')
            await expect(left.rows).toHaveCount(1)
            await expect(left.selectedRow.locator(`a[href$="/requests/${id(7)}"]`)).toHaveCount(1)
            await expect(left.panel.element).toBeVisible()
            // the log was not mounted again, and it is the log of the whole service now
            await expect(left.log).toHaveAttribute('data-mounted', 'yes')
        })

        await test.step('without Only failed the whole log is there, and the request on the right did not flicker', async () => {
            await left.onlyFailed.click()
            await expect(left.rows).toHaveCount(12)

            expect(await page.evaluate(() => (window as unknown as { gone: number }).gone)).toBe(0)
            await expect(left.panel.element).toBeVisible()
        })
    })

    test('Escape after x closes the request and shows the overview, Back leads to the path', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.goto(booksPath)
        const entryLog = new HttpRequestLogModel(page, 'Requests for GET')
        await entryLog.cell(entryLog.row(id(8)), 'Time').click()
        await left.removeEntry.click()
        await expect(left.rows).toHaveCount(12)

        await page.keyboard.press('Escape')

        await expect(page).toHaveURL(/\/services\/Books%20API#tab-requests$/)
        await expect(left.panel.element).toHaveCount(0)
        await expect(sides.right.getByText('Failed last')).toBeVisible()
        await expect(left.rows).toHaveCount(12)

        await page.goBack()

        await expect(page).toHaveURL(booksPath)
        await expect(page.getByTestId('http-path')).toBeVisible()
    })

    test('keeps a long path inside of the toolbar: it is cut off and the filters stay in reach', async ({ page }) => {
        const { left } = useLogs(page)
        const long = '/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'
        await page.goto(`/dashboard/http/services/Swagger%20Petstore/paths${long}/post`)
        const petstoreLog = new HttpRequestLogModel(page, 'Requests for POST')
        await petstoreLog.cell(petstoreLog.rows.first(), 'Time').click()

        await expect(left.entryChip).toContainText('eirmod')
        const sides = await boxOf(page.getByRole('region', { name: 'Swagger Petstore', exact: true }))
        const box = await boxOf(left.entryChip)
        expect(box.x + box.width).toBeLessThanOrEqual(sides.x + sides.width)
        await expect(left.addFilter).toBeVisible()
        await expect(left.onlyFailed).toBeVisible()
        expect(await left.entryChip.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
    })
})

test.describe('HTTP requests in a frame: the log of the service', () => {
    test('shows the whole log on the left and the overview on the right, Open as tab is an icon beside Pause', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.goto(`${serviceLog.replace('#tab-requests', '')}?refresh=5#tab-requests`)

        await expect(page.getByRole('tab', { name: 'Requests', exact: true })).toHaveAttribute('aria-selected', 'true')
        await expect(left.rows).toHaveCount(12)
        await expect(left.entryChip).toHaveCount(0)
        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toBeVisible()
        const open = left.openAsTab
        await expect(open).toHaveAttribute('href', /\/dashboard\/http\/log\/Books%20API\?refresh=5$/)
        await expect(open).toHaveAttribute('title', 'Open as tab')
        await expect(open).toHaveText('')
        const [openBox, pauseBox] = [await boxOf(open), await boxOf(left.pause)]
        expect(openBox.x + openBox.width).toBeLessThanOrEqual(pauseBox.x)
        expect(pauseBox.x - (openBox.x + openBox.width)).toBeLessThan(24)
    })

    test('a click on a row shows the request on the right and replaces the step', async ({ page }) => {
        const { left } = useLogs(page)
        await page.goto(serviceLog)
        const before = await historyLength(page)

        await left.cell(left.row(id(9)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`\\?request=${id(9)}#tab-requests$`))
        await left.cell(left.row(id(5)), 'Time').click()

        await expect(page).toHaveURL(new RegExp(`\\?request=${id(5)}#tab-requests$`))
        expect(await historyLength(page)).toBe(before)
        await expect(left.panel.element).toContainText('/users')

        await test.step('the arrow keys step through the rows and replace the step too', async () => {
            await page.keyboard.press('ArrowDown')
            await expect(page).toHaveURL(new RegExp(`request=${id(4)}`))
            await page.keyboard.press('ArrowDown')
            await expect(page).toHaveURL(new RegExp(`request=${id(3)}`))
            await page.keyboard.press('ArrowUp')
            await expect(page).toHaveURL(new RegExp(`request=${id(4)}`))

            expect(await historyLength(page)).toBe(before)
            await expect(left.selectedRow.locator(`a[href$="/requests/${id(4)}"]`)).toHaveCount(1)
        })
    })

    test('a direct link shows the whole log with the marked row in view, once', async ({ page }) => {
        const { left } = useLogs(page)
        await page.setViewportSize({ width: 1400, height: 420 })
        await page.goto(`${books}?request=${id(1)}&refresh=1#tab-requests`)
        const scroller = page.locator('.sides-left .log-layout')

        await expect(left.row(id(1))).toBeInViewport()
        await expect.poll(() => scrollTop(scroller)).toBeGreaterThan(0)
        await scroller.evaluate(el => { el.scrollTop = 0 })
        await page.waitForTimeout(2200)

        expect(await scrollTop(scroller)).toBe(0)
    })
})

test.describe('HTTP requests in a frame: nothing moves', () => {
    test('the columns of the log on the left keep their place when a request is selected', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.goto(serviceLog)
        await expect(left.rows).toHaveCount(12)
        const columns = async () => Promise.all(['Time', 'Request', 'Status'].map(async name => {
            const box = await boxOf(left.table.getByRole('columnheader', { name }))
            return [name, Math.round(box.x), Math.round(box.width)]
        }))
        const before = await columns()
        const height = (await boxOf(left.row(id(12)))).height
        const width = (await boxOf(sides.left)).width

        await left.cell(left.row(id(11)), 'Time').click()
        await expect(left.panel.element).toBeVisible()

        expect(await columns()).toEqual(before)
        expect((await boxOf(left.row(id(12)))).height).toBeCloseTo(height, 0)
        // the left side has the same width with and without a request
        expect((await boxOf(sides.left)).width).toBe(width)
    })

    test('keeps the time in the row of a request in one line at 1400 px with an open sidebar', async ({ page }) => {
        const { left } = useLogs(page)
        await page.goto(serviceLog)
        await expect(left.rows).toHaveCount(12)

        await expect(left.table.getByRole('columnheader', { name: 'Time' })).toBeVisible()
        const [row, time] = [await boxOf(left.row(id(12))), await boxOf(left.cell(left.row(id(12)), 'Time'))]
        expect(time.height).toBeLessThan(row.height + 1)
        await expect(left.row(id(12)).locator('.log-time-below')).toBeHidden()
    })
})

test.describe('HTTP requests in a frame: room', () => {
    test('shows both sides from 760 px', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.setViewportSize(withRoom(760))
        await page.goto(withRequest(12, booksPath))

        await expect(left.rows.first()).toBeVisible()
        await expect(left.panel.element).toBeVisible()
        await expect(sides.left).toBeVisible()
        await expect(left.panel.element.getByRole('button', { name: 'Requests' })).toBeHidden()
    })

    test('shows the request in the full width below 760 px, with a button back to the path', async ({ page }) => {
        const { left, sides, entryLog, scroll } = useLogs(page)
        // low, so that the log is below the fold of the path
        await page.setViewportSize({ ...withRoom(759), height: 420 })
        await page.goto(booksPath)
        const row = entryLog.row(id(8))
        await expect(row).toBeVisible()
        await row.scrollIntoViewIfNeeded()
        const scrolled = await scrollTop(scroll)
        expect(scrolled).toBeGreaterThan(0)
        await entryLog.cell(row, 'Time').click()

        await expect(left.panel.element).toBeVisible()
        await expect(sides.left).toBeHidden()
        const back = left.panel.element.getByRole('button', { name: '/books' })
        await expect(back).toBeVisible()
        // the request is shown from its top, not from the scroll position of the path
        await expect(back).toBeInViewport()
        await back.click()

        await expect(page).toHaveURL(booksPath)
        await expect(page.getByTestId('http-path')).toBeVisible()
        await expect(sides.left).toBeHidden()
        await expect.poll(() => scrollTop(scroll)).toBe(scrolled)
        await expect(row.getByRole('link')).toBeFocused()
    })

    test('shows the request in a log tab with a button back to the log below 760 px', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.setViewportSize(withRoom(759))
        await page.goto(serviceLog)
        await expect(left.rows.first()).toBeVisible()
        const scroller = page.locator('.sides-left .log-layout')
        await scroller.evaluate(el => { el.scrollTop = 40 })
        await left.cell(left.row(id(9)), 'Time').click()

        await expect(sides.left).toBeHidden()
        const back = left.panel.element.getByRole('button', { name: 'Requests' })
        await expect(back).toBeVisible()
        await expect(left.panel.element).toContainText('/users')

        await test.step('the log on the left stays mounted while its request covers it: the arrow keys work', async () => {
            await expect(page.locator('.sides-left tbody tr')).toHaveCount(12)

            await page.keyboard.press('ArrowDown')

            await expect(page).toHaveURL(new RegExp(`request=${id(8)}`))
            await expect(left.panel.element).toContainText('/books')
            await expect(left.panel.element).not.toContainText('/users')
            await expect(sides.left).toBeHidden()
        })

        await back.click()

        await expect(page).toHaveURL(serviceLog)
        await expect(left.rows.first()).toBeVisible()
        await expect(left.selectedRow).toHaveCount(0)
        await expect(sides.right).toHaveCount(0)
    })
})

// The right side has the color of the view for the path, the overview and the request. The panel of a log beside a list (outside of
// the frame) has the color of the sidebar and is not part of this.
test.describe('HTTP requests in a frame: color of the right side', () => {
    for (const theme of ['dark', 'light']) {
        test(`the request has the background of the path in the ${theme} theme`, async ({ page }) => {
            await page.addInitScript(t => localStorage.setItem('theme', t), theme)
            // the first color of a box or of its ancestors that isn't transparent
            const backgroundOf = (selector: string) => page.locator(selector).first().evaluate(element => {
                for (let node: Element | null = element; node; node = node.parentElement) {
                    const color = getComputedStyle(node).backgroundColor
                    if (color !== 'rgba(0, 0, 0, 0)' && color !== 'transparent') {
                        return color
                    }
                }
                return undefined
            })
            await page.goto(booksPath)
            await expect(page.getByTestId('http-path')).toBeVisible()
            const path = await backgroundOf('.detail-scroll')

            await page.goto(withRequest(8))
            await expect(page.locator('.detail-panel-place .log-detail-panel')).toBeVisible()

            expect(path).toBeDefined()
            expect(await backgroundOf('.detail-panel-place .log-detail-panel')).toBe(path)
        })
    }
})

// What the two sides say when there is nothing to show, or nothing that matches (spec dashboard-list-detail-layout, table "States")
test.describe('HTTP requests in a frame: states', () => {
    test('a request of a path that is gone says so and leads back to the path', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.goto(`${booksPath}?request=0000dead-0000-4000-8000-000000000000`)

        await expect(left.panel.element.getByRole('heading', { name: 'HTTP request not found' })).toBeVisible()
        await expect(left.selectedRow).toHaveCount(0)
        await expect(left.entryChip).toHaveText('Path: GET /books')
        await expect(left.rows).toHaveCount(6)
        await left.panel.element.getByRole('button', { name: '/books' }).click()

        await expect(page).toHaveURL(new RegExp('/paths/books$'))
        await expect(sides.right.getByTestId('http-path')).toBeVisible()
        await expect(left.panel.element).toHaveCount(0)
    })
})

// The popovers are 22rem wide, the left side has about 290 px of content at its smallest (760 px of room)
test.describe('HTTP requests in a frame: filter popovers in the narrowest left side', () => {
    test('the popovers of the filters are neither cut off nor outside of the window', async ({ page }) => {
        const { left } = useLogs(page)
        await page.goto(serviceLog)
        await expect(left.rows).toHaveCount(12)

        await test.step('a filter popover is not cut off by the left side at 1400 px', async () => {
            const popover = await left.openAddFilter('Request Header')

            await expect(popover).toBeVisible()
            const [box, side] = [await boxOf(popover), await boxOf(page.getByRole('region', { name: 'Books API', exact: true }))]
            expect(box.x).toBeGreaterThanOrEqual(side.x)
            expect(box.x + box.width).toBeLessThanOrEqual(side.x + side.width + 1)
            // nothing of it is hidden by the right side or the scroll area of the rows
            const hit = await page.evaluate(({ x, y }) => document.elementFromPoint(x, y)?.closest('[role="dialog"]') !== null, { x: box.x + box.width - 8, y: box.y + box.height - 8 })
            expect(hit).toBe(true)
        })

        await page.setViewportSize(withRoom(760))
        await page.goto(withRequest(8, booksPath))
        await expect(left.rows).toHaveCount(6)

        for (const field of ['Request Header', 'Response Header', 'Status Code'] as const) {
            await test.step(`the popover of ${field} in the narrowest left side`, async () => {
                const popover = await left.openAddFilter(field)

                await expect(popover).toBeVisible()
                const box = await boxOf(popover)
                const side = await boxOf(page.getByRole('region', { name: 'Books API', exact: true }))
                expect(box.x).toBeGreaterThanOrEqual(0)
                expect(box.x + box.width).toBeLessThanOrEqual(page.viewportSize()!.width)
                expect(box.x + box.width).toBeLessThanOrEqual(side.x + side.width + 1)
                const hit = await page.evaluate(({ x, y }) => document.elementFromPoint(x, y)?.closest('[role="dialog"]') !== null, { x: box.x + box.width - 8, y: box.y + box.height - 8 })
                expect(hit).toBe(true)

                // the next field opens a new popover: this one is closed and its empty filter is gone
                await page.keyboard.press('Escape')
                await expect(popover).toHaveCount(0)
            })
        }
    })
})

// The log on the left shows the same rows while it updates: selection, filter, scroll position and focus stay
test.describe('HTTP requests in a frame: live update keeps the place', () => {
    test('a new request arrives and the filter, the scroll position and the focus stay', async ({ page }) => {
        const { left } = useLogs(page)
        let arrived = false
        await page.route('**/api/events?*', async route => {
            const response = await route.fetch()
            if (!arrived) {
                return route.fulfill({ response })
            }
            const body = await response.json()
            const first = body.items[0]
            return route.fulfill({ response, json: { ...body, items: [{ ...first, id: id(99), time: '2023-02-14T10:59:00.000000+01:00' }, ...body.items], total: body.total + 1 } })
        })
        await page.setViewportSize({ width: 1400, height: 420 })
        await page.clock.install()
        await page.goto(`${books}?request=${id(3)}&refresh=1#tab-requests`)
        const popover = await left.openAddFilter('Method')
        await popover.getByRole('combobox', { name: 'Method' }).selectOption('GET')
        await page.keyboard.press('Escape')
        await expect(left.rows).toHaveCount(9)
        await expect(left.row(id(3))).toBeInViewport()
        await pauseClock(page)
        const scroller = page.locator('.sides-left .log-layout')
        const link = left.row(id(3)).getByRole('link')
        await link.focus()
        expect(await scrollTop(scroller)).toBeGreaterThan(0)
        // the browser keeps what the user looks at in place when a row is added above
        const placeBefore = (await boxOf(link)).y

        arrived = true
        await page.clock.runFor(1000)

        await expect(left.rows).toHaveCount(10)
        await expect(left.chips).toHaveText(['Method: GET'])
        await expect(left.selectedRow.locator(`a[href$="/requests/${id(3)}"]`)).toHaveCount(1)
        await expect(link).toBeFocused()
        expect(Math.abs((await boxOf(link)).y - placeBefore)).toBeLessThanOrEqual(1)
        expect(await scrollTop(scroller)).toBeGreaterThan(0)
        await expect(page).toHaveURL(new RegExp(`request=${id(3)}`))
    })
})

// Docs and the Storybook addon link to the old form of the address of an operation (see "HTTP dashboard routes"): the redirect
// keeps the query, so the link ends in the new layout.
test.describe('HTTP requests in a frame: links from outside', () => {
    test('a link in the old form of a path with a request shows the log on the left and the request on the right', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.goto(`${books}/books?request=${id(8)}`)

        await expect(page).toHaveURL(new RegExp(`/paths/books\\?request=${id(8)}$`))
        await expect(left.entryChip).toHaveText('Path: GET /books')
        await expect(left.rows).toHaveCount(6)
        await expect(left.selectedRow.locator(`a[href$="/requests/${id(8)}"]`)).toHaveCount(1)
        await expect(left.panel.element).toBeVisible()
        await expect(sides.left.getByRole('tab', { name: 'Requests', exact: true })).toHaveAttribute('aria-selected', 'true')
    })
})
