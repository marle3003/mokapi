import type { Locator, Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { EntryListModel } from '../../models/entry-list'
import { layoutLocators } from '../../models/layout'
import { HttpRequestLogModel } from '../../models/http'
import { pauseClock } from '../../helpers/clock'
import { boxOf, dashboardView, expectNoHorizontalScrolling, patchList } from '../../helpers/log-layout'

// The twelve Books API requests of the mock (e2e/mocks/http.ts), newest first: id(12) is the first
// row. id(11) is a POST with parameters, a body and response headers.
const id = (n: number) => `dd0000${String(n).padStart(2, '0')}-0000-4000-8000-0000000000${String(n).padStart(2, '0')}`

const serviceLog = '/dashboard/http/log/Books%20API'
const allServicesLog = '/dashboard/http/log'
const newTab = { modifiers: ['ControlOrMeta' as const] }

function useRequestLog(page: Page, name?: string) {
    return { ...layoutLocators(page), log: new HttpRequestLogModel(page, name) }
}

// More than one page: 10 rows per page, the Books API log has 12 requests.
async function usePageSize10(page: Page) {
    await page.addInitScript(() => localStorage.setItem('page_size', '10'))
}

test.describe('HTTP request log: routes', () => {
    test('the log of one service opens in a tab named after the service', async ({ page }) => {
        const { tabs, log } = useRequestLog(page)
        await page.goto(serviceLog)

        await expect(tabs).toHaveText(['Books API requests'])
        await expect(log.rows).toHaveCount(12)
        const link = log.cell(log.rows.first(), 'Request').getByRole('link')
        await expect(link).toContainText('/books')
        await expect(link).toHaveAttribute('title', /^http:\/\/127\.0\.0\.1:18080\/books/)
        await expect(log.rows.filter({ hasText: 'Swagger Petstore' })).toHaveCount(0)
    })

    test('the log of all services shows the requests of every service', async ({ page }) => {
        const { tabs, breadcrumb, log } = useRequestLog(page)
        await usePageSize10(page)
        await page.goto(allServicesLog)

        await expect(tabs).toHaveText(['Requests'])
        await expect(log.rows).toHaveCount(10)
        await expect(log.table.locator('a[href$="/requests/9e058601-562a-4063-a3b2-066ba624893a"]')).toBeVisible()

        await test.step('the log of all services shows HTTP and Requests as breadcrumb', async () => {
            await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Requests'])
            await expect(breadcrumb.getByRole('link', { name: 'HTTP' })).toHaveAttribute('href', '/dashboard/http')
            await expect(breadcrumb.getByRole('link', { name: 'Requests' })).toHaveCount(0)
        })
    })

    test('a selected request is not part of a pinned entry', async ({ page }) => {
        const { tabs, sidebar, log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(11)}`))

        const star = tabs.first().getByRole('button', { name: 'Pin Books API requests' })
        await star.click()

        const pinned = sidebar.getByRole('list', { name: 'Pinned' })
        const link = pinned.getByRole('link', { name: 'Books API requests' })
        await expect(link).toHaveAttribute('href', /\/dashboard\/http\/log\/Books%20API$/)

        await test.step('a log can be pinned', async () => {
            await expect(star).toHaveAttribute('aria-pressed', 'true')
            await expect(pinned.getByRole('listitem')).toHaveText(['Books API requests'])
        })
    })
})

test.describe('HTTP request log: Requests sub tab', () => {
    test('shows the log of the service and a link to open it as a tab', async ({ page }) => {
        const { tabs, breadcrumb, log } = useRequestLog(page)
        await page.goto('/dashboard/http/services/Books%20API')
        await expect(page.getByRole('region', { name: 'Service header' }).getByTestId('service-name')).toHaveText('Books API')

        await test.step('Paths does not show the log', async () => {
            await expect(page.getByRole('tab', { name: 'Paths' })).toHaveAttribute('class', /active/)
            await expect(new EntryListModel(page).region).toBeVisible()
            await expect(log.log).toHaveCount(0)
        })

        await page.getByRole('tab', { name: 'Requests', exact: true }).click()

        await expect(page).toHaveURL(/#tab-requests$/)
        await expect(log.rows).toHaveCount(12)
        const link = page.getByRole('link', { name: 'Open as tab' })
        await expect(link).toHaveAttribute('href', /\/dashboard\/http\/log\/Books%20API$/)

        await test.step('Open as tab replaces the tab with a plain click', async () => {
            await link.click()

            await expect(tabs).toHaveText(['Books API requests'])
            await expect(page).toHaveURL(/\/dashboard\/http\/log\/Books%20API$/)
        })

        await test.step('the log tab opened with Open as tab shows HTTP, the service and Requests as breadcrumb', async () => {
            await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Books API', 'Requests'])
            await expect(breadcrumb.getByRole('link', { name: 'Books API' })).toHaveAttribute('href', /\/dashboard\/http\/services\/Books%20API$/)
            await expect(breadcrumb.getByRole('link', { name: 'HTTP' })).toHaveAttribute('href', '/dashboard/http')
        })
    })
})

test.describe('HTTP request log: paging', () => {
    test('the next page shows the remaining requests', async ({ page }) => {
        const { log } = useRequestLog(page)
        await usePageSize10(page)
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(10)

        await test.step('shows how many of all requests are on the page', async () => {
            await expect(log.log.getByText('Showing 10 of 12 requests')).toBeVisible()
        })

        await log.log.getByLabel('Next').click()

        await expect(log.rows).toHaveCount(2)
        await expect(log.log.getByText('Showing 2 of 12 requests')).toBeVisible()
    })
})

test.describe('HTTP request log: the HTTP page', () => {
    test('HTTP page shows the log with the detail panel', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto('/dashboard/http')
        await expect(log.rows.first()).toBeVisible()

        await log.cell(log.rows.first(), 'Time').click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(/request=/)
        // beside the log of the page
        await expect(log.selectedRow).toHaveCount(1)
    })
})

// Serves one request with another URL and other traits than the mock has. It is one route, because two
// routes that fetch the same URL don't combine.
async function patchRequest(page: Page, requestId: string, patch: { url?: string, traits?: Record<string, string> }) {
    await page.route(`**/api/events/${requestId}`, async route => {
        const event = await (await route.fetch()).json()
        if (patch.url) {
            event.data.request.url = patch.url
        }
        event.traits = { ...event.traits, ...patch.traits }
        await route.fulfill({ json: event })
    })
}

// True if the first line of the text after the badge starts on the badge's line.
async function textStartsOnBadgeLine(container: Locator) {
    return container.evaluate(el => {
        const badge = el.querySelector('.badge')!
        const range = document.createRange()
        range.setStartAfter(badge)
        range.setEndAfter(el.lastChild!)
        // without the space between badge and text, which stays on the line of the badge
        const first = [...range.getClientRects()].find(rect => rect.width > 10)!
        return first.top < badge.getBoundingClientRect().bottom
    })
}

const longUrl = 'http://127.0.0.1:18080/books/' + 'verylongsegment'.repeat(12)

test.describe('HTTP request log: detail panel', () => {
    test('a click on a row opens the panel with the summary and highlights the row', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await expect(log.panel.element).toHaveCount(0)

        const row = log.row(id(11))
        await log.cell(row, 'Time').click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.selectedRow.locator(`a[href$="/requests/${id(11)}"]`)).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`/dashboard/http/log/Books%20API\\?request=${id(11)}`))
        await expect(log.panel.element).toContainText('POST')
        await expect(log.panel.element).toContainText('http://127.0.0.1:18080/books')
        await expect(log.panel.element).toContainText('201')
        await expect(log.panel.element).toContainText(await log.cell(row, 'Duration').innerText())
        await expect(log.panel.element).toContainText(await log.cell(row, 'Time').innerText())
    })

    for (const theme of ['light', 'dark']) {
        test(`a selected row stands out from the view in the ${theme} theme`, async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.addInitScript((t) => localStorage.setItem('theme', t), theme)
            await page.goto(serviceLog)
            await expect(page.locator('html')).toHaveAttribute('data-theme', theme)

            await log.cell(log.row(id(11)), 'Time').click()

            const background = (el: Element) => getComputedStyle(el).backgroundColor
            const view = await dashboardView(page).evaluate(background)
            const selected = await log.selectedRow.locator('td').first().evaluate(background)
            expect(selected).not.toBe(view)
        })
    }

    test('the operation and the API stand side by side when both fit in one line', async ({ page }) => {
        const { log } = useRequestLog(page)
        // the next request has a path template that is too long for one line
        const path = '/books/{bookId}/chapters/{chapterId}/sections/{sectionId}/paragraphs/{paragraphId}/annotations/{annotationId}/revisions/{revisionId}'
        await patchRequest(page, id(10), { traits: { path } })
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        const operation = await boxOf(log.panel.element.getByRole('link', { name: 'POST /books' }))
        const api = await boxOf(log.panel.element.getByRole('link', { name: 'Books API', exact: true }))
        expect(api.x).toBeGreaterThan(operation.x + operation.width)
        expect(Math.abs(api.y + api.height / 2 - (operation.y + operation.height / 2))).toBeLessThanOrEqual(3)

        await test.step('a long path template stays inside the panel and the API moves below it', async () => {
            await log.cell(log.row(id(10)), 'Time').click()

            const operation = log.panel.element.getByRole('link', { name: `GET ${path}` })
            const api = log.panel.element.getByRole('link', { name: 'Books API', exact: true })
            await expect(operation).toBeVisible()
            const panelBox = (await log.panel.element.boundingBox())!
            const operationBox = (await operation.boundingBox())!
            const apiBox = (await api.boundingBox())!
            expect(operationBox.x).toBeGreaterThanOrEqual(panelBox.x)
            expect(operationBox.x + operationBox.width).toBeLessThanOrEqual(panelBox.x + panelBox.width)
            expect(operationBox.height).toBeGreaterThan(apiBox.height * 1.5)
            expect(apiBox.y).toBeGreaterThanOrEqual(operationBox.y + operationBox.height)
        })

        await test.step('below a long path template the API keeps a gap to the operation link', async () => {
            const operation = await boxOf(log.panel.element.getByRole('link', { name: `GET ${path}` }))
            const label = await boxOf(log.panel.element.getByText('API', { exact: true }))
            expect(label.y - (operation.y + operation.height)).toBeGreaterThanOrEqual(6)
        })
    })

    test('a long URL starts on the line of the method badge', async ({ page }) => {
        const { log } = useRequestLog(page)
        const path = '/books/' + 'verylongsegment'.repeat(12)
        await patchRequest(page, id(11), { url: longUrl, traits: { path } })
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        const url = log.panel.element.getByRole('heading', { level: 3 })
        await expect(url).toContainText(longUrl)
        expect(await textStartsOnBadgeLine(url)).toBe(true)

        await test.step('a long path template starts on the line of the method badge', async () => {
            const operation = log.panel.element.getByRole('link', { name: `POST ${path}` })
            await expect(operation).toBeVisible()
            expect(await textStartsOnBadgeLine(operation)).toBe(true)
        })

        await test.step('in the full view a long URL starts on the line of the method badge', async () => {
            await log.panel.fullDetails.click()

            const fullUrl = page.locator('.header p:not(.label)')
            await expect(fullUrl).toContainText(longUrl)
            expect(await textStartsOnBadgeLine(fullUrl)).toBe(true)
        })
    })

    test('a click on the URL of a row selects it instead of leaving the log', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        await log.cell(log.row(id(10)), 'Request').getByRole('link').click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`/dashboard/http/log/Books%20API\\?request=${id(10)}`))

        await test.step('the close button closes the panel', async () => {
            await log.panel.closeButton.click()

            await expect(log.panel.element).toHaveCount(0)
            await expect(page).toHaveURL(new RegExp(`${serviceLog}$`))
        })
    })

    test('Ctrl/Cmd+click on a row opens the full request in a new tab', async ({ page }) => {
        const { tabs, activeTab, log } = useRequestLog(page)
        await page.goto(serviceLog)

        await log.cell(log.row(id(11)), 'Time').click(newTab)

        await expect(tabs).toHaveText(['Books API requests', 'HTTP Request'])
        await expect(activeTab).toHaveText('HTTP Request')
        await expect(page).toHaveURL(new RegExp(`/dashboard/http/requests/${id(11)}$`))
        await expect(page.getByRole('heading', { name: 'Request', exact: true })).toBeVisible()
    })

    test('a middle click on a row opens the full request in a new tab', async ({ page }) => {
        const { tabs, activeTab, log } = useRequestLog(page)
        await page.goto(serviceLog)

        await log.cell(log.row(id(11)), 'Time').click({ button: 'middle' })

        await expect(tabs).toHaveText(['Books API requests', 'HTTP Request'])
        await expect(activeTab).toHaveText('HTTP Request')
        await expect(page).toHaveURL(new RegExp(`/dashboard/http/requests/${id(11)}$`))
    })

    test('Full details replaces the log tab with a plain click', async ({ page }) => {
        const { tabs, log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        await log.panel.fullDetails.click()

        await expect(tabs).toHaveText(['HTTP Request'])
        await expect(page).toHaveURL(new RegExp(`/dashboard/http/requests/${id(11)}$`))
    })

    test('ArrowDown and ArrowUp select the next and the previous row', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        // the focus is on the link of the row and Enter opens it, as it does for a keyboard user
        await log.cell(log.row(id(11)), 'Request').getByRole('link').focus()
        await page.keyboard.press('Enter')
        await expect(page).toHaveURL(new RegExp(`request=${id(11)}`))
        await expect(log.panel.element).toBeVisible()

        await page.keyboard.press('ArrowDown')
        await expect(page).toHaveURL(new RegExp(`request=${id(10)}`))
        await expect(log.selectedRow.locator(`a[href$="/requests/${id(10)}"]`)).toHaveCount(1)

        await page.keyboard.press('ArrowUp')
        await page.keyboard.press('ArrowUp')
        await expect(page).toHaveURL(new RegExp(`request=${id(12)}`))

        await test.step('ArrowUp stops at the first row', async () => {
            await page.keyboard.press('ArrowUp')

            await expect(page).toHaveURL(new RegExp(`request=${id(12)}`))
            await expect(log.panel.element).toBeVisible()
        })

        await test.step('Escape closes the panel and removes the selection', async () => {
            await page.keyboard.press('Escape')

            await expect(log.panel.element).toHaveCount(0)
            await expect(log.selectedRow).toHaveCount(0)
            await expect(page).toHaveURL(new RegExp(`${serviceLog}$`))
        })
    })

    test('the selection survives a reload', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(11)}`))

        await page.reload()

        await expect(log.panel.element).toBeVisible()
        await expect(log.panel.element).toContainText('http://127.0.0.1:18080/books')
        await expect(log.selectedRow.locator(`a[href$="/requests/${id(11)}"]`)).toHaveCount(1)
        await expect(log.panel.content).toContainText('Pragmatic')
    })

    test('selections do not add browser history entries', async ({ page }) => {
        const { tabs, log } = useRequestLog(page)
        await page.goto('/dashboard/configs')
        // the tab is saved once the dashboard has started
        await expect(tabs).toHaveText(['Configs'])
        await page.goto(serviceLog)
        await expect(tabs).toHaveText(['Configs', 'Books API requests'])
        await log.cell(log.row(id(12)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(12)}`))
        await log.cell(log.row(id(10)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(10)}`))
        await page.keyboard.press('ArrowDown')
        await expect(page).toHaveURL(new RegExp(`request=${id(9)}`))

        await test.step('selecting rows keeps one tab for the log', async () => {
            await expect(tabs).toHaveText(['Configs', 'Books API requests'])
        })

        await page.goBack()

        await expect(page).toHaveURL(/\/dashboard\/configs/)
    })

    test('a request that is gone shows the not found state in the panel', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(`${serviceLog}?request=00000000-0000-4000-8000-000000000000`)

        await expect(log.panel.element.getByRole('heading', { name: 'HTTP request not found' })).toBeVisible()
        await expect(log.panel.element).toContainText('Mokapi keeps only the latest events and loses them when it restarts.')
        await expect(log.panel.element.getByRole('link', { name: 'Event store size' }))
            .toHaveAttribute('href', '/docs/configuration/static/cli-flags#event-store-default-size')
        await expect(log.panel.fullDetails).toHaveCount(0)
        await expect(log.rows).toHaveCount(12)

        await test.step('Full details is shown again when an existing request is selected', async () => {
            await log.cell(log.row(id(11)), 'Time').click()

            await expect(log.panel.fullDetails).toBeVisible()
        })
    })

    test('the close button and Escape close the panel of a request that is gone', async ({ page }) => {
        const { log } = useRequestLog(page)
        const gone = `${serviceLog}?request=00000000-0000-4000-8000-000000000000`
        await page.goto(gone)
        await expect(log.panel.element).toBeVisible()

        await log.panel.closeButton.click()

        await expect(log.panel.element).toHaveCount(0)

        await page.goto(gone)
        await expect(log.panel.element).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(log.panel.element).toHaveCount(0)
    })
    test('is shown beside the table in a wide window', async ({ page }) => {
        const { log } = useRequestLog(page)
        // the list and the panel have 860 px, the least that the panel doesn't cover the view with
        await page.setViewportSize({ width: 1260, height: 900 })
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()
        await expect(log.panel.element).toBeVisible()

        const table = await log.table.boundingBox()
        const panel = await log.panel.element.boundingBox()

        expect(panel!.x).toBeGreaterThanOrEqual(table!.x + table!.width - 1)
        expect(panel!.y).toBeLessThan(table!.y + table!.height)

        await test.step('beside the log there is no Requests button', async () => {
            await expect(log.panel.closeButton).toBeVisible()
            await expect(log.panel.element.getByRole('button', { name: 'Requests' })).toBeHidden()
            await expect(log.table).toBeVisible()
        })
    })
})

