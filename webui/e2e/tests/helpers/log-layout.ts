import { expect, type Locator, type Page } from '@playwright/test'

// Helpers for the layout tests of the logs.

export const boxOf = async (locator: Locator) => (await locator.boundingBox())!

// the element that scrolls the dashboard
export const dashboardView = (page: Page) => page.locator('.dashboard-view')

export async function expectNoHorizontalScrolling(page: Page) {
    const widths = await dashboardView(page).evaluate(el => [el.scrollWidth, el.clientWidth])
    expect(widths[0]).toBeLessThanOrEqual(widths[1]!)
}

// A log adapts to the width of its place rather than of the window, and the panel covers the view below
// 860 px for list and panel together, so a test sets the width of the body of the dashboard to that of the
// view without its padding.
export async function setLogWidth(page: Page, width: number) {
    const padding = await dashboardView(page).evaluate(el => {
        const style = getComputedStyle(el)
        return parseFloat(style.paddingLeft) + parseFloat(style.paddingRight)
    })
    await page.addStyleTag({ content: `.dashboard-body { align-self: flex-start !important; width: ${width + padding}px !important; }` })
}

// How the status of a row is laid out. A status such as "EntryAlreadyExists" may wrap between its
// words, so a word must not be broken and nothing cut off.
export const statusLayout = (cell: Locator) => cell.evaluate(el => {
    const words = [...el.childNodes].filter(n => n.nodeType === Node.TEXT_NODE && n.textContent!.trim())
    const rects = words.map(word => {
        const range = document.createRange()
        range.selectNodeContents(word)
        return [...range.getClientRects()]
    })
    return {
        brokenWords: rects.filter(r => new Set(r.map(x => Math.round(x.top))).size > 1).length,
        lines: new Set(rects.flat().map(x => Math.round(x.top))).size,
        cutOff: el.scrollWidth > el.clientWidth,
    }
})

export const isCutOff = (locator: Locator) => locator.evaluate(el => el.scrollWidth > el.clientWidth)

// The list answers with the events of the mock after `patch` has changed them. The request that
// counts the failed ones gets a single item.
export async function patchList(page: Page, patch: (items: ServiceEvent[]) => void) {
    await page.route('**/api/events?*', async route => {
        const result = await (await route.fetch()).json()
        patch(result.items)
        await route.fulfill({ json: result })
    })
}
