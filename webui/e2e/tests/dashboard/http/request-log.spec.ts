import type { Locator, Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { HttpRequestLogModel } from '../../models/http'
import { pauseClock } from '../../helpers/clock'

test.use({ layout: 'new' })

// The twelve Books API requests of the mock (e2e/mocks/http.ts), newest first: id(12) is the first
// row. id(11) is a POST with parameters, a body and response headers.
const id = (n: number) => `dd0000${String(n).padStart(2, '0')}-0000-4000-8000-0000000000${String(n).padStart(2, '0')}`

const serviceLog = '/dashboard/http/log/Books%20API'
const allServicesLog = '/dashboard/http/log'
const newTab = { modifiers: ['ControlOrMeta' as const] }

function useRequestLog(page: Page) {
    return { ...layoutLocators(page), log: new HttpRequestLogModel(page) }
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
        const { tabs, log } = useRequestLog(page)
        await usePageSize10(page)
        await page.goto(allServicesLog)

        await expect(tabs).toHaveText(['Requests'])
        await expect(log.rows).toHaveCount(10)
        await expect(log.table.locator('a[href$="/requests/9e058601-562a-4063-a3b2-066ba624893a"]')).toBeVisible()
    })

    test('a log can be pinned', async ({ page }) => {
        const { tabs, sidebar } = useRequestLog(page)
        await page.goto(serviceLog)

        const star = tabs.first().getByRole('button', { name: 'Pin Books API requests' })
        await star.click()

        await expect(star).toHaveAttribute('aria-pressed', 'true')
        const pinned = sidebar.getByRole('list', { name: 'Pinned' })
        await expect(pinned.getByRole('listitem')).toHaveText(['Books API requests'])
        await expect(pinned.getByRole('link', { name: 'Books API requests' })).toHaveAttribute('href', /\/dashboard\/http\/log\/Books%20API$/)
    })

    test('the log of all services can be pinned', async ({ page }) => {
        const { tabs, sidebar } = useRequestLog(page)
        await page.goto(allServicesLog)

        await tabs.first().getByRole('button', { name: 'Pin Requests' }).click()

        await expect(sidebar.getByRole('list', { name: 'Pinned' }).getByRole('listitem')).toHaveText(['Requests'])
    })

    test('a selected request is not part of a pinned entry', async ({ page }) => {
        const { tabs, sidebar, log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(11)}`))

        await tabs.first().getByRole('button', { name: 'Pin Books API requests' }).click()

        const link = sidebar.getByRole('list', { name: 'Pinned' }).getByRole('link', { name: 'Books API requests' })
        await expect(link).toHaveAttribute('href', /\/dashboard\/http\/log\/Books%20API$/)
    })

    test('a log of a service can be opened as an additional tab', async ({ page }) => {
        const { tabs, activeTab, log } = useRequestLog(page)
        await page.goto('/dashboard/http/services/Books%20API#tab-requests')
        await expect(log.rows).toHaveCount(12)

        await page.getByRole('link', { name: 'Open as tab' }).click(newTab)

        await expect(tabs).toHaveText(['Books API', 'Books API requests'])
        await expect(activeTab).toHaveText('Books API requests')
        await expect(page).toHaveURL(/\/dashboard\/http\/log\/Books%20API$/)
    })
})

test.describe('HTTP request log: breadcrumb', () => {
    test('the log of all services shows HTTP and Requests as breadcrumb', async ({ page }) => {
        const { breadcrumb } = useRequestLog(page)
        await page.goto(allServicesLog)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Requests'])
        await expect(breadcrumb.getByRole('link', { name: 'HTTP' })).toHaveAttribute('href', '/dashboard/http')
        await expect(breadcrumb.getByRole('link', { name: 'Requests' })).toHaveCount(0)
    })
})

test.describe('HTTP request log: tabs and selection', () => {
    test('selecting rows keeps one tab for the log', async ({ page }) => {
        const { tabs, log } = useRequestLog(page)
        await page.goto(serviceLog)

        await log.cell(log.row(id(12)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(12)}`))
        await log.cell(log.row(id(10)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(10)}`))

        await expect(tabs).toHaveText(['Books API requests'])
    })

    test('the same selection in two tabs of the same log does not switch tabs', async ({ page }) => {
        const { tabs, sidebar, log } = useRequestLog(page)
        await page.goto(serviceLog)
        await tabs.first().getByRole('button', { name: 'Pin Books API requests' }).click()
        await sidebar.getByRole('list', { name: 'Pinned' }).getByRole('link', { name: 'Books API requests' }).click(newTab)
        await expect(tabs).toHaveText(['Books API requests', 'Books API requests'])

        // the same request in both tabs of the log
        await log.cell(log.row(id(11)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(11)}`))
        await tabs.nth(0).getByRole('link').click()
        await expect(tabs.nth(0)).toHaveClass(/active/)
        await log.cell(log.row(id(11)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(11)}`))

        await expect(tabs).toHaveText(['Books API requests', 'Books API requests'])
        await expect(tabs.nth(0)).toHaveClass(/active/)
        await expect(tabs.nth(1)).not.toHaveClass(/active/)
    })
})

test.describe('HTTP request log: Requests sub tab', () => {
    test('shows the log of the service and a link to open it as a tab', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto('/dashboard/http/services/Books%20API')
        await expect(page.getByRole('region', { name: 'Info' }).getByLabel('Name')).toHaveText('Books API')

        await page.getByRole('tab', { name: 'Requests', exact: true }).click()

        await expect(page).toHaveURL(/#tab-requests$/)
        await expect(log.rows).toHaveCount(12)
        const link = page.getByRole('link', { name: 'Open as tab' })
        await expect(link).toHaveAttribute('href', /\/dashboard\/http\/log\/Books%20API$/)
    })

    test('does not show the webhook calls of the API', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto('/dashboard/http/services/Swagger%20Petstore#tab-requests')

        await expect(log.rows.first()).toBeVisible()
        // the webhook calls of the Petstore go to 127.0.0.1:18081 and :18082 (e2e/mocks/http.ts)
        await expect(log.rows.filter({ hasText: /:1808[12]\// })).toHaveCount(0)
    })

    test('Open as tab replaces the tab with a plain click', async ({ page }) => {
        const { tabs, log } = useRequestLog(page)
        await page.goto('/dashboard/http/services/Books%20API#tab-requests')
        await expect(log.rows).toHaveCount(12)

        await page.getByRole('link', { name: 'Open as tab' }).click()

        await expect(tabs).toHaveText(['Books API requests'])
        await expect(page).toHaveURL(/\/dashboard\/http\/log\/Books%20API$/)
    })

    test('the log tab opened with Open as tab shows HTTP, the service and Requests as breadcrumb', async ({ page }) => {
        const { breadcrumb, log } = useRequestLog(page)
        await page.goto('/dashboard/http/services/Books%20API#tab-requests')
        await expect(log.rows).toHaveCount(12)

        await page.getByRole('link', { name: 'Open as tab' }).click()

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Books API', 'Requests'])
        await expect(breadcrumb.getByRole('link', { name: 'Books API' })).toHaveAttribute('href', /\/dashboard\/http\/services\/Books%20API$/)
        await expect(breadcrumb.getByRole('link', { name: 'HTTP' })).toHaveAttribute('href', '/dashboard/http')
    })

    test('Paths does not show the log anymore', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto('/dashboard/http/services/Books%20API')
        await expect(page.getByRole('tab', { name: 'Paths' })).toHaveAttribute('class', /active/)
        await expect(page.getByRole('table', { name: 'Paths' })).toBeVisible()

        await expect(log.log).toHaveCount(0)
    })

    test('selecting a request and then switching the sub tab drops the selection', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto('/dashboard/http/services/Books%20API#tab-requests')
        await log.cell(log.row(id(11)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(11)}`))

        await page.getByRole('tab', { name: 'Paths' }).click()

        await expect(page).not.toHaveURL(/request=/)
    })
})

