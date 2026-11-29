import type { Page } from "@playwright/test"
import { expect, test } from "../models/fixture-website"

const page_under_test = '/docs/mqtt/scripting'

async function useLightTheme(page: Page) {
    await page.addInitScript(() => localStorage.setItem('theme', 'light'))
}

// Computed values are resolved by the browser, so the checks work on the minified preview build too.
const style = (page: Page, selector: string, property: string) =>
    page.locator(selector).first().evaluate((el, p) => getComputedStyle(el).getPropertyValue(p), property)
const pixels = async (page: Page, selector: string, property: string) =>
    parseFloat(await style(page, selector, property))

test.describe('Docs page readability', () => {

    test('code blocks keep their lines and scroll', async ({ page }) => {
        await page.goto(page_under_test)

        const pre = '.content .code pre'
        await expect(page.locator(pre).first()).toBeVisible()
        expect(await style(page, pre, 'white-space')).toBe('pre')
        expect(await style(page, pre, 'overflow-x')).toBe('auto')
    })

    test('code blocks use the content width on a phone', async ({ page }) => {
        await page.setViewportSize({ width: 576, height: 900 })
        await page.goto(page_under_test)

        const codeBox = (await page.locator('.content .code').first().boundingBox())!
        const preBox = (await page.locator('.content .code pre').first().boundingBox())!
        // the .code box has 16px padding on each side
        expect(preBox.width, `pre ${preBox.width}px in .code ${codeBox.width}px`).toBeGreaterThanOrEqual(codeBox.width - 40)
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
            const emphasis = await style(page, '.content em', 'color')
            const link = await style(page, '.content a', 'color')
            expect(emphasis).not.toBe(link)
        })

        // Links have no underline, so hovering one changes its color instead.
        test('light theme: link changes color on hover', async ({ page }) => {
            await useLightTheme(page)
            await page.goto(page_under_test)

            await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
            const link = page.locator('.content p a').first()
            await expect(link).toBeVisible()
            const color = await link.evaluate(el => getComputedStyle(el).color)
            await link.hover()
            await expect.poll(() => link.evaluate(el => getComputedStyle(el).color)).not.toBe(color)
        })
    })

    test('headings have a clear hierarchy', async ({ page }) => {
        await page.goto(page_under_test)

        await expect(page.locator('.content h2').first()).toBeVisible()
        const h1 = await pixels(page, '.content h1', 'font-size')
        const h2 = await pixels(page, '.content h2', 'font-size')
        expect(h1, `h1 ${h1}px vs h2 ${h2}px`).toBeGreaterThanOrEqual(1.3 * h2)
        expect(await pixels(page, '.content h2', 'margin-top')).toBeGreaterThanOrEqual(40)
    })
})
