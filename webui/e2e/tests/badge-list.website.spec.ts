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

async function apiTypeBadges(page: Page) {
    return page.locator('[aria-label="API type navigation"] .badge').evaluateAll((badges) =>
        badges.map((b) => {
            const box = b.getBoundingClientRect()
            const range = document.createRange()
            range.selectNodeContents(b)
            const text = range.getBoundingClientRect()
            return {
                label: b.textContent?.trim() ?? '',
                selected: b.closest('a')?.getAttribute('aria-current') === 'page',
                height: box.height,
                textOffset: text.top - box.top,
            }
        })
    )
}

const apiTypes = [
    { path: '/http', label: 'HTTP' },
    { path: '/kafka', label: 'Kafka' },
    { path: '/mqtt', label: 'MQTT' },
    { path: '/websocket', label: 'WebSocket' },
    { path: '/ldap', label: 'LDAP' },
    { path: '/mail', label: 'Email' },
]

for (const { path, label } of apiTypes) {
    test(`API type links are named by their visible text and the current one is marked on ${path}`, async ({ page }) => {
        await page.goto(path)

        const nav = page.getByRole('navigation', { name: 'API type navigation' })
        for (const type of apiTypes) {
            const link = nav.getByRole('link', { name: type.label, exact: true })
            await expect(link).toBeVisible()
            await expect(link).toHaveAttribute('href', type.path)
            if (type.label === label) {
                await expect(link).toHaveAttribute('aria-current', 'page')
            } else {
                await expect(link).not.toHaveAttribute('aria-current', 'page')
            }
        }
    })
}

for (const { path } of apiTypes) {
    for (const width of [1280, 375]) {
        test(`selected API type badge has the size and text alignment of the others on ${path} at ${width}px`, async ({ page }) => {
            await page.setViewportSize({ width, height: 800 })
            await page.goto(path)

            const badges = await apiTypeBadges(page)
            const selected = badges.find((b) => b.selected)!
            expect(selected, 'one badge is marked aria-current').toBeDefined()

            for (const other of badges.filter((b) => !b.selected)) {
                expect(selected.height, `height of ${selected.label} vs ${other.label}`).toBeCloseTo(other.height, 0)
                expect(selected.textOffset, `text offset of ${selected.label} vs ${other.label}`).toBeCloseTo(other.textOffset, 0)
            }
        })
    }
}

const protocolLinks = [
    { href: '/http', label: 'HTTP' },
    { href: '/kafka', label: 'Kafka' },
    { href: '/mqtt', label: 'MQTT' },
    { href: '/websocket', label: 'WebSocket' },
    { href: '/ldap', label: 'LDAP' },
    { href: '/mail', label: 'SMTP / IMAP' },
]

test('supported protocol links on /home are named by their visible text', async ({ page }) => {
    await page.goto('/home')

    const nav = page.getByRole('navigation', { name: 'Supported protocols', exact: true })
    for (const { href, label } of protocolLinks) {
        const link = nav.getByRole('link', { name: label, exact: true })
        await expect(link).toBeVisible()
        await expect(link).toHaveAttribute('href', href)
    }
    await expect(nav.locator('.badge[aria-label]')).toHaveCount(0)
})

test('supported protocols on /home are a named navigation landmark', async ({ page }) => {
    await page.goto('/home')

    const nav = page.getByRole('navigation', { name: 'Supported protocols', exact: true })
    await expect(nav).toBeVisible()
    await expect(nav.getByRole('link')).toHaveCount(protocolLinks.length)
    await expect(page.locator('.hero-title [role="list"]')).toHaveCount(0)
})