// id(7) is the request of the Books API that was rejected for its body
test.describe('HTTP request log: validation errors', () => {
    test('a failed request opens on Errors and a picked tab stays for the next entry', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        await log.cell(log.row(id(7)), 'Time').click()

        await expect(log.panel.element.locator('.problem-why')).toContainText('2 validation errors in the request body')
        await expect(log.panel.tabs.filter({ hasText: 'Errors' })).toHaveText(/^\s*Errors\s*2\s*$/)
        await expect(log.panel.element.getByRole('tab', { name: 'Errors' })).toHaveAttribute('aria-selected', 'true')
        const table = log.panel.content.getByRole('table', { name: 'Validation errors, Request body' })
        // a header row and a row per violation
        await expect(table.getByRole('row')).toHaveCount(3)

        await log.panel.tab('Headers').click()
        await log.cell(log.row(id(11)), 'Time').click()

        await expect(log.panel.tab('Headers')).toHaveAttribute('aria-selected', 'true')
        await log.cell(log.row(id(7)), 'Time').click()
        await expect(log.panel.tab('Headers')).toHaveAttribute('aria-selected', 'true')
    })

    test('in a narrow panel the keyword is below the message and nothing scrolls sideways', async ({ page }) => {
        const { log } = useRequestLog(page)
        const longName = 'verylongsegment'.repeat(20)
        await page.route(`**/api/events/${id(7)}`, async route => {
            const event = await (await route.fetch()).json()
            event.data.validationErrors[0] = { location: 'request.body', path: `/${longName}`, keyword: 'type', message: `unknown value ${longName}` }
            await route.fulfill({ json: event })
        })
        await page.setViewportSize({ width: 420, height: 800 })
        await page.goto(`${serviceLog}?request=${id(7)}`)

        const table = log.panel.content.getByRole('table', { name: 'Validation errors, Request body' })
        await expect(table.getByRole('columnheader', { name: 'Keyword' })).toBeHidden()
        const row = table.getByRole('row').nth(1)
        const keyword = row.locator('.keyword-below')
        await expect(keyword).toHaveText('type')
        await expect(keyword).toBeVisible()
        // in the column of the message, on a line after it
        const cell = await boxOf(row.getByRole('cell').nth(1))
        const below = await boxOf(keyword)
        expect(below.x).toBeCloseTo(cell.x, 0)
        expect(below.y).toBeGreaterThanOrEqual(cell.y + below.height)
        await expectNoHorizontalScrolling(page)
        expect(await log.panel.content.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
    })
})

