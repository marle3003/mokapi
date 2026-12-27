import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { HttpStreamLogModel } from '../../models/http'
import { ServiceSidesModel } from '../../models/entry-list'
import { pauseClock } from '../../helpers/clock'

// A Chat API request answered with an SSE stream (e2e/mocks/http.ts). Its messages are events of
// their own, found by the id of the request.
const chatStream = '/dashboard/http/requests/ff000001-0000-4000-8000-000000000001'

const openFeed = '/dashboard/http/requests/ff000004-0000-4000-8000-000000000004'

test.describe('HTTP streamed response', () => {
    test('shows the events of the stream, a click expands one and Raw shows the body', async ({ page }) => {
        await page.goto(chatStream)

        const body = page.getByRole('region', { name: 'Body' })
        await expect(body.getByRole('tab', { name: 'Events' })).toHaveAttribute('aria-selected', 'true')

        const events = body.getByRole('table', { name: 'Events' })
        await expect(events.getByRole('row')).toHaveCount(4)
        await expect(events.getByRole('row').nth(1)).toContainText('[DONE]')
        await expect(events.getByRole('row').nth(2)).toContainText('+102 ms')

        await events.getByRole('row').nth(3).click()
        await expect(events.getByRole('row')).toHaveCount(5)
        await expect(events).toContainText('Retry')
        await expect(events).toContainText('3000')
        await expect(events.getByRole('row').nth(4)).toContainText('"content": "Hello"')

        await body.getByRole('tab', { name: 'Raw' }).click()
        await expect(events).toHaveCount(0)
        await expect(body).toContainText('data: [DONE]')
    })

    test('the Events table gives Data the width the short columns leave over', async ({ page }) => {
        await page.goto(chatStream)

        const events = page.getByRole('table', { name: 'Events' })
        await expect(events.getByRole('row')).toHaveCount(4)
        const widths: Record<string, number> = {}
        for (const name of ['#', 'Offset', 'Event', 'Id', 'Data']) {
            widths[name] = (await events.getByRole('columnheader', { name, exact: true }).boundingBox())!.width
        }
        const others = widths['#'] + widths['Offset'] + widths['Event'] + widths['Id']
        expect(widths['Data']).toBeGreaterThan(others * 2)
    })

    // The open feed gets its second message while the page is open (?refresh=1 reloads every
    // second, the clock stays paused after the page has loaded, so only runFor() reloads).
    test('the Events view of an open feed reloads and shows the new message first', async ({ page }) => {
        const feed = await serveArrivingFeedMessage(page)
        await page.clock.install()
        await page.goto(`${openFeed}?refresh=1`)
        const events = page.getByRole('region', { name: 'Body' }).getByRole('table', { name: 'Events' })
        await expect(events.getByRole('row')).toHaveCount(2)
        await pauseClock(page)

        feed.arrive()
        await page.clock.runFor(1500)

        await expect(events.getByRole('row')).toHaveCount(3)
        await expect(events.getByRole('row').nth(1)).toContainText('order shipped')
        await expect(events.getByRole('row').nth(2)).toContainText('order created')
    })
})

// The messages of the open feed (stream 4) get one more message once `arrive()` was called.
async function serveArrivingFeedMessage(page: Page) {
    let arrived = false
    const shipped = {
        id: 'fa000004-0000-4000-8000-000000000002',
        traits: { namespace: 'http', name: 'Chat API', path: '/notifications', type: 'stream-message', streamId: 'ff000004-0000-4000-8000-000000000004' },
        time: '2023-02-14T12:04:01.000000+01:00',
        data: { index: 2, offset: 1000, data: '{"message":"order shipped"}' },
    }
    await page.route('**/api/events?*', async route => {
        if (!arrived || !decodeURIComponent(route.request().url()).includes('traits[streamId]=ff000004')) {
            return route.fallback()
        }
        const response = await route.fetch()
        const body = await response.json()
        return route.fulfill({ response, json: { ...body, items: [shipped, ...body.items], total: body.total + 1 } })
    })
    return { arrive: () => { arrived = true } }
}

// The four Chat API streams of the mock (e2e/mocks/http.ts), newest first
const cut = 'ff000003-0000-4000-8000-000000000003' // 1200 events sent, the newest 30 kept
const sse = 'ff000001-0000-4000-8000-000000000001'

const chat = '/dashboard/http/services/Chat%20API'
const streamLog = '/dashboard/http/log/Chat%20API/streams'