test.describe('HTTP request log: paging', () => {
    test('shows how many of all requests are on the page', async ({ page }) => {
        const { log } = useRequestLog(page)
        await usePageSize10(page)
        await page.goto(serviceLog)

        await expect(log.rows).toHaveCount(10)
        await expect(log.log.getByText('Showing 10 of 12 requests')).toBeVisible()
    })

    test('the next page shows the remaining requests', async ({ page }) => {
        const { log } = useRequestLog(page)
        await usePageSize10(page)
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(10)

        await log.log.getByLabel('Next').click()

        await expect(log.rows).toHaveCount(2)
        await expect(log.log.getByText('Showing 2 of 12 requests')).toBeVisible()
    })
})

test.describe('HTTP request log: embedded logs keep the panel', () => {
    const views = {
        'endpoint view': '/dashboard/http/services/Books%20API/paths/books/get',
        'path view': '/dashboard/http/services/Books%20API/paths/books',
        'HTTP page': '/dashboard/http',
    }
    for (const [name, path] of Object.entries(views)) {
        test(`${name} shows the log with the detail panel`, async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(path)
            await expect(log.rows.first()).toBeVisible()

            await log.cell(log.rows.first(), 'Time').click()

            await expect(log.panel.element).toBeVisible()
            await expect(page).toHaveURL(/request=/)
            await expect(log.selectedRow).toHaveCount(1)
        })
    }
})

// Serves one request with other traits than the mock has (undefined removes a trait).
async function patchRequestTraits(page: Page, requestId: string, traits: Record<string, string | undefined>) {
    await page.route(`**/api/events/${requestId}`, async route => {
        const event = await (await route.fetch()).json()
        await route.fulfill({ json: { ...event, traits: { ...event.traits, ...traits } } })
    })
}