test.describe('HTTP request log: filter chips', () => {
    test('a filter added through Add filter becomes a chip and filters the log', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(serviceLog)

        await test.step('shows no chip without a filter', async () => {
            await expect(log.rows).toHaveCount(12)
            await expect(log.chips).toHaveCount(0)
            await expect(log.addFilter).toBeVisible()
        })

        const popover = await log.openAddFilter('Status Code')

        await test.step('a filter popover opens below its chips', async () => {
            const add = await boxOf(log.addFilter)
            const box = await boxOf(popover)
            expect(box.y).toBeGreaterThanOrEqual(add.y + add.height - 1)
            expect(box.y).toBeLessThanOrEqual(add.y + add.height + 40)
        })

        await popover.getByRole('textbox', { name: 'Status Code' }).fill('404')
        await page.keyboard.press('Escape')

        await expect(popover).toHaveCount(0)
        await expect(log.chips).toHaveText(['Status: 404'])
        await expect(log.rows).toHaveCount(2)
        await expect(log.row(id(8))).toHaveCount(1)
        await expect(log.row(id(2))).toHaveCount(1)

        await test.step('filters survive a reload', async () => {
            await page.reload()

            await expect(log.chips).toHaveText(['Status: 404'])
            await expect(log.rows).toHaveCount(2)
            await expect(log.row(id(8))).toHaveCount(1)
        })

        await test.step('a click on a chip edits the filter', async () => {
            await log.chip('Status: 404').edit.click()
            await page.getByRole('dialog', { name: 'Status Code', exact: true }).getByRole('textbox', { name: 'Status Code' }).fill('5xx')
            await page.keyboard.press('Escape')

            await expect(log.chips).toHaveText(['Status: 5xx'])
            // both filters match two rows, so the rows tell which one is applied
            await expect(log.row(id(7))).toHaveCount(1)
            await expect(log.row(id(5))).toHaveCount(1)
            await expect(log.rows).toHaveCount(2)
        })

        await test.step('the x on a chip removes the filter', async () => {
            await log.chip('Status: 5xx').remove.click()

            await expect(log.chips).toHaveCount(0)
            await expect(log.rows).toHaveCount(12)
        })
    })
})

