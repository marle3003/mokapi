import { test, expect } from '../models/fixture-dashboard'
import type { Page } from '@playwright/test'

const storageKey = 'dashboard-github-star-hint'
const repository = 'https://github.com/marle3003/mokapi'
const title = 'Enjoying Mokapi?'
const message = 'Give me a star on GitHub to let me know!'

// The browser runs on this machine, so its local day is the one of this process.
function localDay(date: Date) {
    const month = String(date.getMonth() + 1).padStart(2, '0')
    const day = String(date.getDate()).padStart(2, '0')
    return `${date.getFullYear()}-${month}-${day}`
}

const today = localDay(new Date())
const earlierDays = ['2020-01-01', '2020-01-02']

// Only on the first load of the tab, so a reload shows what the dashboard saved itself.
async function storeHint(page: Page, value: string) {
    await page.addInitScript(([key, stored]) => {
        if (!sessionStorage.getItem('github-star-hint-initialized')) {
            sessionStorage.setItem('github-star-hint-initialized', 'true')
            localStorage.setItem(key, stored)
        }
    }, [storageKey, value])
}

// Indented, so it differs from what the dashboard writes (compact JSON). That makes the moment visible
// in which the dashboard has processed the day, even when its content stays the same.
async function storeDays(page: Page, days: string[], dismissed = false) {
    await storeHint(page, JSON.stringify({ days, dismissed }, null, 1))
}

function storedHint(page: Page) {
    return page.evaluate(key => localStorage.getItem(key), storageKey)
}

async function makeStoredHintIndented(page: Page) {
    await page.evaluate(key => {
        localStorage.setItem(key, JSON.stringify(JSON.parse(localStorage.getItem(key)!), null, 1))
    }, storageKey)
}

// The toast is rendered from the stored state. Checking that no toast exists is only meaningful once the
// dashboard has recorded the day, otherwise a toast that appears a moment later goes unnoticed.
async function expectDayRecorded(page: Page) {
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeAttached()
    await expect.poll(() => storedHint(page)).toMatch(/^\{"days":\[[^\]]*\],"dismissed":(true|false)\}$/)
}

test.describe('GitHub star hint', () => {
    test.beforeEach(async ({ page }) => {
        // the test must not depend on a connection to GitHub
        await page.context().route('https://github.com/**', route => route.abort())
    })

    test('is not shown on the first day', async ({ page, dashboard }) => {
        await dashboard.open()

        await expectDayRecorded(page)
        await expect(page.getByText(message)).toHaveCount(0)
        expect(JSON.parse((await storedHint(page))!).days).toEqual([today])
    })

    test('is not shown on the second day', async ({ page, dashboard }) => {
        await storeDays(page, earlierDays.slice(0, 1))
        await dashboard.open()

        await expectDayRecorded(page)
        await expect(page.getByText(message)).toHaveCount(0)
    })

    test('is shown on the third day', async ({ page, dashboard }) => {
        await storeDays(page, earlierDays)
        await dashboard.open()

        await expect(page.getByText(title, { exact: true })).toBeVisible()
        await expect(page.getByText(message)).toBeVisible()
        await expect(page.getByRole('link', { name: 'Star on GitHub' })).toBeVisible()
        await expect(page.getByRole('button', { name: 'Dismiss' })).toBeVisible()
    })

    test('does not count a reload on the same day', async ({ page, dashboard }) => {
        await storeDays(page, [earlierDays[0], today])
        await dashboard.open()

        await expectDayRecorded(page)
        await expect(page.getByText(message)).toHaveCount(0)
    })

    test('shows again after a reload without a click', async ({ page, dashboard }) => {
        await storeDays(page, earlierDays)
        await dashboard.open()
        await expect(page.getByText(message)).toBeVisible()

        await page.reload()

        await expect(page.getByText(message)).toBeVisible()
    })

    test('Dismiss hides it for good', async ({ page, dashboard }) => {
        await storeDays(page, earlierDays)
        await dashboard.open()

        await page.getByRole('button', { name: 'Dismiss' }).click()
        await expect(page.getByText(message)).toHaveCount(0)

        await makeStoredHintIndented(page)
        await page.reload()

        await expectDayRecorded(page)
        await expect(page.getByText(message)).toHaveCount(0)
    })

    test('Star on GitHub opens the repository and hides it for good', async ({ page, dashboard }) => {
        const requested: string[] = []
        await page.context().route('https://github.com/**', route => {
            requested.push(route.request().url())
            return route.abort()
        })
        await storeDays(page, earlierDays)
        await dashboard.open()

        const popup = page.context().waitForEvent('page')
        await page.getByRole('link', { name: 'Star on GitHub' }).click()
        await popup

        await expect.poll(() => requested).toContain(repository)
        await expect(page.getByText(message)).toHaveCount(0)

        await makeStoredHintIndented(page)
        await page.reload()

        await expectDayRecorded(page)
        await expect(page.getByText(message)).toHaveCount(0)
    })

    test('makes no request to GitHub while it is shown', async ({ page, dashboard }) => {
        const requested: string[] = []
        page.on('request', request => {
            if (new URL(request.url()).hostname.endsWith('github.com')) {
                requested.push(request.url())
            }
        })
        await storeDays(page, earlierDays)
        await dashboard.open()

        await expect(page.getByText(message)).toBeVisible()
        expect(requested).toEqual([])
    })

    test('is not shown for invalid stored data', async ({ page, dashboard }) => {
        const errors: string[] = []
        page.on('pageerror', error => errors.push(error.message))
        page.on('console', msg => msg.type() === 'error' && errors.push(msg.text()))
        await storeHint(page, '{not json')
        await dashboard.open()

        await expectDayRecorded(page)
        await expect(page.getByText(message)).toHaveCount(0)
        expect(errors).toEqual([])
    })

    // The border must set the toast apart from its own surface, a shadow alone doesn't. A visible border in the
    // dashboard reaches about 1.2 (datatable border on its background in the light theme: 1.22); a white
    // border on the toast in the light theme only reaches 1.09.
    const minBorderContrast = 1.15

    for (const theme of ['light', 'dark']) {
        test(`${theme} theme: border of the toast contrasts with the toast`, async ({ page, dashboard }) => {
            await page.addInitScript(t => localStorage.setItem('theme', t), theme)
            await storeDays(page, earlierDays)
            await dashboard.open()
            await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
            const toast = page.locator('.github-star-toast')
            await expect(toast).toBeVisible()

            const { border, background } = await toast.evaluate(el => {
                const style = getComputedStyle(el)
                return { border: style.borderTopColor, background: style.backgroundColor }
            })

            expect(contrastRatio(border, background), `border ${border} on ${background}`).toBeGreaterThanOrEqual(minBorderContrast)
        })
    }
})

// WCAG relative luminance of a computed "rgb(r, g, b)" color
function luminance(color: string) {
    const [r, g, b] = color.match(/\d+(\.\d+)?/g)!.slice(0, 3).map(Number).map(v => {
        const c = v / 255
        return c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4)
    })
    return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

function contrastRatio(a: string, b: string) {
    const [light, dark] = [luminance(a), luminance(b)].sort((x, y) => y - x)
    return (light + 0.05) / (dark + 0.05)
}
