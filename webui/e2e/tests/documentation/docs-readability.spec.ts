import type { Page } from "@playwright/test"
import { expect, test } from "../models/fixture-website"

const page_under_test = '/docs/mqtt/scripting'

async function useLightTheme(page: Page) {
    await page.addInitScript(() => localStorage.setItem('theme', 'light'))
}

// Computed values are resolved by the browser, so the checks work on the minified preview build too.
// Hydration replaces the children of .content shortly after load, so a value read once can come from a
// detached element (empty string or NaN). Read these helpers inside expect.poll, or use toHaveCSS.
const style = (page: Page, selector: string, property: string) =>
    page.locator(selector).first().evaluate((el, p) => getComputedStyle(el).getPropertyValue(p), property)
const pixels = async (page: Page, selector: string, property: string) =>
    parseFloat(await style(page, selector, property))

test.describe('Docs page readability', () => {

    test('code blocks keep their lines and scroll', async ({ page }) => {
        await page.goto(page_under_test)

        const pre = '.content .code pre'
        await expect(page.locator(pre).first()).toBeVisible()
        await expect(page.locator(pre).first()).toHaveCSS('white-space', 'pre')
        await expect(page.locator(pre).first()).toHaveCSS('overflow-x', 'auto')
    })

    test('code blocks use the content width on a phone', async ({ page }) => {
        await page.setViewportSize({ width: 576, height: 900 })
        await page.goto(page_under_test)

        // the .code box has 16px padding on each side
        await expect.poll(async () => {
            const codeBox = await page.locator('.content .code').first().boundingBox()
            const preBox = await page.locator('.content .code pre').first().boundingBox()
            return codeBox && preBox ? codeBox.width - preBox.width : undefined
        }, { message: 'pre must use the width of .code' }).toBeLessThanOrEqual(40)
    })

    test('content uses the full width when the sidebar is hidden', async ({ page }) => {
        await page.setViewportSize({ width: 700, height: 900 })
        await page.goto(page_under_test)

        await expect(page.locator('aside.sidebar')).toBeHidden()
        const box = (await page.locator('.doc-main').boundingBox())!
        expect(box.x).toBeLessThan(32)
    })

    test.describe('inline code differs from links', () => {
        // /docs/mqtt/scripting has no emphasis, /docs/welcome has both emphasis and links.
        test('light theme: emphasis does not look like a link', async ({ page }) => {
            await useLightTheme(page)
            await page.goto('/docs/welcome')

            await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
            await expect(page.locator('.content em').first()).toBeVisible()
            await expect(page.locator('.content a').first()).toBeVisible()
            await expect.poll(async () => {
                const emphasis = await style(page, '.content em', 'color')
                const link = await style(page, '.content a', 'color')
                return emphasis !== '' && link !== '' && emphasis !== link
            }, { message: 'emphasis and link must have different colors' }).toBe(true)
        })

        // Links have no underline, so hovering one changes its color instead.
        test('light theme: link changes color on hover', async ({ page }) => {
            await useLightTheme(page)
            await page.goto(page_under_test)

            await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
            const link = page.locator('.content p a').first()
            await expect(link).toBeVisible()
            const color = () => link.evaluate(el => getComputedStyle(el).color)
            let atRest = ''
            await expect.poll(async () => (atRest = await color())).not.toBe('')
            await link.hover()
            await expect.poll(async () => {
                const hovered = await color()
                return hovered !== '' && hovered !== atRest
            }, { message: 'link must change color on hover' }).toBe(true)
        })
    })

    test('headings have a clear hierarchy', async ({ page }) => {
        await page.goto(page_under_test)

        await expect(page.locator('.content h2').first()).toBeVisible()
        await expect.poll(async () => {
            const h1 = await pixels(page, '.content h1', 'font-size')
            const h2 = await pixels(page, '.content h2', 'font-size')
            return h1 / h2
        }, { message: 'h1 must be at least 1.3 times as large as h2' }).toBeGreaterThanOrEqual(1.3)
        await expect.poll(() => pixels(page, '.content h2', 'margin-top')).toBeGreaterThanOrEqual(40)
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
            for (const path of ['/docs/get-started/test-data', '/docs/get-started/dashboard', '/resources/blogs/acceptance-testing']) {
                test(`${path} fits a ${width}px viewport`, async ({ page }, testInfo) => {
                    test.skip(path.startsWith('/resources') && testInfo.project.name === 'dashboard', 'the dashboard build has no resources pages')
                    await page.setViewportSize({ width, height: 800 })
                    await page.goto(path)
                    await expect(page.locator('.content h1')).toBeVisible()

                    const result = await overflowing(page)
                    expect(result.scrollWidth, JSON.stringify(result)).toBeLessThanOrEqual(result.viewport)
                    expect(result.sticksOut, JSON.stringify(result)).toEqual([])
                })
            }
        }
    })
})
