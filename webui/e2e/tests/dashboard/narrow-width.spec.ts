import { test, expect } from '../models/fixture-dashboard'
import type { Locator, Page } from '@playwright/test'
import { badgeLineCount } from '../helpers/table'

// Elements whose right edge is beyond the viewport and that no ancestor scrolls (like the docs
// readability spec), so the failure message names the cause.
const overflowing = (page: Page) => page.evaluate(() => {
    const viewport = document.documentElement.clientWidth
    const scrolls = (el: Element) => ['auto', 'scroll', 'hidden', 'clip'].includes(getComputedStyle(el).overflowX)
    const wide = new Set<Element>()
    for (const el of Array.from(document.querySelectorAll('body *'))) {
        const rect = el.getBoundingClientRect()
        if (rect.width === 0 || rect.right <= viewport + 1) continue
        // a fixed element doesn't make the page scroll
        if (getComputedStyle(el).position === 'fixed') continue
        let clipped = false
        for (let p = el.parentElement; p && p !== document.documentElement; p = p.parentElement) {
            if (scrolls(p)) { clipped = true; break }
        }
        if (!clipped) wide.add(el)
    }
    // only the outermost element of each overflowing branch, not its thead, rows and cells
    const sticksOut = Array.from(wide).filter(el => !el.parentElement || !wide.has(el.parentElement)).map(el => {
        const rect = el.getBoundingClientRect()
        const cls = (el.getAttribute('class') ?? '').trim().split(/\s+/).filter(Boolean).join('.')
        const label = el.getAttribute('aria-labelledby') ?? el.getAttribute('data-testid')
        return `${el.tagName.toLowerCase()}${cls ? '.' + cls : ''}${label ? `[${label}]` : ''} width=${Math.round(rect.width)} right=${Math.round(rect.right)}`
    })
    return { viewport, scrollWidth: document.documentElement.scrollWidth, sticksOut: sticksOut.slice(0, 8) }
})

// `ready` is content that arrives with the data (a protocol tile, a table's first data row), so the
// check doesn't pass on the empty page
const pages = [
    { name: 'overview', path: '/dashboard', ready: (page: Page) => page.getByRole('navigation', { name: 'Protocols' }).getByRole('link').first() },
    { name: 'HTTP service', path: '/dashboard/http/services/Swagger%20Petstore', ready: (page: Page) => page.getByRole('main').getByRole('table').first().getByRole('row').nth(1) },
    { name: 'Kafka service', path: '/dashboard/kafka/service/Kafka%20World', ready: (page: Page) => page.getByRole('main').getByRole('table').first().getByRole('row').nth(1) },
    { name: 'Mail service', path: '/dashboard/mail/service/Mail%20Testserver', ready: (page: Page) => page.getByRole('main').getByRole('table').first().getByRole('row').nth(1) },
    { name: 'HTTP operation', path: '/dashboard/http/services/Swagger%20Petstore/paths/pet/%7BpetId%7D/get', ready: (page: Page) => page.getByRole('main').getByRole('table').first().getByRole('row').nth(1) },
    { name: 'Kafka topic', path: '/dashboard/kafka/service/Kafka%20World/topics/mokapi.shop.products', ready: (page: Page) => page.getByRole('main').getByRole('table').first().getByRole('row').nth(1) },
    { name: 'HTTP request log', path: '/dashboard/http/log', ready: (page: Page) => page.getByRole('main').getByRole('table').first().getByRole('row').nth(1) },
]

test.describe('Dashboard on a narrow window', () => {
    for (const width of [1400, 1000, 768, 700, 390]) {
        for (const { name, path, ready } of pages) {
            test(`${name} does not scroll horizontally at ${width}px`, async ({ page }) => {
                await page.setViewportSize({ width, height: 800 })
                await page.goto(path)
                await expect(ready(page)).toBeVisible()

                await expect.poll(async () => {
                    const result = await overflowing(page)
                    return result.scrollWidth <= result.viewport ? 'fits' : JSON.stringify(result, null, 1)
                }).toBe('fits')
            })
        }
    }
})

