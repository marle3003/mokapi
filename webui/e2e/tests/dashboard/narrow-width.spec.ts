import { test, expect } from '../models/fixture-dashboard'
import type { Page } from '@playwright/test'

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

// Only the new layout: the Classic view still overflows (bare tables in cards) and is going away.
test.use({ layout: 'new' })

test.describe('Dashboard on a narrow window', () => {
    for (const width of [768, 375]) {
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