// Serves one request with another URL than the mock has.
async function patchRequestUrl(page: Page, requestId: string, url: string) {
    await page.route(`**/api/events/${requestId}`, async route => {
        const event = await (await route.fetch()).json()
        event.data.request.url = url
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

    test('a feed that is still open shows open instead of a duration in the list and in the panel', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto('/dashboard/http/log/Chat%20API')

        const openFeed = log.row('ff000004-0000-4000-8000-000000000004')
        await expect(log.cell(openFeed, 'Duration')).toHaveText('open')
        await expect(log.cell(log.row('ff000001-0000-4000-8000-000000000001'), 'Duration')).toHaveText('305 ms')

        await log.cell(openFeed, 'Time').click()
        await expect(log.panel.element).toContainText('open')
    })

    for (const theme of ['light', 'dark']) {
        test(`a selected row stands out from the card in the ${theme} theme`, async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.addInitScript((t) => localStorage.setItem('theme', t), theme)
            await page.goto(serviceLog)
            await expect(page.locator('html')).toHaveAttribute('data-theme', theme)

            await log.cell(log.row(id(11)), 'Time').click()

            const background = (el: Element) => getComputedStyle(el).backgroundColor
            const card = await log.log.locator('xpath=ancestor-or-self::*[contains(@class, "card")][1]').evaluate(background)
            const selected = await log.selectedRow.locator('td').first().evaluate(background)
            expect(selected).not.toBe(card)
        })
    }

    test('the info card links the operation and the API', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        await log.cell(log.row(id(11)), 'Time').click()

        await expect(log.panel.element.getByText('Specification')).toHaveCount(0)
        const operation = log.panel.element.getByRole('link', { name: 'POST /books' })
        await expect(operation).toHaveAttribute('href', '/dashboard/http/services/Books%20API/paths/books/post')
        await expect(log.panel.element.getByRole('link', { name: 'Books API', exact: true }))
            .toHaveAttribute('href', '/dashboard/http/services/Books%20API')
    })

    test('the operation and the API stand side by side when both fit in one line', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        const operation = await boxOf(log.panel.element.getByRole('link', { name: 'POST /books' }))
        const api = await boxOf(log.panel.element.getByRole('link', { name: 'Books API', exact: true }))
        expect(api.x).toBeGreaterThan(operation.x + operation.width)
        expect(Math.abs(api.y + api.height / 2 - (operation.y + operation.height / 2))).toBeLessThanOrEqual(3)
    })

    test('a long path template stays inside the panel and the API moves below it', async ({ page }) => {
        const { log } = useRequestLog(page)
        const path = '/books/{bookId}/chapters/{chapterId}/sections/{sectionId}/paragraphs/{paragraphId}/annotations/{annotationId}/revisions/{revisionId}'
        await patchRequestTraits(page, id(11), { path })
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        const operation = log.panel.element.getByRole('link', { name: `POST ${path}` })
        const api = log.panel.element.getByRole('link', { name: 'Books API', exact: true })
        await expect(operation).toBeVisible()
        const panelBox = (await log.panel.element.boundingBox())!
        const operationBox = (await operation.boundingBox())!
        const apiBox = (await api.boundingBox())!
        expect(operationBox.x).toBeGreaterThanOrEqual(panelBox.x)
        expect(operationBox.x + operationBox.width).toBeLessThanOrEqual(panelBox.x + panelBox.width)
        const singleLineHeight = (await log.panel.element.getByRole('link', { name: 'Books API', exact: true }).boundingBox())!.height
        expect(operationBox.height).toBeGreaterThan(singleLineHeight * 1.5)
        expect(apiBox.y).toBeGreaterThanOrEqual(operationBox.y + operationBox.height)
    })

    test('below a long path template the API keeps a gap to the operation link', async ({ page }) => {
        const { log } = useRequestLog(page)
        const path = '/books/{bookId}/chapters/{chapterId}/sections/{sectionId}/paragraphs/{paragraphId}'
        await patchRequestTraits(page, id(11), { path })
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        const operation = await boxOf(log.panel.element.getByRole('link', { name: `POST ${path}` }))
        const api = await boxOf(log.panel.element.getByText('API', { exact: true }))
        expect(api.y - (operation.y + operation.height)).toBeGreaterThanOrEqual(6)
    })

    test('a long URL starts on the line of the method badge', async ({ page }) => {
        const { log } = useRequestLog(page)
        await patchRequestUrl(page, id(11), longUrl)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        const url = log.panel.element.getByRole('heading', { level: 3 })
        await expect(url).toContainText(longUrl)
        expect(await textStartsOnBadgeLine(url)).toBe(true)
    })

    test('a long path template starts on the line of the method badge', async ({ page }) => {
        const { log } = useRequestLog(page)
        const path = '/books/' + 'verylongsegment'.repeat(12)
        await patchRequestTraits(page, id(11), { path })
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        const operation = log.panel.element.getByRole('link', { name: `POST ${path}` })
        await expect(operation).toBeVisible()
        expect(await textStartsOnBadgeLine(operation)).toBe(true)
    })

    test('in the full view a long URL starts on the line of the method badge', async ({ page }) => {
        await patchRequestUrl(page, id(11), longUrl)
        await page.goto(`/dashboard/http/requests/${id(11)}`)

        const url = page.locator('.header p:not(.label)')
        await expect(url).toContainText(longUrl)
        expect(await textStartsOnBadgeLine(url)).toBe(true)
    })

    test('without path and method none matches, with a link to the paths of the API', async ({ page }) => {
        const { log } = useRequestLog(page)
        await patchRequestTraits(page, id(11), { path: undefined, method: undefined })
        await page.goto(`${serviceLog}?request=${id(11)}`)

        await expect(log.panel.element.getByRole('link', { name: 'Books API', exact: true })).toBeVisible()
        await expect(log.panel.element).toContainText('none matches, see all paths')
        await expect(log.panel.element.getByRole('link', { name: 'all paths' }))
            .toHaveAttribute('href', '/dashboard/http/services/Books%20API')
        await expect(log.panel.element.getByRole('link', { name: /^POST/ })).toHaveCount(0)
        await expect(log.panel.element.getByText('Specification')).toHaveCount(0)
    })

    test('the full view shows the same operation and API links', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        await log.panel.fullDetails.click()

        await expect(page).toHaveURL(new RegExp(`/dashboard/http/requests/${id(11)}$`))
        // the breadcrumb above the card has the same links
        const infoCard = page.locator('.card').first()
        await expect(infoCard.getByRole('link', { name: 'POST /books' }))
            .toHaveAttribute('href', '/dashboard/http/services/Books%20API/paths/books/post')
        await expect(infoCard.getByRole('link', { name: 'Books API', exact: true }))
            .toHaveAttribute('href', '/dashboard/http/services/Books%20API')
        await expect(page.getByText('Specification')).toHaveCount(0)
    })

    test('a click on the URL of a row selects it instead of leaving the log', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        await log.cell(log.row(id(10)), 'Request').getByRole('link').click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`/dashboard/http/log/Books%20API\\?request=${id(10)}`))
    })

    test('the row link keeps the address of the full request view', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        await expect(log.cell(log.row(id(11)), 'Request').getByRole('link')).toHaveAttribute('href', `/dashboard/http/requests/${id(11)}`)
    })

    test('has the sub tabs Response, Request, Headers and Trace', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        await expect(log.panel.tabs).toHaveText(['Response', 'Request', 'Headers', 'Trace'])
        await expect(log.panel.tab('Response')).toHaveAttribute('aria-selected', 'true')
        await expect(log.panel.content).toContainText('Pragmatic')

        await log.panel.tab('Request').click()
        await expect(log.panel.tab('Request')).toHaveAttribute('aria-selected', 'true')
        await expect(log.panel.content).toContainText('dryRun')
        await expect(log.panel.content).toContainText('Andrew Hunt')

        await log.panel.tab('Headers').click()
        await expect(log.panel.tab('Headers')).toHaveAttribute('aria-selected', 'true')
        await expect(log.panel.content).toContainText('Accept')
        await expect(log.panel.content).toContainText('X-Trace')
        await expect(log.panel.content).toContainText('Location')
        await expect(log.panel.content).toContainText('/books/42')
        await expect(log.panel.content).toContainText('X-Request-Id')
    })

    test('the Trace tab shows how the response came about, step by step', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        await log.panel.tab('Trace').click()

        await expect(log.panel.tab('Trace')).toHaveAttribute('aria-selected', 'true')
        const steps = log.panel.content.getByRole('list', { name: 'Trace' }).locator('> li')
        await expect(steps).toHaveCount(9)
        await expect(steps.nth(0)).toContainText('Operation')
        await expect(steps.nth(0).getByRole('link', { name: 'POST /books' })).toBeVisible()
        await expect(steps.nth(1)).toContainText('valid · path - · query dryRun=false · 2 headers · body application/json')
        await expect(steps.nth(2)).toContainText('first 2xx response in the spec')
        await expect(steps.nth(4)).toContainText('example "classic" (random, 1 of 3)')
        await expect(steps.nth(5)).toContainText('"addBook"')
        await expect(steps.nth(5)).toContainText('statusCode 200 → 201')
        await expect(steps.nth(5)).toContainText('headers.Location + "/books/42"')
        await expect(steps.nth(5)).toContainText('data: 3 changes')
        await expect(steps.nth(5)).not.toContainText('data.title')
        await expect(steps.nth(5)).toContainText('book 42 created')
        await expect(steps.nth(6)).toContainText('no changes')
        await expect(steps.nth(7)).toContainText('stopped propagation')
        await expect(steps.nth(7)).toContainText('data: 64 changes')
        await expect(steps.nth(8)).toContainText('spec response "201"')
    })

    test('Show request/response of a handler in the Trace tab expands its request and response', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()
        await log.panel.tab('Trace').click()

        const handler = log.panel.content.getByRole('list', { name: 'Trace' }).locator('> li[data-kind="handler"]').first()
        await expect(handler.getByRole('button', { name: 'Show request/response' })).toBeVisible()
        await expect(handler.getByRole('button', { name: 'request', exact: true })).toHaveCount(0)

        await handler.getByRole('button', { name: 'Show request/response' }).click()
        await expect(handler.getByRole('button', { name: 'Hide request/response' })).toBeVisible()
        await expect(handler.getByRole('button', { name: 'request', exact: true })).toBeVisible()
        await expect(handler.getByRole('button', { name: 'response', exact: true })).toBeVisible()
    })

    test('the Trace tab groups handlers without changes in one row that Show expands', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(4)), 'Time').click()
        await log.panel.tab('Trace').click()

        const trace = log.panel.content.getByRole('list', { name: 'Trace' })
        const steps = trace.locator('> li')
        await expect(steps).toHaveCount(11)
        const group = trace.locator('li[data-kind="unchanged-handlers"]').first()
        await expect(group).toContainText('6-8')
        await expect(group).toContainText('3 without changes')
        const show = group.getByRole('button', { name: 'Show 3 handlers without changes' })
        await expect(show).toHaveAttribute('aria-expanded', 'false')
        await expect(trace.locator('li[data-kind="unchanged-handlers"]').nth(1)).toContainText('10-11')

        await show.click()

        await expect(steps).toHaveCount(14)
        const hide = group.getByRole('button', { name: 'Hide 3 handlers without changes' })
        await expect(hide).toHaveAttribute('aria-expanded', 'true')
        await expect(steps.nth(6)).toContainText('6')
        await expect(steps.nth(6)).toContainText('"cors"')
        await expect(steps.nth(8)).toContainText('"audit"')
        await expect(trace.getByRole('button', { name: 'Show 2 handlers without changes' })).toHaveAttribute('aria-expanded', 'false')

        await hide.click()

        await expect(steps).toHaveCount(11)
        await expect(show).toHaveAttribute('aria-expanded', 'false')
    })

    test('the full view groups handlers without changes and keeps the diff of a handler with changes', async ({ page }) => {
        await page.goto(`/dashboard/http/requests/${id(4)}`)

        const trace = page.getByRole('region', { name: 'Trace' })
        const group = trace.locator('li[data-kind="unchanged-handlers"]').first()
        await expect(group).toContainText('6-8')
        await expect(group).toContainText('3 without changes')
        await expect(trace.locator('li[data-kind="handler"]').filter({ hasText: '"status"' }).getByLabel('Response changes')).toBeVisible()

        await group.getByRole('button', { name: 'Show 3 handlers without changes' }).click()

        const steps = trace.getByRole('list', { name: 'Trace' }).locator('> li')
        await expect(steps).toHaveCount(14)
        await expect(steps.nth(6)).toContainText('"cors"')
        await expect(steps.nth(7)).toContainText('"auth"')
        await expect(steps.nth(8)).toContainText('"audit"')
    })

    test('the Trace tab of a failed request ends with the failing step and the status', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(7)), 'Time').click()
        await log.panel.tab('Trace').click()

        const steps = log.panel.content.getByRole('list', { name: 'Trace' }).locator('> li')
        await expect(steps).toHaveCount(2)
        await expect(steps.nth(1)).toContainText('invalid: parameter dryRun: expected boolean, got "maybe"')
        await expect(steps.nth(1)).toContainText('→ 500')
    })

    test('a request without a trace has no Trace tab', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(12)), 'Time').click()

        await expect(log.panel.tabs).toHaveText(['Response', 'Request', 'Headers'])
    })

    test('the full view shows the card Trace instead of the card Event Handlers', async ({ page }) => {
        await page.goto(`/dashboard/http/requests/${id(11)}`)

        const trace = page.getByRole('region', { name: 'Trace' })
        await expect(trace).toBeVisible()
        await expect(trace.getByRole('list', { name: 'Trace' }).locator('> li')).toHaveCount(9)
        await expect(page.getByRole('heading', { name: 'Event Handlers' })).toHaveCount(0)

        await trace.getByRole('button', { name: 'Show request/response' }).first().click()
        await expect(trace.getByRole('button', { name: 'request', exact: true })).toBeVisible()
    })

    test('the full view shows the response before and after a handler as a diff', async ({ page }) => {
        await page.goto(`/dashboard/http/requests/${id(11)}`)

        const handlers = page.getByRole('region', { name: 'Trace' }).locator('li[data-kind="handler"]')
        const addBook = handlers.nth(0).getByLabel('Response changes')
        await expect(addBook.locator('.line.removed')).toContainText(['"statusCode": 200,', '"title": "Untitled",', '"draft": true'])
        await expect(addBook.locator('.line.added')).toContainText(['"statusCode": 201,', '"Location": "/books/42"', '"title": "The Pragmatic Programmer",'])

        // the next handler is compared with the response after addBook
        const cors = handlers.nth(2).getByLabel('Response changes')
        await expect(cors.locator('.line.skipped')).toContainText('15 unchanged lines')
        await expect(cors.locator('.line.removed')).toContainText(['"rating": 4.8'])
        await expect(cors.locator('.line.added')).toContainText(['"tags": [', '"tag-0",'])
        await expect(handlers.nth(1).getByLabel('Response changes')).toHaveCount(0)
        await expect(handlers.nth(0).locator('ul.changes')).toHaveCount(0)
    })

    test('the panel summarizes the changes of body and data instead of showing a diff', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()
        await log.panel.tab('Trace').click()

        await expect(log.panel.content.getByLabel('Response changes')).toHaveCount(0)
        await expect(log.panel.content.locator('li[data-kind="handler"]').first()).toContainText('data: 3 changes')
    })

    test('the sub tab is not part of the address', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        await log.panel.tab('Headers').click()

        await expect(page).toHaveURL(new RegExp(`\\?request=${id(11)}$`))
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

    test('Full details opens a new tab with Ctrl/Cmd+click', async ({ page }) => {
        const { tabs, activeTab, log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        await log.panel.fullDetails.click(newTab)

        await expect(tabs).toHaveText(['Books API requests', 'HTTP Request'])
        await expect(activeTab).toHaveText('HTTP Request')
        await expect(page).toHaveURL(new RegExp(`/dashboard/http/requests/${id(11)}$`))
    })

    test('ArrowDown and ArrowUp select the next and the previous row', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        await page.keyboard.press('ArrowDown')
        await expect(page).toHaveURL(new RegExp(`request=${id(10)}`))
        await expect(log.selectedRow.locator(`a[href$="/requests/${id(10)}"]`)).toHaveCount(1)

        await page.keyboard.press('ArrowUp')
        await page.keyboard.press('ArrowUp')
        await expect(page).toHaveURL(new RegExp(`request=${id(12)}`))
    })

    test('ArrowUp stops at the first row', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(12)), 'Time').click()

        await page.keyboard.press('ArrowUp')

        await expect(page).toHaveURL(new RegExp(`request=${id(12)}`))
        await expect(log.panel.element).toBeVisible()
    })

    test('ArrowDown stops at the last row of the page', async ({ page }) => {
        const { log } = useRequestLog(page)
        await usePageSize10(page)
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(10)
        await log.cell(log.row(id(4)), 'Time').click()

        await page.keyboard.press('ArrowDown')
        await expect(page).toHaveURL(new RegExp(`request=${id(3)}`))
        await page.keyboard.press('ArrowDown')

        await expect(page).toHaveURL(new RegExp(`request=${id(3)}`))
    })

    test('Escape closes the panel and removes the selection', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()
        await expect(log.panel.element).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(log.panel.element).toHaveCount(0)
        await expect(log.selectedRow).toHaveCount(0)
        await expect(page).toHaveURL(new RegExp(`${serviceLog}$`))
    })

    test('the close button closes the panel', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        await log.panel.closeButton.click()

        await expect(log.panel.element).toHaveCount(0)
        await expect(page).toHaveURL(new RegExp(`${serviceLog}$`))
    })

    test('arrow keys do nothing while the panel is closed', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)

        await page.keyboard.press('ArrowDown')

        await expect(log.panel.element).toHaveCount(0)
        await expect(page).not.toHaveURL(/request=/)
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
    })

    test('a link with ?request= opens the panel', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(`${serviceLog}?request=${id(11)}`)

        await expect(log.panel.element).toBeVisible()
        await expect(log.panel.content).toContainText('Pragmatic')
    })

    test('an arrow key keeps the open panel while the rows are not loaded yet', async ({ page }) => {
        const { log } = useRequestLog(page)
        // the list answers only after the key press; the panel loads its request on its own
        let releaseRows!: () => void
        const rowsHeld = new Promise<void>(resolve => { releaseRows = resolve })
        await page.route('**/api/events?*', async route => {
            await rowsHeld
            await route.fallback()
        })
        await page.goto(`${serviceLog}?request=${id(11)}`)
        await expect(log.panel.element).toBeVisible()
        await expect(log.rows).toHaveCount(0)

        await page.keyboard.press('ArrowDown')
        await page.waitForTimeout(200)
        await expect(page).toHaveURL(new RegExp(`\\?request=${id(11)}$`))
        await expect(log.panel.element).toBeVisible()

        releaseRows()
        await expect(log.rows).toHaveCount(12)
    })

    test('a request on another page opens in the panel without a highlighted row', async ({ page }) => {
        const { log } = useRequestLog(page)
        await usePageSize10(page)
        await page.goto(`${serviceLog}?request=${id(1)}`)

        await expect(log.rows).toHaveCount(10)
        await expect(log.panel.element).toBeVisible()
        await expect(log.panel.element).toContainText('http://127.0.0.1:18080/users')
        await expect(log.selectedRow).toHaveCount(0)
    })

    test('selections do not add browser history entries', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto('/dashboard/configs')
        await page.goto(serviceLog)
        await log.cell(log.row(id(12)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(12)}`))
        await log.cell(log.row(id(10)), 'Time').click()
        await expect(page).toHaveURL(new RegExp(`request=${id(10)}`))
        await page.keyboard.press('ArrowDown')
        await expect(page).toHaveURL(new RegExp(`request=${id(9)}`))

        await page.goBack()

        await expect(page).toHaveURL(/\/dashboard\/configs/)
    })

    test('a request that is gone shows the not found state in the panel', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(`${serviceLog}?request=00000000-0000-4000-8000-000000000000`)

        await expect(log.panel.element.getByRole('heading', { name: 'HTTP request not found' })).toBeVisible()
        await expect(log.panel.element).toContainText('Mokapi keeps only the latest events and loses them when it restarts.')
        await expect(log.panel.element.getByRole('link', { name: 'Event store size' }))
            .toHaveAttribute('href', '/docs/configuration/static/mokapi#event-store-default-size')
        await expect(log.panel.fullDetails).toHaveCount(0)
        await expect(log.rows).toHaveCount(12)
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

    test('Full details is shown again when an existing request is selected', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(`${serviceLog}?request=00000000-0000-4000-8000-000000000000`)
        await expect(log.panel.fullDetails).toHaveCount(0)

        await log.cell(log.row(id(11)), 'Time').click()

        await expect(log.panel.fullDetails).toBeVisible()
    })

    test('covers the table in a narrow window', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 600, height: 900 })
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.table).toBeHidden()
        await expect(log.panel.element.getByRole('button', { name: 'Requests' })).toBeVisible()
    })

    test('is shown beside the table in a wide window', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 1400, height: 900 })
        await page.goto(serviceLog)
        await log.cell(log.row(id(11)), 'Time').click()
        await expect(log.panel.element).toBeVisible()

        const table = await log.table.boundingBox()
        const panel = await log.panel.element.boundingBox()

        expect(panel!.x).toBeGreaterThanOrEqual(table!.x + table!.width - 1)
        expect(panel!.y).toBeLessThan(table!.y + table!.height)
    })
})

test.describe('HTTP request log: filter chips', () => {
    test('shows no chip without a filter', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        await expect(log.rows).toHaveCount(12)
        await expect(log.chips).toHaveCount(0)
        await expect(log.addFilter).toBeVisible()
    })

    test('a filter added through Add filter becomes a chip and filters the log', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Status Code')
        await popover.getByRole('textbox', { name: 'Status Code' }).fill('404')
        await page.keyboard.press('Escape')

        await expect(popover).toHaveCount(0)
        await expect(log.chips).toHaveText(['Status: 404'])
        await expect(log.rows).toHaveCount(2)
    })

    test('the method is chosen in the popover', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Method')
        await popover.getByRole('combobox', { name: 'Method' }).selectOption('POST')

        await expect(log.chip('Method: POST').element).toBeVisible()
        await expect(log.rows).toHaveCount(3)
    })

    test('the API name is only offered in the log of all services', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.addFilter.click()
        await expect(log.addFilterMenu.getByRole('menuitem', { name: 'Method', exact: true })).toBeVisible()
        await expect(log.addFilterMenu.getByRole('menuitem', { name: 'API Name', exact: true })).toHaveCount(0)

        await page.goto(allServicesLog)
        await log.addFilter.click()

        await expect(log.addFilterMenu.getByRole('menuitem', { name: 'API Name', exact: true })).toBeVisible()
    })

    test('a click on a chip edits the filter', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        const popover = await log.openAddFilter('Status Code')
        await popover.getByRole('textbox', { name: 'Status Code' }).fill('404')
        await page.keyboard.press('Escape')
        await expect(log.rows).toHaveCount(2)

        await log.chip('Status: 404').edit.click()
        await page.getByRole('dialog', { name: 'Status Code', exact: true }).getByRole('textbox', { name: 'Status Code' }).fill('5xx')
        await page.keyboard.press('Escape')

        await expect(log.chips).toHaveText(['Status: 5xx'])
        await expect(log.rows).toHaveCount(2)
    })

    test('the x on a chip removes the filter', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        const popover = await log.openAddFilter('Status Code')
        await popover.getByRole('textbox', { name: 'Status Code' }).fill('404')
        await page.keyboard.press('Escape')
        await expect(log.rows).toHaveCount(2)

        await log.chip('Status: 404').remove.click()

        await expect(log.chips).toHaveCount(0)
        await expect(log.rows).toHaveCount(12)
    })

    test('filters survive a reload', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        const popover = await log.openAddFilter('Status Code')
        await popover.getByRole('textbox', { name: 'Status Code' }).fill('404')
        await page.keyboard.press('Escape')
        await expect(log.rows).toHaveCount(2)

        await page.reload()

        await expect(log.chips).toHaveText(['Status: 404'])
        await expect(log.rows).toHaveCount(2)
    })

    test('the filter dialog of the old log is gone', async ({ page }) => {
        await page.goto('/dashboard/http')

        await expect(page.getByRole('region', { name: 'Recent Requests' })).toBeVisible()
        await expect(page.getByRole('button', { name: 'Filter', exact: true })).toHaveCount(0)
        await expect(page.getByRole('dialog', { name: 'Filter' })).toHaveCount(0)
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
        const { log, events } = await openRefreshingLog(page)
        await log.cell(log.row(id(11)), 'Time').click()
        await expect(log.selectedRow).toHaveCount(1)

        events.arrive()
        await page.clock.runFor(1000)

        await expect(log.rows).toHaveCount(13)
        await expect(log.rows.first().locator(`a[href$="/requests/${id(13)}"]`)).toHaveCount(1)
        await expect(log.selectedRow.locator(`a[href$="/requests/${id(11)}"]`)).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`request=${id(11)}`))
    })

    test('the Pause button is on the right, as in the other logs', async ({ page }) => {
        const { log } = await openRefreshingLog(page)

        const card = await log.log.boundingBox()
        const pause = await log.pause.boundingBox()
        expect(pause!.x).toBeGreaterThan(card!.x + card!.width / 2)
    })

    test('Pause stops reloading and shows Paused', async ({ page }) => {
        const { log, events } = await openRefreshingLog(page)
        await expect(log.paused).toHaveCount(0)

        await log.pause.click()

        await expect(log.paused).toBeVisible()
        await expect(log.resume).toBeVisible()
        await expect(log.pause).toHaveCount(0)
        const before = events.loads()
        events.arrive()
        await page.clock.runFor(3000)
        expect(events.loads()).toBe(before)
        await expect(log.rows).toHaveCount(12)
    })

    test('Resume loads at once and keeps the selection', async ({ page }) => {
        const { log, events } = await openRefreshingLog(page)
        await log.cell(log.row(id(11)), 'Time').click()
        await log.pause.click()
        await expect(log.paused).toBeVisible()
        events.arrive()
        await page.clock.runFor(3000)
        await expect(log.rows).toHaveCount(12)

        await log.resume.click()

        await expect(log.rows).toHaveCount(13)
        await expect(log.paused).toHaveCount(0)
        await expect(log.pause).toBeVisible()
        await expect(log.selectedRow.locator(`a[href$="/requests/${id(11)}"]`)).toHaveCount(1)
    })

    test('no Pause without ?refresh', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)
        await expect(log.pause).toHaveCount(0)
        await expect(log.paused).toHaveCount(0)
    })

    test('the pause is not kept after a reload', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(`${serviceLog}?refresh=1`)
        await log.pause.click()
        await expect(log.paused).toBeVisible()

        await page.reload()

        await expect(log.rows).toHaveCount(12)
        await expect(log.paused).toHaveCount(0)
        await expect(log.pause).toBeVisible()
    })
})

// The Classic layout is the default of the fixture, this file uses the new one.
test.describe('HTTP request log: Classic layout', () => {
    test.use({ layout: 'classic' })

    test('a request can be selected', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)

        await log.cell(log.row(id(11)), 'Time').click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.panel.element).toContainText('POST')
        await expect(log.panel.element).toContainText('http://127.0.0.1:18080/books')
        await expect(log.selectedRow).toHaveCount(1)
    })

    test('a filter can be added and removed', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        const popover = await log.openAddFilter('Status Code')
        await popover.getByRole('textbox', { name: 'Status Code' }).fill('404')
        await page.keyboard.press('Escape')
        await expect(log.chips).toHaveText(['Status: 404'])
        await expect(log.rows).toHaveCount(2)

        await log.chip('Status: 404').remove.click()

        await expect(log.chips).toHaveCount(0)
        await expect(log.rows).toHaveCount(12)
    })

    test('the log can be paused and resumed', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(`${serviceLog}?refresh=1`)
        await expect(log.rows).toHaveCount(12)

        await log.pause.click()
        await expect(log.paused).toBeVisible()
        await log.resume.click()

        await expect(log.paused).toHaveCount(0)
        await expect(log.pause).toBeVisible()
    })
})

// The list answers with the requests of the mock after `patch` has changed them. The request that
// counts the failed ones gets a single item.
async function patchList(page: Page, patch: (items: ServiceEvent[]) => void) {
    await page.route('**/api/events?*', async route => {
        const result = await (await route.fetch()).json()
        patch(result.items)
        await route.fulfill({ json: result })
    })
}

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

const boxOf = async (locator: Locator) => (await locator.boundingBox())!
const isFocused = (locator: Locator) => expect(locator).toBeFocused()

// the element that scrolls the dashboard in the new layout
const view = (page: Page) => page.locator('.dashboard-view')

async function expectNoHorizontalScrolling(page: Page) {
    const widths = await view(page).evaluate(el => [el.scrollWidth, el.clientWidth])
    expect(widths[0]).toBeLessThanOrEqual(widths[1])
}

// The newest requests fail with these, one for each row from the top.
async function patchFailures(page: Page, ...failures: { statusCode: number, failure: EventFailure }[]) {
    await patchList(page, items => {
        for (const [i, event] of items.slice(0, failures.length).entries()) {
            (event.data as HttpEventData).response.statusCode = failures[i]!.statusCode
            event.failure = failures[i]!.failure
        }
    })
}

test.describe('HTTP request log: failures and states', () => {
    test('a failed request shows its reason in the row, also a script error with status 200', async ({ page }) => {
        const { log } = useRequestLog(page)
        const noEndpoint = 'no matching endpoint found: GET http://127.0.0.1:18080/book'
        const invalidBody = 'invalid request body: error count 1: #/quantity/type: invalid type, expected integer but got string'
        await patchFailures(page,
            { statusCode: 404, failure: { status: '404 Not Found', reason: noEndpoint } },
            { statusCode: 500, failure: { status: '500 Internal Server Error', reason: invalidBody } },
            { statusCode: 200, failure: { status: 'Script error', reason: 'ReferenceError: audit is not defined' } },
        )
        await page.goto(serviceLog)

        const cell = (n: number) => log.cell(log.row(id(n)), 'Request')
        await expect(cell(12)).toContainText(noEndpoint)
        await expect(cell(11)).toContainText(invalidBody)
        await expect(cell(10)).toContainText('Script error: ReferenceError: audit is not defined')
        await expect(log.cell(log.row(id(10)), 'Status')).toHaveText('200 OK')
    })

    test('Only failed leaves the failed requests and shows their number', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await expect(log.onlyFailed).toHaveText('Only failed 1')

        await log.onlyFailed.click()

        await expect(log.onlyFailed).toHaveAttribute('aria-pressed', 'true')
        await expect(log.rows).toHaveCount(1)
        await expect(log.row(id(7))).toContainText('parameter dryRun: expected boolean, got "maybe"')
    })

    test('an empty log says what fills it, with a command to try', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.route('**/api/events?*', route => route.fulfill({ json: { items: [], page: 1, size: 20, total: 0 } }))
        await page.goto(serviceLog)

        await expect(log.log.getByRole('heading', { name: 'No requests yet' })).toBeVisible()
        await expect(log.log.locator('pre')).toHaveText(/^curl http/)
    })

    test('a log that could not be loaded says why, Try again loads it', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.route('**/api/events?*', route => route.fulfill({ status: 500, body: 'event store is unavailable' }))
        await page.goto(serviceLog)

        const alert = log.log.getByRole('alert')
        await expect(alert).toContainText('Requests could not be loaded')

        await page.unroute('**/api/events?*')
        await alert.getByRole('button', { name: 'Try again' }).click()

        await expect(log.rows).toHaveCount(12)
    })
})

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

    test('at 1024 px with the sidebar open the panel covers the log, Requests leads back', async ({ page }) => {
        const { log, sidebar } = useRequestLog(page)
        await page.setViewportSize({ width: 1024, height: 420 })
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)
        await expect(sidebar).toBeVisible()
        const row = log.row(id(2))
        await row.scrollIntoViewIfNeeded()
        const scrolled = await view(page).evaluate(el => el.scrollTop)
        expect(scrolled).toBeGreaterThan(0)

        await log.cell(row, 'Time').click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.table).toBeHidden()
        await expect(log.onlyFailed).toBeHidden()
        await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toBeVisible()
        await expect(log.panel.closeButton).toBeHidden()
        expect((await boxOf(log.panel.element)).width).toBeGreaterThan(600)
        expect(await view(page).evaluate(el => el.scrollTop)).toBe(0)

        await log.panel.element.getByRole('button', { name: 'Requests' }).click()

        await expect(log.panel.element).toHaveCount(0)
        await expect(log.table).toBeVisible()
        await expect.poll(() => view(page).evaluate(el => el.scrollTop)).toBe(scrolled)
        await isFocused(row.getByRole('link'))
    })

    test('Escape leads back to the row too, also after stepping to another request', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 1024, height: 420 })
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)
        const row = log.row(id(3))
        await row.scrollIntoViewIfNeeded()
        const scrolled = await view(page).evaluate(el => el.scrollTop)
        await log.cell(row, 'Time').click()
        await expect(log.table).toBeHidden()

        await log.panel.element.getByRole('button', { name: 'Older' }).click()
        await expect(page).toHaveURL(new RegExp(`request=${id(2)}`))
        await page.keyboard.press('Escape')

        await expect.poll(() => view(page).evaluate(el => el.scrollTop)).toBe(scrolled)
        await isFocused(log.row(id(2)).getByRole('link'))
    })

    test('beside the log there is no Requests button', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 1400, height: 900 })
        await page.goto(serviceLog)
        await log.row(id(11)).click()

        await expect(log.panel.closeButton).toBeVisible()
        await expect(log.panel.element.getByRole('button', { name: 'Requests' })).toBeHidden()
        await expect(log.table).toBeVisible()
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
    })

    // Rows of successful requests have one line at every width: the path is cut first, but keeps a
    // readable minimum, then the labels are cut. The labels stay directly after the path.
    for (const width of [1400, 1024, 700, 400]) {
        for (const [name, url] of [['a short path', 'http://127.0.0.1:18080/pet'], ['a long path', longRowUrl]]) {
            test(`at ${width} px a row with labels and ${name} has one line`, async ({ page }) => {
                const { log } = useRequestLog(page)
                await page.setViewportSize({ width, height: 800 })
                await patchList(page, ([first]) => {
                    const data = first!.data as HttpEventData
                    data.request.url = url
                    data.deprecated = true
                    data.override = { statusCode: 200 }
                })
                await page.goto(allServicesLog)
                await expect(log.rows.first()).toBeVisible()

                const row = log.rows.first()
                const path = row.locator('.request-path')
                const badge = await boxOf(row.locator('.badge'))
                const middle = badge.y + badge.height / 2
                const pathBox = await boxOf(path)
                if (url === longRowUrl) {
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
            })
        }
    }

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

    test('the panel of a log below other content is shown from its top, Requests leads back', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 1024, height: 420 })
        await page.goto('/dashboard/http/services/Books%20API/paths/books/get')
        await expect(log.rows.first()).toBeVisible()
        const row = log.rows.nth(3)
        await row.scrollIntoViewIfNeeded()
        const scrolled = await view(page).evaluate(el => el.scrollTop)

        await log.cell(row, 'Time').click()

        await expect(log.table).toBeHidden()
        await expect(log.panel.element.getByRole('button', { name: 'Requests' })).toBeInViewport()

        await log.panel.element.getByRole('button', { name: 'Requests' }).click()

        await expect.poll(() => view(page).evaluate(el => el.scrollTop)).toBe(scrolled)
        await isFocused(row.getByRole('link'))
    })

    test('on a phone the time is below the path', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 400, height: 800 })
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)

        await expect(log.table.getByRole('columnheader', { name: 'Time' })).toBeHidden()
        const link = log.row(id(12)).getByRole('link')
        const time = log.row(id(12)).locator('.request-time-below')
        await expect(time).toBeVisible()
        expect((await boxOf(time)).y).toBeGreaterThanOrEqual((await boxOf(link)).y + (await boxOf(link)).height - 1)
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

    test('a live update keeps selection, picked tab and scroll position', async ({ page }) => {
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
        await view(page).evaluate(el => { el.scrollTop = 150 })
        const before = (await boxOf(log.row(id(5)))).y

        events.arrive()
        await page.clock.runFor(1000)

        await expect(log.rows).toHaveCount(13)
        await expect(log.panel.tab('Headers')).toHaveAttribute('aria-selected', 'true')
        await expect(log.selectedRow.locator(`a[href$="/requests/${id(5)}"]`)).toHaveCount(1)
        expect(Math.abs((await boxOf(log.row(id(5)))).y - before)).toBeLessThanOrEqual(2)
    })

    for (const [size, width] of [['beside the log', 1400], ['covering the log', 900]] as const) {
        test(`the parameter dialog of a panel ${size} opens in the middle of the window`, async ({ page }) => {
            const { log } = useRequestLog(page)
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

    test('a filter popover opens below its chips', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(serviceLog)

        await page.getByRole('button', { name: 'Add filter' }).click()
        await page.getByRole('menuitem', { name: 'URL', exact: true }).click()

        const popover = page.getByRole('dialog', { name: 'URL', exact: true })
        const add = await boxOf(page.getByRole('button', { name: 'Add filter' }))
        const box = await boxOf(popover)
        expect(box.y).toBeGreaterThanOrEqual(add.y + add.height - 1)
        expect(box.y).toBeLessThanOrEqual(add.y + add.height + 40)
        await popover.getByRole('textbox').fill('books')
    })

    test('the panel is not dimmed when the connection is lost', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 1400, height: 900 })
        await page.clock.install()
        await page.goto(serviceLog)
        await log.row(id(11)).click()
        await log.panel.tab('Headers').click()
        await expect(log.panel.content.getByRole('table').first()).toBeVisible()
        await pauseClock(page)

        await page.route('**/api/info', route => route.abort('connectionrefused'))
        await page.clock.runFor(5000)

        await expect(log.table).toHaveCSS('opacity', '0.5')
        await expect(log.panel.content.getByRole('table').first()).toHaveCSS('opacity', '1')
        await expect(log.panel.element.locator('dd').first()).toHaveCSS('opacity', '1')
    })
})

test.describe('HTTP request log: layout in the Classic view', () => {
    test.use({ layout: 'classic' })

    test('the panel covers the log where there is too little room, Requests restores the window', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 800, height: 420 })
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)
        const row = log.row(id(2))
        await row.scrollIntoViewIfNeeded()
        const scrolled = await page.evaluate(() => window.scrollY)
        expect(scrolled).toBeGreaterThan(0)

        await log.cell(row, 'Time').click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.table).toBeHidden()
        await expect(log.panel.element.getByRole('button', { name: 'Requests' })).toBeInViewport()

        await log.panel.element.getByRole('button', { name: 'Requests' }).click()

        await expect(log.table).toBeVisible()
        await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(scrolled)
        await isFocused(row.getByRole('link'))
    })
})
