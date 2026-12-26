import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'
import { layoutLocators } from '../../models/layout'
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
        ...layoutLocators(page),
        scroll: page.locator('.detail-scroll'),
    }
}

const historyLength = (page: Page) => page.evaluate(() => history.length)
const scrollTop = (locator: ReturnType<Page['locator']>) => locator.evaluate(el => el.scrollTop)

test.describe('HTTP requests in a frame: from the log of a path', () => {
    test('a click on a row opens the log of the path on the left, with the request on the right', async ({ page }) => {
        const { left, entryLog, sides } = useLogs(page)
        await page.goto(booksPath)
        await expect(entryLog.rows).toHaveCount(6)
        const before = await historyLength(page)

        await entryLog.cell(entryLog.row(id(8)), 'Time').click()

        await expect(page).toHaveURL(new RegExp(`/paths/books\\?request=${id(8)}$`))
        await expect(sides.left.getByRole('tab', { name: 'Requests', exact: true })).toHaveAttribute('aria-selected', 'true')
        await expect(left.entryChip).toHaveText('Path: GET /books')
        await expect(left.rows).toHaveCount(6)
        await expect(left.selectedRow.locator(`a[href$="/requests/${id(8)}"]`)).toHaveCount(1)
        await expect(left.panel.element).toBeVisible()
        await expect(sides.right.getByText('/books/{id}')).toHaveCount(0)
        expect(await historyLength(page)).toBe(before + 1)
    })

    test('shows the panel in the right side with Newer, Older and Full details, and no close button', async ({ page }) => {
        const { left, entryLog, sides } = useLogs(page)
        await page.goto(booksPath)
        await entryLog.cell(entryLog.row(id(8)), 'Time').click()

        await expect(sides.right.locator('.log-detail-panel')).toBeVisible()
        await expect(left.panel.element.getByRole('button', { name: 'Newer' })).toBeVisible()
        await expect(left.panel.element.getByRole('button', { name: 'Older' })).toBeVisible()
        await expect(left.panel.fullDetails).toBeVisible()
        await expect(left.panel.closeButton).toBeHidden()
        await expect(left.panel.element.getByRole('button', { name: '/books' })).toBeVisible()
    })

    test('hides the path while its request is open: it is neither visible nor reachable', async ({ page }) => {
        const { entryLog } = useLogs(page)
        await page.goto(booksPath)
        await entryLog.cell(entryLog.row(id(8)), 'Time').click()

        await expect(page.getByTestId('http-path')).toBeHidden()
        await expect(page.getByRole('heading', { name: 'Requests for GET' })).toBeHidden()
        await expect(page.locator('.detail-scroll')).toBeHidden()
    })

    test('opens a request of the log of a method with that method in the chip', async ({ page }) => {
        const { left, entryLog } = useLogs(page, 'POST')
        await page.goto(booksPost)
        await entryLog.cell(entryLog.row(id(7)), 'Time').click()

        await expect(left.entryChip).toHaveText('Path: POST /books')
    })

    test('names the method that the path view shows when the URL has none', async ({ page }) => {
        const { left, entryLog } = useLogs(page)
        await page.goto(booksPath)
        await page.getByRole('group', { name: 'Method' }).getByRole('button', { name: /^POST/ }).click()
        await expect(page).toHaveURL(/\/paths\/books\/post$/)
        await page.goBack()
        await expect(page).toHaveURL(/\/paths\/books$/)
        await expect(entryLog.rows).toHaveCount(6)

        await entryLog.cell(entryLog.rows.first(), 'Time').click()

        await expect(left.entryChip).toHaveText('Path: GET /books')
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

        await expect(left.onlyFailed).toHaveAttribute('aria-pressed', 'true')
        await expect(left.rows).toHaveCount(1)
    })

    test('loads the requests once, although two logs show them', async ({ page }) => {
        const { left, entryLog } = useLogs(page)
        const loads: string[] = []
        page.on('request', request => {
            const url = new URL(request.url())
            if (url.pathname === '/api/events' && url.searchParams.get('traits[path]') === '/books') {
                loads.push(url.search)
            }
        })
        await page.goto(booksPath)
        await expect(entryLog.rows).toHaveCount(6)
        const before = loads.length

        await entryLog.cell(entryLog.row(id(8)), 'Time').click()
        await expect(left.rows).toHaveCount(6)

        expect(loads).toHaveLength(before)
    })
})