// The newest request of the Books API, served on top of the log once `arrive()` was called.
const arrivingRequest = {
    id: id(13),
    traits: { namespace: 'http', name: 'Books API', path: '/books', method: 'GET' },
    time: '2023-02-14T10:13:00.000000+01:00',
    data: {
        request: { method: 'GET', url: 'http://127.0.0.1:18080/books' },
        response: { statusCode: 200, headers: { 'Content-Type': 'application/json' }, size: 64 },
        duration: 14,
        clientIP: '10.0.0.5'
    }
}

async function serveArrivingRequest(page: Page) {
    let arrived = false
    let loads = 0
    await page.route('**/api/events?*', async route => {
        loads++
        const response = await route.fetch()
        if (!arrived) {
            return route.fulfill({ response })
        }
        const body = await response.json()
        return route.fulfill({ response, json: { ...body, items: [arrivingRequest, ...body.items], total: body.total + 1 } })
    })
    return {
        arrive: () => { arrived = true },
        loads: () => loads,
    }
}

test.describe('HTTP request log: Pause', () => {
    // The log reloads every second (?refresh=1). The clock stays paused after the page has loaded,
    // so only runFor() lets a reload happen.
    async function openRefreshingLog(page: Page) {
        const { log } = useRequestLog(page)
        const events = await serveArrivingRequest(page)
        await page.clock.install()
        await page.goto(`${serviceLog}?refresh=1`)
        await expect(log.rows).toHaveCount(12)
        await pauseClock(page)
        return { log, events }
    }
    test('a new request appears on top and the selection stays on the same request', async ({ page }) => {
        const { log } = useRequestLog(page)
        const events = await serveArrivingRequest(page)
        await page.setViewportSize({ width: 1400, height: 420 })
        await page.clock.install()
        await page.goto(`${serviceLog}?refresh=1`)
        await expect(log.rows).toHaveCount(12)
        await log.row(id(5)).click()
        await log.panel.tab('Headers').click()
        // only now: Vue ignores a click on an element rendered while the clock is frozen
        await pauseClock(page)
        await dashboardView(page).evaluate(el => { el.scrollTop = 150 })
        const before = (await boxOf(log.row(id(5)))).y

        events.arrive()
        await page.clock.runFor(1000)

        await expect(log.rows).toHaveCount(13)
        await expect(log.rows.first().locator(`a[href$="/requests/${id(13)}"]`)).toHaveCount(1)
        await expect(log.selectedRow.locator(`a[href$="/requests/${id(5)}"]`)).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`request=${id(5)}`))
        await expect(log.panel.tab('Headers')).toHaveAttribute('aria-selected', 'true')
        expect(Math.abs((await boxOf(log.row(id(5)))).y - before)).toBeLessThanOrEqual(2)
    })

    test('Pause stops reloading and shows Paused', async ({ page }) => {
        const { log, events } = await openRefreshingLog(page)
        await expect(log.paused).toHaveCount(0)

        await test.step('the Pause button is on the right, as in the other logs', async () => {
            const card = await log.log.boundingBox()
            const pause = await log.pause.boundingBox()
            expect(pause!.x).toBeGreaterThan(card!.x + card!.width / 2)
        })

        await log.cell(log.row(id(11)), 'Time').click()
        await log.pause.click()

        await expect(log.paused).toBeVisible()
        await expect(log.resume).toBeVisible()
        await expect(log.pause).toHaveCount(0)
        const before = events.loads()
        events.arrive()
        await page.clock.runFor(3000)
        expect(events.loads()).toBe(before)
        await expect(log.rows).toHaveCount(12)

        await test.step('Resume loads at once and keeps the selection', async () => {
            await log.resume.click()

            await expect(log.rows).toHaveCount(13)
            await expect(log.paused).toHaveCount(0)
            await expect(log.pause).toBeVisible()
            await expect(log.selectedRow.locator(`a[href$="/requests/${id(11)}"]`)).toHaveCount(1)
        })
    })
})


