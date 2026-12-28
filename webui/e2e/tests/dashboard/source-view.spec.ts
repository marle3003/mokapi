import { test, expect } from '../models/fixture-dashboard'
import type { Page } from 'playwright/test'

// The response of this request (e2e/mocks/http.ts, `eventsById`) has 150 lines in a source view with a maximum height
const longBodyPage = '/dashboard/http/requests/c0ffee00-0000-4000-8000-000000000001'

// ace is a global of the dashboard page; page.evaluate runs in the browser
declare const ace: {
    edit(id: string | null): {
        session: { getMarkers(): Record<string, { clazz: string, range: { start: { row: number }, end: { row: number } } }> }
    }
}

// The config foo.json is the long JSON of the Swagger Petstore (e2e/mocks/http.ts, `configs`). The Configs view shows a file
// as it is, this one in one line, so the tests of line numbers serve it formatted (see `beforeEach`).
const configId = 'b6fea8ac-56c7-4e73-a9c0-6887640bdca8'
const configPath = `/dashboard/config/${configId}`

function sourceView(page: Page) {
    const content = page.getByRole('region', { name: 'Source' }).getByRole('region', { name: 'Content' })
    return {
        content,
        gutterCell: (line: number) => content.locator('.ace_gutter-cell').getByText(String(line), { exact: true }),
        // the rows (0-based) of the line marker set by a selection through the URL hash
        async markedRows() {
            const id = await content.locator('.ace_editor').getAttribute('id')
            return page.evaluate((id) => {
                const markers = Object.values(ace.edit(id).session.getMarkers()).filter(m => m.clazz === 'marker')
                return markers.map(m => [m.range.start.row, m.range.end.row])
            }, id)
        }
    }
}

test.describe('Source view: search', () => {
    test('Ctrl+F opens the search box of the editor', async ({ page }) => {
        await page.goto(configPath)
        const { content } = sourceView(page)
        await content.locator('.ace_content').click()

        await page.keyboard.press('ControlOrMeta+f')

        await expect(content.locator('.ace_search')).toBeVisible()
    })
})

test.describe('Source view: line selection through the URL hash', () => {
    test.beforeEach(async ({ page }) => {
        await page.route(`**/api/configs/${configId}/data`, async route => {
            const response = await route.fetch()
            await route.fulfill({ response, body: JSON.stringify(await response.json(), null, 2) })
        })
    })

    test('opening #L120 scrolls the selected line into view', async ({ page }) => {
        await page.goto(`${configPath}#L120`)
        const { gutterCell, markedRows } = sourceView(page)

        await expect(gutterCell(120)).toBeAttached()
        expect(await markedRows()).toEqual([[119, 119]])
        await expect(gutterCell(120)).toBeInViewport()
    })

    test('opening a range #L120:L125 marks it and scrolls its first line into view', async ({ page }) => {
        await page.goto(`${configPath}#L120:L125`)
        const { gutterCell, markedRows } = sourceView(page)

        await expect(gutterCell(120)).toBeAttached()
        expect(await markedRows()).toEqual([[119, 124]])
        await expect(gutterCell(120)).toBeInViewport()
    })

    test('opening #L120 scrolls inside a source view with a maximum height', async ({ page }) => {
        await page.goto(`${longBodyPage}#L120`)
        const { gutterCell } = sourceView(page)

        await expect(gutterCell(120)).toBeInViewport()
    })

    test('opening #L5, a line already visible, does not scroll the page', async ({ page }) => {
        await page.goto(`${configPath}#L5`)
        const { content, gutterCell, markedRows } = sourceView(page)

        // the marker is drawn in the same render after which the line would be revealed
        await expect(content.locator('.ace_marker-layer .marker')).toBeAttached()
        expect(await markedRows()).toEqual([[4, 4]])
        await expect(gutterCell(1)).toBeInViewport()
        expect(await page.getByRole('region', { name: 'Config', exact: true }).locator('.detail-scroll').evaluate(el => el.scrollTop)).toBe(0)
    })

    test('shift-click on a line selects the range from line 1', async ({ page }) => {
        await page.goto(configPath)
        const { gutterCell } = sourceView(page)

        await gutterCell(1).click()
        await expect(page).toHaveURL(/#L1$/)
        await gutterCell(4).click({ modifiers: ['Shift'] })

        await expect(page).toHaveURL(/#L1:L4$/)
    })

    test('shift-click upwards to line 1 selects the same range', async ({ page }) => {
        await page.goto(configPath)
        const { gutterCell } = sourceView(page)

        await gutterCell(4).click()
        await expect(page).toHaveURL(/#L4$/)
        await gutterCell(1).click({ modifiers: ['Shift'] })

        await expect(page).toHaveURL(/#L1:L4$/)
    })
})
