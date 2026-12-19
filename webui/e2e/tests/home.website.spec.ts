import { test, expect } from './models/fixture-website'

test('home overview', async ({ home }) => {
    await home.open()

    await expect(home.heroTitle).toHaveText('The Open-Source Mock API Tool Across Protocols')
    await expect(home.heroDescription).toHaveText(`Mokapi is an open-source, local-first mock API tool to develop and test faster. Simulate complete environments driven by OpenAPI and AsyncAPI specifications without external dependencies. Free, open-source, and fully under your control.`)
})

test('demo animations are muted looping videos with webm and mp4 sources', async ({ home, page }) => {
    await home.open()

    const videos = page.locator('#tab-demo video')
    await expect(videos).toHaveCount(2)

    for (const video of await videos.all()) {
        await expect(video).toHaveAttribute('autoplay', '')
        await expect(video).toHaveAttribute('loop', '')
        await expect(video).toHaveAttribute('playsinline', '')
        await expect(video).toHaveJSProperty('muted', true)
        await expect(video).toHaveAttribute('aria-label', /.+/)
        await expect(video.locator('source')).toHaveCount(2)
        await expect(video.locator('source').nth(0)).toHaveAttribute('type', 'video/webm')
        await expect(video.locator('source').nth(1)).toHaveAttribute('type', 'video/mp4')
    }

    // Chromium pauses autoplaying videos that are outside the viewport and resumes them when visible
    await videos.first().scrollIntoViewIfNeeded()
    await expect(videos.first()).toBeVisible()
    await expect.poll(() => videos.first().evaluate((v: HTMLVideoElement) => v.currentTime)).toBeGreaterThan(0)

    await page.locator('#mock-data').click()
    await videos.nth(1).scrollIntoViewIfNeeded()
    await expect(videos.nth(1)).toBeVisible()
    await expect.poll(() => videos.nth(1).evaluate((v: HTMLVideoElement) => v.currentTime)).toBeGreaterThan(0)
})