// whether the element has room for its first characters and an ellipsis
async function showsCharacters(locator: Locator, count: number) {
    return locator.evaluate((el, count) => {
        const range = document.createRange()
        range.setStart(el.firstChild!, 0)
        range.setEnd(el.firstChild!, Math.min(count, el.textContent!.length))
        const style = getComputedStyle(el)
        const room = el.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight)
        return el.scrollWidth <= el.clientWidth || room >= range.getBoundingClientRect().width + 0.7 * parseFloat(style.fontSize)
    }, count)
}

const isFocused = (locator: Locator) => expect(locator).toBeFocused()

test.describe('HTTP request log: layout', () => {
    const longRowUrl = 'http://127.0.0.1:18080/books/' + 'verylongsegment'.repeat(20) + '?sort=title'

    test('a successful request with a long URL has one line, also with the panel open', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 1400, height: 900 })
        await patchList(page, items => {
            const event = items.find(e => e.id === id(12))
            if (event) {
                (event.data as HttpEventData).request.url = longRowUrl
            }
        })
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)
        const height = async (n: number) => (await boxOf(log.row(id(n)))).height
        expect(Math.abs(await height(12) - await height(10))).toBeLessThanOrEqual(1)
        await expectNoHorizontalScrolling(page)

        await log.row(id(10)).click()
        await expect(log.panel.element).toBeVisible()

        expect(Math.abs(await height(12) - await height(9))).toBeLessThanOrEqual(1)
        await expect(log.table.getByRole('columnheader', { name: 'Duration' })).toBeHidden()
        await expect(log.row(id(10)).getByText('OK', { exact: true })).toBeHidden()
        await expectNoHorizontalScrolling(page)
        const table = await boxOf(log.table)
        const panel = await boxOf(log.panel.element)
        expect(table.x + table.width).toBeLessThanOrEqual(panel.x)
    })

    test('where the panel covers the view, Requests leads back', async ({ page }) => {
        const { log, sidebar } = useRequestLog(page)
        // the list and the panel have 859 px, one less than the panel needs to stay beside the list
        await page.setViewportSize({ width: 1259, height: 420 })
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)
        await expect(sidebar).toBeVisible()
        const row = log.row(id(2))
        await row.scrollIntoViewIfNeeded()
        const scrolled = await dashboardView(page).evaluate(el => el.scrollTop)
        expect(scrolled).toBeGreaterThan(0)

        await log.cell(row, 'Time').click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.table).toBeHidden()
        await expect(log.onlyFailed).toBeHidden()
        // the whole view is covered, also what is above and below the log
        await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toBeHidden()
        await expect(log.panel.closeButton).toBeHidden()
        expect((await boxOf(log.panel.element)).width).toBeGreaterThan(600)
        expect(await dashboardView(page).evaluate(el => el.scrollTop)).toBe(0)
        const requests = log.panel.element.getByRole('button', { name: 'Requests' })
        await expect(requests).toBeVisible()

        await requests.click()

        await expect(log.panel.element).toHaveCount(0)
        await expect(log.table).toBeVisible()
        await expect.poll(() => dashboardView(page).evaluate(el => el.scrollTop)).toBe(scrolled)
        await isFocused(row.getByRole('link'))
    })

    test('Escape leads back to the row too, also after stepping to another request', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 1024, height: 420 })
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)
        const row = log.row(id(3))
        await row.scrollIntoViewIfNeeded()
        const scrolled = await dashboardView(page).evaluate(el => el.scrollTop)
        await log.cell(row, 'Time').click()
        await expect(log.table).toBeHidden()

        await log.panel.element.getByRole('button', { name: 'Older' }).click()
        await expect(page).toHaveURL(new RegExp(`request=${id(2)}`))
        await page.keyboard.press('Escape')

        await expect.poll(() => dashboardView(page).evaluate(el => el.scrollTop)).toBe(scrolled)
        await isFocused(log.row(id(2)).getByRole('link'))
    })

    test('the panel is docked at the right edge at full height with its own scroll, and takes no room while closed', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 1400, height: 500 })
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)
        const closed = await boxOf(log.table)

        await log.row(id(11)).click()

        const panel = await boxOf(log.panel.element)
        const view = await boxOf(dashboardView(page))
        expect(panel.x + panel.width).toBeCloseTo(1400, 0)
        expect(panel.y).toBeCloseTo(view.y, 0)
        expect(panel.height).toBeCloseTo(view.height, 0)
        expect((await boxOf(log.table)).width).toBeLessThan(closed.width - 400)
        // the panel overflows once its event is loaded
        await expect.poll(() => log.panel.element.evaluate(el => el.scrollHeight > el.clientHeight)).toBe(true)
        await log.panel.element.evaluate(el => { el.scrollTop = 100 })
        expect(await dashboardView(page).evaluate(el => el.scrollTop)).toBe(0)

        await log.panel.closeButton.click()

        await expect(log.panel.element).toHaveCount(0)
        expect((await boxOf(log.table)).width).toBeCloseTo(closed.width, 0)
    })

    test('a narrow log has no API and duration, the status only its code', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 600, height: 800 })
        await page.goto(allServicesLog)
        await expect(log.rows.first()).toBeVisible()

        await expect(log.table.getByRole('columnheader', { name: 'API' })).toBeHidden()
        await expect(log.table.getByRole('columnheader', { name: 'Duration' })).toBeHidden()
        await expect(log.table.getByRole('columnheader', { name: 'Time' })).toBeVisible()
        await expect(log.rows.first().locator('.request-status-text')).toBeHidden()
        await expectNoHorizontalScrolling(page)

        await test.step('on a phone the time is below the path', async () => {
            await page.setViewportSize({ width: 400, height: 800 })

            await expect(log.table.getByRole('columnheader', { name: 'Time' })).toBeHidden()
            const link = log.rows.first().getByRole('link')
            const time = log.rows.first().locator('.log-time-below')
            await expect(time).toBeVisible()
            expect((await boxOf(time)).y).toBeGreaterThanOrEqual((await boxOf(link)).y + (await boxOf(link)).height - 1)
            await expectNoHorizontalScrolling(page)
        })
    })

    // Rows of successful requests have one line at every width: the path is cut first, but keeps a
    // readable minimum, then the labels are cut. The labels stay directly after the path.
    async function expectOneLine(page: Page, row: Locator, width: number, isLongPath: boolean) {
        const log = useRequestLog(page).log
        const path = row.locator('.request-path')
        const badge = await boxOf(row.locator('.badge'))
        const middle = badge.y + badge.height / 2
        const pathBox = await boxOf(path)
        if (isLongPath) {
            // cut off, but still readable
            expect(await path.evaluate(el => el.scrollWidth > el.clientWidth)).toBe(true)
            // a phone leaves less, the labels come first there
            expect(pathBox.width).toBeGreaterThanOrEqual(width < 420 ? 50 : 80)
        } else {
            expect(await path.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
        }

        const cell = await boxOf(log.cell(row, 'Request'))
        const flags = await row.locator('.request-flag').all()
        expect(flags).toHaveLength(2)
        let end = pathBox.x + pathBox.width
        for (const flag of flags) {
            const box = await boxOf(flag)
            expect(Math.abs(box.y + box.height / 2 - middle)).toBeLessThanOrEqual(3)
            expect(box.x - end).toBeLessThanOrEqual(10)
            expect(box.x + box.width).toBeLessThanOrEqual(cell.x + cell.width + 1)
            // cut or not, a label stays recognizable
            expect(await showsCharacters(flag, 4)).toBe(true)
            end = box.x + box.width
        }
        await expectNoHorizontalScrolling(page)
    }

    test('a row with labels has one line with a short and a long path, at 1400, 1024 and 400 px', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 1400, height: 800 })
        // the first row has the short path, the second one the long path
        await patchList(page, items => {
            // the request that counts the failed ones has one item only
            for (const [event, url] of [[items[0], 'http://127.0.0.1:18080/pet'], [items[1], longRowUrl]] as const) {
                if (event) {
                    const data = event.data as HttpEventData
                    data.request.url = url
                    data.deprecated = true
                    data.override = { statusCode: 200 }
                }
            }
        })
        await page.goto(allServicesLog)
        await expect(log.rows.nth(1)).toBeVisible()

        for (const width of [1400, 1024, 400]) {
            await test.step(`at ${width} px`, async () => {
                await page.setViewportSize({ width, height: 800 })

                await expectOneLine(page, log.rows.first(), width, false)
                await expectOneLine(page, log.rows.nth(1), width, true)
            })
        }
    })

    test('at 700 px the log of one API shows the code of a status and all labels', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 700, height: 800 })
        await patchList(page, items => {
            const data = items[0]!.data as HttpEventData
            data.request.url = longRowUrl
            data.response.statusCode = 500
            data.deprecated = true
            data.override = { statusCode: 500 }
        })
        await page.goto(serviceLog)
        await expect(log.rows.first()).toBeVisible()

        const cell = await boxOf(log.cell(log.rows.first(), 'Request'))
        for (const flag of await log.rows.first().locator('.request-flag').all()) {
            const box = await boxOf(flag)
            expect(box.x + box.width).toBeLessThanOrEqual(cell.x + cell.width + 1)
            expect(await showsCharacters(flag, 4)).toBe(true)
        }
        await expect(log.rows.first().locator('.request-status-text')).toBeHidden()
        await expect(log.cell(log.rows.first(), 'Status')).toHaveAttribute('title', '500 Internal Server Error')
        await expect(log.table.getByRole('columnheader', { name: 'Duration' })).toBeVisible()
        await expectNoHorizontalScrolling(page)
    })

    test('on a phone the buttons of a body stay side by side in the panel', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 400, height: 800 })
        await page.goto(`${serviceLog}?request=${id(11)}`)

        const copy = await boxOf(log.panel.content.getByRole('button', { name: 'Copy raw content' }))
        const download = await boxOf(log.panel.content.getByRole('button', { name: 'Download raw content' }))
        expect(download.y).toBe(copy.y)
        // their frame stays as high as they are, also beside facts of two lines
        const frame = await boxOf(log.panel.content.getByRole('button', { name: 'Copy raw content' }).locator('..'))
        expect(frame.height).toBeLessThanOrEqual(copy.height + 5)
        // the facts beside them wrap instead of running into them
        const size = await boxOf(log.panel.content.getByLabel('Size of Code'))
        expect(size.x + size.width <= copy.x - 6 || size.y >= copy.y + copy.height).toBe(true)
    })

    test('the parameter dialog of a panel beside the log and covering it opens in the middle of the window', async ({ page }) => {
        const { log } = useRequestLog(page)
        for (const [size, width] of [['beside the log', 1400], ['covering the log', 900]] as const) {
            await test.step(`the panel ${size}`, async () => {
                await page.setViewportSize({ width, height: 800 })
                await page.goto(serviceLog)
                await log.row(id(11)).click()
                await log.panel.tab('Request').click()

                await log.panel.content.getByRole('cell', { name: 'dryRun' }).click()

                const dialog = page.locator('.modal.show .modal-content')
                await expect(dialog).toBeVisible()
                await expect.poll(async () => {
                    const box = await boxOf(dialog)
                    return Math.round(Math.abs(box.x + box.width / 2 - width / 2))
                }).toBeLessThanOrEqual(10)
                // fails if the backdrop lies above the dialog
                await dialog.getByRole('button').first().click({ timeout: 5000 })
                await expect(dialog).toBeHidden()
            })
        }
    })
})
