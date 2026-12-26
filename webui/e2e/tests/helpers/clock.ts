import { expect, type Locator, type Page } from '@playwright/test'

// Stops the installed clock shortly after "now", so only page.clock.runFor() lets timers fire.
// The clock runs on between the two calls. On a slow machine "now + 100" is then in the past and pauseAt fails,
// but it has stopped the clock already, so the next attempt succeeds.
export async function pauseClock(page: Page) {
    await expect(async () => {
        const now = await page.evaluate(() => Date.now())
        await page.clock.pauseAt(now + 100)
    }).toPass({ timeout: 5000 })
}

// Vue skips an event handler when `e._vts <= invoker.attached` (runtime-dom createInvoker). The capture
// handlers of TabbedLayout.vue stamp every click with Date.now() first. An element that was rendered under
// the paused clock was attached at that same frozen time, so its own handler (also a RouterLink) would be
// skipped. One millisecond of clock makes the click later than the attachment.
export async function clickOnPausedClock(target: Locator) {
    await target.waitFor({ state: 'visible' })
    await target.page().clock.runFor(1)
    await target.click()
}
