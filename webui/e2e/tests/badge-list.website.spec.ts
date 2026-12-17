import { test, expect } from './models/fixture-website'
import type { Page } from '@playwright/test'

async function badgeLefts(page: Page) {
    return page.locator('.hero-title .badge-list .badge').evaluateAll(
        (badges) => badges.map((b) => ({ left: b.getBoundingClientRect().left, top: Math.round(b.getBoundingClientRect().top) }))
    )
}

async function h1ContentLeft(page: Page) {
    return page.locator('main.home h1').first().evaluate((h1) =>
        h1.getBoundingClientRect().left + parseFloat(getComputedStyle(h1).paddingLeft)
    )
}

for (const path of ['/home', '/http', '/kafka', '/mqtt', '/websocket', '/ldap', '/mail']) {
    test(`protocol badges keep the left gutter of the heading when they wrap on ${path}`, async ({ page }) => {
        await page.setViewportSize({ width: 375, height: 800 })
        await page.goto(path)

        const badges = await badgeLefts(page)
        const rows = new Set(badges.map((b) => b.top))
        expect(rows.size, 'badges should wrap to a second line at 375px').toBeGreaterThan(1)

        const gutter = await h1ContentLeft(page)
        for (const badge of badges) {
            expect(badge.left).toBeGreaterThanOrEqual(gutter - 1)
        }
    })
}

test('protocol badges stay on one row, aligned with the heading, on desktop', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.goto('/home')

    const badges = await badgeLefts(page)
    expect(new Set(badges.map((b) => b.top)).size).toBe(1)
    expect(badges[0].left).toBeCloseTo(await h1ContentLeft(page), 0)
})