// The tables answer to the width of the view (container `view` of the tab, see dashboard.css), which
// is the window less the activity bar, the sidebar (overlay below 768 px) and the padding of the view.
test.describe('Columns of a table of a service view', () => {
    const http = { path: '/dashboard/http/services/Swagger%20Petstore', table: 'Paths' }
    const kafka = { path: '/dashboard/kafka/service/Kafka%20World', table: 'Topics' }
    const widths = [
        { width: 1400, view: 'wide', http: ['Path', 'Operations', 'Summary', 'Requests', 'Failed', 'Last'], kafka: ['Name', 'Summary', 'Messages', 'Last'] },
        { width: 1000, view: 'below 760 px', http: ['Path', 'Operations', 'Requests', 'Failed', 'Last'], kafka: ['Name', 'Messages', 'Last'] },
        { width: 700, view: 'below 760 px', http: ['Path', 'Operations', 'Requests', 'Failed', 'Last'], kafka: ['Name', 'Messages', 'Last'] },
        { width: 390, view: 'below 480 px', http: ['Path', 'Requests', 'Failed'], kafka: ['Name', 'Messages'] },
    ]

    for (const { width, view, ...columns } of widths) {
        for (const { path, table, key } of [{ ...http, key: 'http' as const }, { ...kafka, key: 'kafka' as const }]) {
            test(`${table} at ${width} px (view ${view}) shows ${columns[key].join(', ')}`, async ({ page }) => {
                await page.setViewportSize({ width, height: 800 })
                await page.goto(path)

                const list = page.getByRole('table', { name: table })
                await expect(list.getByRole('row').nth(1)).toBeVisible()
                await expect(list.getByRole('columnheader')).toHaveText(columns[key])
            })
        }
    }

    test('the methods of a path stand below it where the view has no column for them', async ({ page }) => {
        await page.setViewportSize({ width: 390, height: 800 })
        await page.goto(http.path)

        const row = page.getByRole('table', { name: 'Paths' }).getByRole('row', { name: /\/pet\/\{petId\}/ })
        const methods = row.getByRole('link', { name: /^(GET|POST|DELETE)$/ })
        await expect(methods).toHaveText(['GET', 'POST', 'DELETE'])
        const path = (await row.getByRole('link', { name: '/pet/{petId}' }).boundingBox())!
        const first = (await methods.first().boundingBox())!
        expect(first.y).toBeGreaterThan(path.y + path.height - 1)
    })

    test('the methods have their column and are not repeated below the path in a wide view', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(http.path)

        const row = page.getByRole('table', { name: 'Paths' }).getByRole('row', { name: /\/pet\/\{petId\}/ })
        await expect(row.getByRole('link', { name: /^(GET|POST|DELETE)$/ })).toHaveCount(3)
        await expect(row.locator('.operations-below')).toBeHidden()
    })

    test('a long path wraps and leaves its summary in one line', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(http.path)

        const table = page.getByRole('table', { name: 'Paths' })
        const longPath = table.getByRole('row', { name: /Zorem/ })
        const lines = (cell: Locator) => cell.evaluate(el => {
            const range = document.createRange()
            range.selectNodeContents(el)
            return new Set([...range.getClientRects()].map(rect => Math.round(rect.top))).size
        })
        // "A long path example" stays in one line instead of one word per line
        expect(await lines(longPath.getByRole('cell').nth(2))).toBe(1)
    })

    for (const width of [1400, 1000, 700]) {
        test(`three methods stay in one line at ${width} px`, async ({ page }) => {
            await page.setViewportSize({ width, height: 800 })
            await page.goto(http.path)

            const operations = page.getByRole('table', { name: 'Paths' }).getByRole('row', { name: /\/pet\/\{petId\}/ }).getByRole('cell').nth(1)
            await expect(operations.getByRole('link')).toHaveCount(3)
            expect(await badgeLineCount(operations)).toBe(1)
        })
    }

    test('the time of an update in the Configs tab stays in one line', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(`${http.path}#tab-configs`)

        const update = page.getByRole('table', { name: 'Configs' }).getByRole('row').nth(1).getByRole('cell').nth(2)
        await expect(update).toHaveText(/\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}/)
        const lines = await update.evaluate(el => {
            const range = document.createRange()
            range.selectNodeContents(el)
            return new Set([...range.getClientRects()].map(rect => Math.round(rect.top))).size
        })
        expect(lines).toBe(1)
    })
})
