import type { Page } from '@playwright/test'
import { test, expect } from './models/fixture-website'

test.describe('comparison subpage', () => {
    test('/compare/wiremock has the seven sections in order', async ({ page }) => {
        await page.goto('/compare/wiremock')

        await expect(page.getByRole('heading', { level: 1 })).toHaveText('Mokapi vs WireMock')
        await expect(page.locator('main h2')).toHaveText([
            'Short answer',
            'Feature comparison',
            'Migrating from WireMock',
            'Frequently asked questions',
            'More comparisons',
        ])
        await expect(page.locator('main table tbody tr')).toHaveCount(9)
        await expect(page.getByText(/^Last checked: \w+ \d{4}$/)).toBeVisible()
    })

    test('an unknown tool shows the page not found view', async ({ page }) => {
        await page.goto('/compare/foo')

        await expect(page.locator('main .message')).toHaveText('Page not found')
        await expect(page).toHaveTitle('Page not found | Mokapi')
    })
})

test.describe('/compare', () => {
    test('the WireMock card links to its own page', async ({ page }) => {
        await page.goto('/compare')

        await page.locator('#wiremock').getByRole('link', { name: 'Full comparison' }).click()

        await expect(page).toHaveURL(/\/compare\/wiremock$/)
        await expect(page.getByRole('heading', { level: 1 })).toHaveText('Mokapi vs WireMock')
    })

    test('has a Mockoon card', async ({ page }) => {
        await page.goto('/compare')

        await expect(page.locator('#mockoon').getByRole('heading', { level: 2 })).toHaveText('Mokapi vs Mockoon')
    })
})

test('the footer links to /compare', async ({ page }) => {
    await page.goto('/http')

    await page.locator('footer').getByRole('link', { name: 'Compare', exact: true }).click()

    await expect(page).toHaveURL(/\/compare$/)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Mokapi vs Other API Mocking Tools')
})

test.describe('no horizontal overflow', () => {
    // Lists the elements that stick out of the viewport, ignoring content inside a scroll container
    // (code blocks, responsive tables) because those scroll on their own.
    const overflowing = (page: Page) => page.evaluate(() => {
        const viewport = document.documentElement.clientWidth
        const scrolls = (el: Element) => ['auto', 'scroll'].includes(getComputedStyle(el).overflowX)
        const sticksOut: string[] = []
        for (const el of Array.from(document.querySelectorAll('body *'))) {
            const right = el.getBoundingClientRect().right
            if (right <= viewport + 1) continue
            let clipped = false
            for (let p = el.parentElement; p && p !== document.body; p = p.parentElement) {
                if (scrolls(p)) { clipped = true; break }
            }
            if (!clipped) sticksOut.push(`${el.tagName.toLowerCase()}.${el.getAttribute('class') ?? ''} right=${Math.round(right)}`)
        }
        return { viewport, scrollWidth: document.documentElement.scrollWidth, sticksOut: sticksOut.slice(0, 10) }
    })

    for (const width of [375, 800, 1280]) {
        for (const path of ['/compare', ...['microcks', 'mockoon', 'mockserver', 'prism', 'wiremock'].map((tool) => `/compare/${tool}`)]) {
            test(`${path} fits a ${width}px viewport`, async ({ page }) => {
                await page.setViewportSize({ width, height: 800 })
                await page.goto(path)
                await expect(page.getByRole('heading', { level: 1 })).toBeVisible()

                const result = await overflowing(page)
                expect(result.scrollWidth, JSON.stringify(result)).toBeLessThanOrEqual(result.viewport)
                expect(result.sticksOut, JSON.stringify(result)).toEqual([])
            })
        }
    }
})