test.describe('HTTP requests in a frame: the way back', () => {
    // the path in a window that is low, so that its log is below the fold and the right side scrolls
    test.use({ viewport: { width: 1400, height: 600 } })

    async function openRequestFromPath(page: Page, n = 6) {
        const logs = useLogs(page)
        await page.goto(booksPath)
        await expect(logs.entryLog.rows).toHaveCount(6)
        await logs.entryLog.row(id(n)).scrollIntoViewIfNeeded()
        const scrolled = await scrollTop(logs.scroll)
        expect(scrolled).toBeGreaterThan(0)
        await logs.entryLog.cell(logs.entryLog.row(id(n)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(n)}`))
        await expect(logs.left.panel.element).toBeVisible()
        return { ...logs, scrolled }
    }

    async function expectEntryBack({ page, scroll, entryLog, scrolled }: Awaited<ReturnType<typeof openRequestFromPath>> & { page: Page }, n = 6) {
        await expect(page).toHaveURL(booksPath)
        await expect(page.getByTestId('http-path')).toBeVisible()
        await expect.poll(() => scrollTop(scroll)).toBe(scrolled)
        await expect(entryLog.row(id(n)).getByRole('link')).toBeFocused()
        await expect(page.getByRole('region', { name: 'Request details' })).toHaveCount(0)
    }

    test('Escape shows the path with its scroll position and the focus on the row', async ({ page }) => {
        const opened = await openRequestFromPath(page)

        await page.keyboard.press('Escape')

        await expectEntryBack({ ...opened, page })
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
    })

    test('shows the filter that was set on the left: Only failed on and off', async ({ page }) => {
        const { left, entryLog } = useLogs(page, 'POST')
        await page.goto(booksPost)
        await expect(entryLog.rows).toHaveCount(3)
        await entryLog.cell(entryLog.row(id(11)), 'Time').click()
        await expect(left.panel.element).toBeVisible()

        await left.onlyFailed.click()
        await expect(left.rows).toHaveCount(1)
        await page.goBack()

        await expect(entryLog.onlyFailed).toHaveAttribute('aria-pressed', 'true')
        await expect(entryLog.rows).toHaveCount(1)
        await entryLog.cell(entryLog.rows.first(), 'Time').click()
        await left.onlyFailed.click()
        await expect(left.rows).toHaveCount(3)
        await page.goBack()

        await expect(entryLog.onlyFailed).toHaveAttribute('aria-pressed', 'false')
        await expect(entryLog.rows).toHaveCount(3)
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

    test('the path is in the history once: another Back leaves it', async ({ page }) => {
        const opened = await openRequestFromPath(page)
        await page.keyboard.press('Escape')
        await expectEntryBack({ ...opened, page })

        await page.goBack()

        await expect(page).not.toHaveURL(/\/paths\/books/)
    })

    test('after stepping to another request the focus is on the row of the last one', async ({ page }) => {
        const opened = await openRequestFromPath(page, 8)

        await page.keyboard.press('ArrowDown')
        await expect(page).toHaveURL(new RegExp(`request=${id(6)}`))
        await page.keyboard.press('Escape')

        await expect(page).toHaveURL(booksPath)
        await expect(opened.entryLog.row(id(6)).getByRole('link')).toBeFocused()
        await expect.poll(() => scrollTop(opened.scroll)).toBeGreaterThan(0)
    })

    test('keeps the focus where it is when the request was opened in the log on the left', async ({ page }) => {
        const { left } = useLogs(page)
        await page.goto(withRequest(12, booksPath))
        await expect(left.rows).toHaveCount(6)
        await left.row(id(10)).getByRole('link').focus()
        await left.cell(left.row(id(10)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(10)}`))

        await page.keyboard.press('Escape')

        await expect(page).not.toHaveURL(/request=/)
        await expect(page.getByTestId('http-path')).toBeVisible()
    })
})