test.describe('HTTP Streaming tab', () => {
    test('a click on a stream shows its details on the right, the log stays on the left with the row marked', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        const sides = new ServiceSidesModel(page, 'Chat API')
        await page.goto(`${chat}#tab-streaming`)

        await test.step('the hash opens the tab on load', async () => {
            await expect(streams.tab).toHaveAttribute('class', /active/)
            await expect(streams.rows).toHaveCount(4)
        })

        await test.step('a click on a stream selects it instead of leaving the log', async () => {
            // the part Path of a row is inside of its link, so this is also the click on the URL of a stream
            await streams.cell(streams.row(sse), 'Path').click()

            await expect(sides.right.locator('.log-detail-panel')).toBeVisible()
            await expect(streams.panel.element).toContainText('/chat')
            await expect(page).toHaveURL(new RegExp(`/dashboard/http/services/Chat%20API\\?request=${sse}#tab-streaming$`))
            await expect(streams.selectedRow).toHaveCount(1)
            await expect(streams.row(sse)).toHaveAttribute('aria-selected', 'true')
            await expect(streams.rows).toHaveCount(4)
            // the button back is for little room only, the log is beside the panel
            await expect(streams.panel.element.getByRole('button', { name: 'Streaming' })).toBeHidden()
        })
    })

    test('the data of a message in the panel stays on one line', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.goto(`${chat}?request=${cut}#tab-streaming`)

        const data = streams.panel.element.getByRole('table', { name: 'Events' }).locator('td.data').first()
        await expect(data).toContainText('a long answer')
        await expect(data).toHaveCSS('white-space', 'nowrap')
    })

    test('a filter added through Add filter becomes a chip and filters the streams', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.goto(`${chat}#tab-streaming`)

        const popover = await streams.openAddFilter('URL')
        await popover.getByRole('textbox', { name: 'URL' }).fill('/chat')
        await page.keyboard.press('Escape')

        await expect(streams.chips).toHaveCount(1)
        await expect(streams.rows).toHaveCount(2)
    })

    test('Pause shows Paused', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.clock.install()
        await page.goto(`${chat}?refresh=1#tab-streaming`)
        await expect(streams.rows).toHaveCount(4)
        await pauseClock(page)

        await streams.pause.click()

        await expect(streams.paused).toBeVisible()
        await expect(streams.resume).toBeVisible()
    })
})

test.describe('HTTP Streaming tab: Open as tab', () => {
    test('Open as tab replaces the tab with a plain click', async ({ page }) => {
        const { tabs } = layoutLocators(page)
        const streams = new HttpStreamLogModel(page)
        await page.goto(chat)

        await test.step('a click on the tab shows the streams under its hash', async () => {
            await streams.tab.click()

            await expect(page).toHaveURL(/#tab-streaming$/)
            await expect(streams.rows).toHaveCount(4)
        })

        const link = page.getByRole('link', { name: 'Open as tab' })
        await expect(link).toHaveAttribute('href', /\/dashboard\/http\/log\/Chat%20API\/streams$/)

        await link.click()

        await expect(tabs).toHaveText(['Chat API streams'])
        await expect(page).toHaveURL(/\/dashboard\/http\/log\/Chat%20API\/streams$/)
        await expect(streams.rows).toHaveCount(4)
    })

    test('the page keeps its docked panel, with the same two lines per stream', async ({ page }) => {
        const { tabs, breadcrumb } = layoutLocators(page)
        const streams = new HttpStreamLogModel(page)
        await page.goto(streamLog)

        await test.step('the log opens in a tab named after the API', async () => {
            await expect(tabs).toHaveText(['Chat API streams'])
            await expect(streams.rows).toHaveCount(4)
        })
        await test.step('the log tab shows HTTP, the API and Streaming as breadcrumb', async () => {
            await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Chat API', 'Streaming'])
            await expect(breadcrumb.getByRole('link', { name: 'Chat API' })).toHaveAttribute('href', /\/dashboard\/http\/services\/Chat%20API$/)
        })

        await expect(streams.cell(streams.row(sse), 'Kind')).toHaveText('SSE, 3 events')
        await streams.cell(streams.row(sse), 'Time').click()

        await expect(streams.panel.element).toBeVisible()
        await expect(page.locator('.detail-side')).toHaveCount(0)
        await expect(streams.panel.element.locator('.log-detail-back')).toHaveText('Streams')
    })
})