test.describe('HTTP requests in a frame: the chip of the path', () => {
    test('x shows the whole log, the request stays and so does Only failed', async ({ page }) => {
        const { left, entryLog } = useLogs(page, 'POST')
        await page.goto(booksPost)
        await entryLog.onlyFailed.click()
        await entryLog.cell(entryLog.rows.first(), 'Time').click()
        await expect(left.rows).toHaveCount(1)
        const log = await left.log.elementHandle()
        await log!.evaluate(el => el.setAttribute('data-mounted', 'yes'))

        await left.removeEntry.click()

        await expect(page).toHaveURL(new RegExp(`/services/Books%20API\\?request=${id(7)}#tab-requests$`))
        await expect(left.entryChip).toHaveCount(0)
        await expect(left.onlyFailed).toHaveAttribute('aria-pressed', 'true')
        await expect(left.rows).toHaveCount(1)
        await expect(left.selectedRow.locator(`a[href$="/requests/${id(7)}"]`)).toHaveCount(1)
        await expect(left.panel.element).toBeVisible()
        // the log was not mounted again, and it is the log of the whole service now
        await expect(left.log).toHaveAttribute('data-mounted', 'yes')
        await left.onlyFailed.click()
        await expect(left.rows).toHaveCount(12)
    })

    test('x keeps the request on the right without flicker', async ({ page }) => {
        const { left, entryLog } = useLogs(page)
        await page.goto(booksPath)
        await entryLog.cell(entryLog.row(id(8)), 'Time').click()
        await expect(left.panel.element).toBeVisible()
        await left.panel.element.evaluate(el => {
            ;(window as unknown as { gone: number }).gone = 0
            new MutationObserver(() => { if (!el.isConnected) { (window as unknown as { gone: number }).gone++ } }).observe(document.body, { childList: true, subtree: true })
        })

        await left.removeEntry.click()
        await expect(page).toHaveURL(/#tab-requests$/)
        await expect(left.rows).toHaveCount(12)

        expect(await page.evaluate(() => (window as unknown as { gone: number }).gone)).toBe(0)
        await expect(left.panel.element).toBeVisible()
    })

    test('x stays in the dashboard tab, also if another tab shows the service', async ({ page }) => {
        const { entryLog, left, tabs, activeTab } = useLogs(page)
        await page.goto(books)
        await page.getByRole('tab', { name: 'Paths' }).click()
        await new EntryListModel(page).entry('/books').click({ modifiers: ['ControlOrMeta'] })
        await expect(tabs).toHaveText(['Books API', '/books'])
        await entryLog.cell(entryLog.row(id(8)), 'Time').click()
        await expect(activeTab).toHaveText('/books')

        await left.removeEntry.click()

        await expect(page).toHaveURL(/#tab-requests$/)
        await expect(left.rows).toHaveCount(12)
        await expect(tabs).toHaveText(['Books API', 'Books API'])
        await expect(tabs.nth(1)).toHaveClass(/active/)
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

    test('Back right after x leads to the path', async ({ page }) => {
        const { left, entryLog } = useLogs(page)
        await page.goto(booksPath)
        await entryLog.cell(entryLog.row(id(8)), 'Time').click()
        await left.removeEntry.click()
        await expect(page).toHaveURL(/#tab-requests$/)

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

    test('a direct link of a path with a request shows the log filtered by the path', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.goto(withRequest(8, booksPath))

        await expect(left.entryChip).toHaveText('Path: GET /books')
        await expect(left.rows).toHaveCount(6)
        await expect(left.selectedRow.locator(`a[href$="/requests/${id(8)}"]`)).toHaveCount(1)
        await expect(left.panel.element).toBeVisible()
        await expect(sides.left.getByRole('tab', { name: 'Requests', exact: true })).toHaveAttribute('aria-selected', 'true')
    })

    test('the arrow keys step through the rows and replace the step', async ({ page }) => {
        const { left } = useLogs(page)
        await page.goto(withRequest(12))
        await expect(left.rows).toHaveCount(12)
        const before = await historyLength(page)

        await page.keyboard.press('ArrowDown')
        await expect(page).toHaveURL(new RegExp(`request=${id(11)}`))
        await page.keyboard.press('ArrowDown')
        await expect(page).toHaveURL(new RegExp(`request=${id(10)}`))
        await page.keyboard.press('ArrowUp')
        await expect(page).toHaveURL(new RegExp(`request=${id(11)}`))

        expect(await historyLength(page)).toBe(before)
        await expect(left.selectedRow.locator(`a[href$="/requests/${id(11)}"]`)).toHaveCount(1)
    })

    test('the arrow keys move one row per key although the path shows the log too', async ({ page }) => {
        const { left } = useLogs(page)
        await page.goto(withRequest(12, booksPath))
        await expect(left.rows).toHaveCount(6)

        await page.keyboard.press('ArrowDown')

        await expect(page).toHaveURL(new RegExp(`request=${id(10)}`))
        await page.keyboard.press('ArrowDown')
        await expect(page).toHaveURL(new RegExp(`request=${id(8)}`))
    })

    test('Escape closes an open filter popover first, then the request', async ({ page }) => {
        const { left } = useLogs(page)
        await page.goto(withRequest(12))
        await expect(left.rows).toHaveCount(12)
        const popover = await left.openAddFilter('Method')
        await expect(popover).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(popover).toHaveCount(0)
        await expect(left.panel.element).toBeVisible()
        await page.keyboard.press('Escape')
        await expect(left.panel.element).toHaveCount(0)
        await expect(page).toHaveURL(serviceLog)
    })

    test('a filter popover is not cut off by the narrow left side', async ({ page }) => {
        const { left } = useLogs(page)
        await page.goto(serviceLog)
        await expect(left.rows).toHaveCount(12)

        const popover = await left.openAddFilter('Request Header')

        await expect(popover).toBeVisible()
        const [box, side] = [await boxOf(popover), await boxOf(page.getByRole('region', { name: 'Books API', exact: true }))]
        expect(box.x).toBeGreaterThanOrEqual(side.x)
        expect(box.x + box.width).toBeLessThanOrEqual(side.x + side.width + 1)
        // nothing of it is hidden by the right side or the scroll area of the rows
        const hit = await page.evaluate(({ x, y }) => document.elementFromPoint(x, y)?.closest('[role="dialog"]') !== null, { x: box.x + box.width - 8, y: box.y + box.height - 8 })
        expect(hit).toBe(true)
    })

    test('the name of the service closes the request and shows the overview, the log stays on the left', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.goto(withRequest(12))
        await expect(left.rows).toHaveCount(12)

        await page.getByTestId('service-name').click()

        await expect(page).toHaveURL(serviceLog)
        await expect(left.rows).toHaveCount(12)
        await expect(left.panel.element).toHaveCount(0)
        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toBeVisible()
    })

    test('the tab Paths shows the list of the paths and the overview', async ({ page }) => {
        const { sides } = useLogs(page)
        await page.goto(withRequest(12, booksPath))

        await page.getByRole('tab', { name: /^Paths/ }).click()

        await expect(page).toHaveURL(/\/services\/Books%20API#tab-paths$/)
        await expect(new EntryListModel(page).entry('/books')).toBeVisible()
        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toBeVisible()
        await page.goBack()
        await expect(page).toHaveURL(new RegExp(`/paths/books\\?request=${id(12)}$`))
    })

    test('Failed last opens the whole log with the failure on the right', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.goto(books)
        await sides.right.getByRole('region', { name: 'Failed last' }).getByRole('link').first().click()

        await expect(page).toHaveURL(/\?request=.+#tab-requests$/)
        await expect(left.rows).toHaveCount(12)
        await expect(left.panel.element).toBeVisible()
        await expect(left.selectedRow).toHaveCount(1)
    })

    test('a request that is gone says so on the right, and Escape closes it', async ({ page }) => {
        const { left } = useLogs(page)
        await page.goto(`${books}?request=0000dead-0000-4000-8000-000000000000#tab-requests`)

        await expect(left.panel.element.getByRole('heading', { name: 'HTTP request not found' })).toBeVisible()
        await expect(left.selectedRow).toHaveCount(0)
        await page.keyboard.press('Escape')

        await expect(page).toHaveURL(serviceLog)
        await expect(left.panel.element).toHaveCount(0)
    })

    test('a selection on a tab without a log is ignored', async ({ page }) => {
        const { sides } = useLogs(page)
        await page.goto(`${books}?request=${id(3)}#tab-servers`)

        await expect(page.getByRole('tab', { name: 'Servers' })).toHaveAttribute('aria-selected', 'true')
        await expect(page.getByRole('region', { name: 'Request details' })).toHaveCount(0)
        await expect(sides.right).toHaveCount(0)
    })
})

test.describe('HTTP requests in a frame: nothing moves', () => {
    test('the columns of the log on the left keep their place when a request is selected', async ({ page }) => {
        const { left } = useLogs(page)
        await page.goto(serviceLog)
        await expect(left.rows).toHaveCount(12)
        const columns = async () => Promise.all(['Time', 'Request', 'Status'].map(async name => {
            const box = await boxOf(left.table.getByRole('columnheader', { name }))
            return [name, Math.round(box.x), Math.round(box.width)]
        }))
        const before = await columns()
        const height = (await boxOf(left.row(id(12)))).height

        await left.cell(left.row(id(11)), 'Time').click()
        await expect(left.panel.element).toBeVisible()

        expect(await columns()).toEqual(before)
        expect((await boxOf(left.row(id(12)))).height).toBeCloseTo(height, 0)
    })

    test('the left side has the same width with and without a request', async ({ page }) => {
        const { sides, left } = useLogs(page)
        await page.goto(serviceLog)
        const before = (await boxOf(sides.left)).width

        await left.cell(left.row(id(11)), 'Time').click()
        await expect(left.panel.element).toBeVisible()

        expect((await boxOf(sides.left)).width).toBe(before)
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

    test('does not scroll the page sideways at 1400, 1000 and 700 px', async ({ page }) => {
        for (const width of [1400, 1000, 700]) {
            await page.setViewportSize({ width, height: 800 })
            await page.goto(withRequest(12))
            // below 760 px the log is hidden behind its request
            await expect(page.locator('.sides-left tbody tr').first()).toBeAttached()
            expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
        }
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
        const { left, sides, entryLog } = useLogs(page)
        await page.setViewportSize(withRoom(759))
        await page.goto(booksPath)
        await entryLog.cell(entryLog.row(id(8)), 'Time').click()

        await expect(left.panel.element).toBeVisible()
        await expect(sides.left).toBeHidden()
        const back = left.panel.element.getByRole('button', { name: '/books' })
        await expect(back).toBeVisible()
        await back.click()

        await expect(page).toHaveURL(booksPath)
        await expect(page.getByTestId('http-path')).toBeVisible()
        await expect(sides.left).toBeHidden()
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
        await back.click()

        await expect(page).toHaveURL(serviceLog)
        await expect(left.rows.first()).toBeVisible()
        await expect(left.selectedRow).toHaveCount(0)
        await expect(sides.right).toHaveCount(0)
    })

    test('keeps the log on the left mounted while its request covers it: arrow keys work', async ({ page }) => {
        const { left } = useLogs(page)
        await page.setViewportSize(withRoom(700))
        await page.goto(withRequest(12))
        await expect(page.locator('.sides-left tbody tr')).toHaveCount(12)

        await page.keyboard.press('ArrowDown')

        await expect(page).toHaveURL(new RegExp(`request=${id(11)}`))
        await expect(left.panel.element).toContainText('POST')
    })
})

test.describe('HTTP requests in a frame: live update and Pause', () => {
    const arriving = (item: ServiceEvent): ServiceEvent => ({ ...item, id: id(99), time: '2023-02-14T10:59:00.000000+01:00' })

    async function serveArrivingRequest(page: Page) {
        let arrived = false
        await page.route('**/api/events?*', async route => {
            const response = await route.fetch()
            if (!arrived) {
                return route.fulfill({ response })
            }
            const body = await response.json()
            return route.fulfill({ response, json: { ...body, items: [arriving(body.items[0]), ...body.items], total: body.total + 1 } })
        })
        return { arrive: () => { arrived = true } }
    }

    test('a new request arrives in both logs and the selection stays', async ({ page }) => {
        const { left, entryLog } = useLogs(page)
        const events = await serveArrivingRequest(page)
        await page.clock.install()
        await page.goto(`${booksPath}?refresh=1`)
        await expect(entryLog.rows).toHaveCount(6)
        await pauseClock(page)
        await entryLog.cell(entryLog.row(id(8)), 'Time').click()
        await expect(left.selectedRow).toHaveCount(1)

        events.arrive()
        await page.clock.runFor(1000)

        await expect(left.rows).toHaveCount(7)
        await expect(left.selectedRow.locator(`a[href$="/requests/${id(8)}"]`)).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`request=${id(8)}`))
    })

    test('Pause belongs to the log on the left and runs again after a click in the log of the path', async ({ page }) => {
        const { left, entryLog } = useLogs(page)
        await page.goto(`${booksPath}?refresh=5`)
        await expect(entryLog.rows).toHaveCount(6)
        await entryLog.pause.click()
        await expect(entryLog.paused).toBeVisible()

        await entryLog.cell(entryLog.row(id(8)), 'Time').click()

        await expect(left.pause).toBeVisible()
        await expect(left.paused).toHaveCount(0)
        await left.pause.click()
        await expect(left.paused).toBeVisible()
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
    const emptyPage = { items: [], page: 1, size: 20, total: 0 }
    const isFailedQuery = (url: string) => new URL(url).searchParams.get('failed') === 'true'

    test('a service without requests says so in the log and under Failed last', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.route('**/api/events?*', route => route.fulfill({ json: emptyPage }))
        await page.goto(serviceLog)

        await expect(left.log.getByRole('heading', { name: 'No requests yet' })).toBeVisible()
        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toContainText('No requests yet.')
    })

    test('nothing failed says so in the log with Only failed and under Failed last', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.route('**/api/events?*', route => isFailedQuery(route.request().url()) ? route.fulfill({ json: emptyPage }) : route.fallback())
        await page.goto(serviceLog)
        await expect(left.rows).toHaveCount(12)

        await left.onlyFailed.click()

        await expect(left.log.getByRole('heading', { name: 'Nothing failed' })).toBeVisible()
        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toContainText('Nothing failed.')
        await left.log.getByRole('button', { name: 'Show all requests' }).click()
        await expect(left.rows).toHaveCount(12)
    })

    test('a filter without a match leaves the path and the request, Clear filter clears the filter only', async ({ page }) => {
        const { left } = useLogs(page)
        await page.goto(withRequest(8, booksPath))
        await expect(left.rows).toHaveCount(6)
        const popover = await left.openAddFilter('Status Code')
        await popover.getByRole('textbox', { name: 'Status Code' }).fill('418')
        await page.keyboard.press('Escape')

        await expect(left.log.getByRole('heading', { name: 'No request matches the filter' })).toBeVisible()
        await expect(left.entryChip).toHaveText('Path: GET /books')
        await expect(left.panel.element).toBeVisible()

        await left.log.getByRole('button', { name: 'Clear filter' }).click()

        await expect(left.chips).toHaveCount(0)
        await expect(left.entryChip).toHaveText('Path: GET /books')
        await expect(left.rows).toHaveCount(6)
        await expect(left.selectedRow.locator(`a[href$="/requests/${id(8)}"]`)).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`/paths/books\\?request=${id(8)}$`))
    })

    test('a request of a path that is gone says so and leads back to the path', async ({ page }) => {
        const { left, sides } = useLogs(page)
        await page.goto(`${booksPath}?request=0000dead-0000-4000-8000-000000000000`)

        await expect(left.panel.element.getByRole('heading', { name: 'HTTP request not found' })).toBeVisible()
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
    for (const field of ['Request Header', 'Response Header', 'Status Code'] as const) {
        test(`the popover of ${field} is neither cut off nor outside of the window`, async ({ page }) => {
            const { left } = useLogs(page)
            await page.setViewportSize(withRoom(760))
            await page.goto(withRequest(8, booksPath))
            await expect(left.rows).toHaveCount(6)

            const popover = await left.openAddFilter(field)

            await expect(popover).toBeVisible()
            const box = await boxOf(popover)
            const side = await boxOf(page.getByRole('region', { name: 'Books API', exact: true }))
            expect(box.x).toBeGreaterThanOrEqual(0)
            expect(box.x + box.width).toBeLessThanOrEqual(page.viewportSize()!.width)
            expect(box.x + box.width).toBeLessThanOrEqual(side.x + side.width + 1)
            const hit = await page.evaluate(({ x, y }) => document.elementFromPoint(x, y)?.closest('[role="dialog"]') !== null, { x: box.x + box.width - 8, y: box.y + box.height - 8 })
            expect(hit).toBe(true)
        })
    }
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
    for (const [name, oldForm, current, chip] of [
        ['of an operation', `${books}/books/get`, '/paths/books/get', 'Path: GET /books'],
        ['of a path', `${books}/books`, '/paths/books', 'Path: GET /books'],
    ]) {
        test(`a link in the old form ${name} with a request shows the log on the left and the request on the right`, async ({ page }) => {
            const { left, sides } = useLogs(page)
            await page.goto(`${oldForm}?request=${id(8)}`)

            await expect(page).toHaveURL(new RegExp(`${current}\\?request=${id(8)}$`))
            await expect(left.entryChip).toHaveText(chip)
            await expect(left.rows).toHaveCount(6)
            await expect(left.selectedRow.locator(`a[href$="/requests/${id(8)}"]`)).toHaveCount(1)
            await expect(left.panel.element).toBeVisible()
            await expect(sides.left.getByRole('tab', { name: 'Requests', exact: true })).toHaveAttribute('aria-selected', 'true')
        })
    }
})
