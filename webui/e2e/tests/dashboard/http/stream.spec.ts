import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { HttpRequestLogModel, HttpStreamLogModel } from '../../models/http'
import { ServiceSidesModel } from '../../models/entry-list'
import { pauseClock } from '../../helpers/clock'

// A Chat API request answered with an SSE stream (e2e/mocks/http.ts). Its messages are events of
// their own, found by the id of the request.
const chatStream = '/dashboard/http/requests/ff000001-0000-4000-8000-000000000001'

const openFeed = '/dashboard/http/requests/ff000004-0000-4000-8000-000000000004'

// 1200 messages were sent, the store kept the newest 30 (one of them truncated)
const evictedStream = '/dashboard/http/requests/ff000003-0000-4000-8000-000000000003'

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

    test('a feed that is still open shows open as duration and the events so far', async ({ page }) => {
        await page.goto(openFeed)

        await expect(page.getByRole('main').getByText('open', { exact: true })).toBeVisible()
        const events = page.getByRole('region', { name: 'Body' }).getByRole('table', { name: 'Events' })
        await expect(events.getByRole('row')).toHaveCount(2)
        await expect(events).toContainText('order created')
    })

    test('a long stream is paged, page 2 shows the older messages', async ({ page }) => {
        await page.goto(evictedStream)

        const body = page.getByRole('region', { name: 'Body' })
        const events = body.getByRole('table', { name: 'Events' })
        await expect(events.getByRole('row')).toHaveCount(26)
        await expect(events.getByRole('row').nth(1).getByRole('cell').first()).toHaveText('1200')
        await expect(events.getByRole('row').nth(25).getByRole('cell').first()).toHaveText('1176')
        await expect(body).toContainText('Showing 25 of 30')

        await body.getByLabel('Next').click()

        await expect(events.getByRole('row')).toHaveCount(6)
        await expect(events.getByRole('row').nth(1).getByRole('cell').first()).toHaveText('1175')
        await expect(events.getByRole('row').nth(5).getByRole('cell').first()).toHaveText('1171')
    })

    test('Oldest first starts with the oldest kept message, page 2 continues forward, the choice stays after a reload', async ({ page }) => {
        await page.goto(evictedStream)

        const body = page.getByRole('region', { name: 'Body' })
        const events = body.getByRole('table', { name: 'Events' })
        const firstCell = (row: number) => events.getByRole('row').nth(row).getByRole('cell').first()
        await expect(body.getByLabel('Order')).toHaveValue('newest')

        await body.getByLabel('Order').selectOption('Oldest first')

        await expect(events.getByRole('row')).toHaveCount(26)
        await expect(firstCell(1)).toHaveText('1171')
        await expect(firstCell(25)).toHaveText('1195')
        await expect(body).toContainText('1200 events sent, the oldest 1170 are no longer kept')

        await body.getByLabel('Next').click()

        await expect(events.getByRole('row')).toHaveCount(6)
        await expect(firstCell(1)).toHaveText('1196')
        await expect(firstCell(5)).toHaveText('1200')

        await page.reload()

        await expect(body.getByLabel('Order')).toHaveValue('oldest')
        await expect(body.getByLabel('Order')).toContainText('Oldest first')
        await expect(firstCell(1)).toHaveText('1171')
    })

    test('says how many of the oldest messages are no longer kept', async ({ page }) => {
        await page.goto(evictedStream)

        const body = page.getByRole('region', { name: 'Body' })
        await expect(body).toContainText('1200 events sent, the oldest 1170 are no longer kept')

        await page.goto(chatStream)

        await expect(page.getByRole('region', { name: 'Body' }).getByRole('table', { name: 'Events' })).toBeVisible()
        await expect(page.getByText('no longer kept')).toHaveCount(0)
    })

    test('marks a message that was cut at 1 MiB', async ({ page }) => {
        await page.goto(evictedStream)

        const events = page.getByRole('region', { name: 'Body' }).getByRole('table', { name: 'Events' })
        await expect(events.getByText('truncated')).toHaveCount(1)
        await expect(events.getByRole('row').filter({ hasText: 'truncated' })).toContainText('1185')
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

test.describe('HTTP request log: stream label', () => {
    const chatRequests = '/dashboard/http/services/Chat%20API#tab-requests'

    test('the Requests tab marks every stream of the Chat API', async ({ page }) => {
        await page.goto(chatRequests)

        const log = new HttpRequestLogModel(page)
        await expect(log.rows).toHaveCount(4)
        for (const row of await log.rows.all()) {
            await expect(log.cell(row, 'Request').locator('.request-flag')).toHaveText('stream')
        }
    })

    test('the log of an endpoint marks its streams', async ({ page }) => {
        await page.goto('/dashboard/http/services/Chat%20API/paths/chat')

        const log = new HttpRequestLogModel(page, 'Requests for GET')
        await expect(log.rows).toHaveCount(1)
        await expect(log.cell(log.rows.first(), 'Request').locator('.request-flag')).toHaveText('stream')
    })

    test('the log of all APIs marks the streams of the Chat API', async ({ page }) => {
        await page.goto('/dashboard/http/log')

        const log = new HttpRequestLogModel(page)
        const popover = await log.openAddFilter('API Name')
        await popover.getByRole('combobox', { name: 'API Name' }).selectOption('Chat API')
        await page.keyboard.press('Escape')

        await expect(log.rows).toHaveCount(4)
        await expect(log.table.locator('.request-flag').filter({ hasText: 'stream' })).toHaveCount(4)
    })

    test('a stream opened from the Requests tab shows its events in the panel', async ({ page }) => {
        const log = new HttpRequestLogModel(page)
        await page.goto('/dashboard/http/services/Chat%20API?request=ff000001-0000-4000-8000-000000000001#tab-requests')

        await expect(log.panel.element).toBeVisible()
        await expect(log.panel.element.getByRole('table', { name: 'Events' }).getByRole('row')).toHaveCount(4)
    })

    test('requests that are not streams have no label', async ({ page }) => {
        await page.goto('/dashboard/http/services/Books%20API#tab-requests')

        const log = new HttpRequestLogModel(page)
        await expect(log.rows).not.toHaveCount(0)
        await expect(log.table.locator('.request-flag').filter({ hasText: 'stream' })).toHaveCount(0)
    })
})

// The four Chat API streams of the mock (e2e/mocks/http.ts), newest first
const feed = 'ff000004-0000-4000-8000-000000000004' // open feed, 1 event
const cut = 'ff000003-0000-4000-8000-000000000003' // 1200 events sent, the newest 30 kept
const ndjson = 'ff000002-0000-4000-8000-000000000002'
const sse = 'ff000001-0000-4000-8000-000000000001'

const chat = '/dashboard/http/services/Chat%20API'
const streamLog = '/dashboard/http/log/Chat%20API/streams'

test.describe('HTTP Streaming tab', () => {
    test('an API with streaming operations has a Streaming tab between Requests and Servers, one without has none', async ({ page }) => {
        const { tab } = new HttpStreamLogModel(page)
        await page.goto(chat)

        await expect(page.getByRole('tab')).toHaveText(['Paths 4', 'Requests', 'Streaming', 'Servers', 'Configs'])

        await page.goto('/dashboard/http/services/Books%20API')

        await expect(page.getByRole('tab', { name: 'Paths' })).toBeVisible()
        await expect(tab).toHaveCount(0)
    })

    test('the tab is selected by its hash and lists the streams with format, events, size and duration', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.goto(chat)

        await streams.tab.click()

        await expect(page).toHaveURL(/#tab-streaming$/)
        await expect(streams.rows).toHaveCount(4)
        await expect(streams.rows).toHaveText([/notifications/, /chat\/cut/, /logs/, /\/chat/])
        const [first, second, third, fourth] = [streams.row(feed), streams.row(cut), streams.row(ndjson), streams.row(sse)]
        await expect(streams.cell(first, 'Method')).toHaveText('GET')
        await expect(streams.cell(first, 'Path')).toHaveText('/notifications')
        await expect(streams.cell(first, 'Kind')).toHaveText('SSE, 1 event, open')
        await expect(streams.cell(first, 'Status')).toHaveText('200')
        await expect(streams.cell(first, 'Duration')).toHaveText('')
        await expect(streams.cell(second, 'Kind')).toHaveText('SSE, 1200 events')
        await expect(streams.cell(third, 'Kind')).toHaveText('JSONL, 2 events')
        await expect(streams.cell(third, 'Duration')).toHaveText('305 ms')
        await expect(streams.cell(fourth, 'Kind')).toHaveText('SSE, 3 events')
    })

    test('the hash opens the tab on load', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.goto(`${chat}#tab-streaming`)

        await expect(streams.tab).toHaveAttribute('class', /active/)
        await expect(streams.rows).toHaveCount(4)
    })

    test('the log is only shown while the tab is active', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.goto(`${chat}#tab-streaming`)
        await expect(streams.rows).toHaveCount(4)

        await page.getByRole('tab', { name: 'Paths' }).click()

        await expect(streams.log).toHaveCount(0)
    })

    test('a click on a stream shows its details on the right, the log stays on the left with the row marked', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        const sides = new ServiceSidesModel(page, 'Chat API')
        await page.goto(`${chat}#tab-streaming`)

        await streams.cell(streams.row(sse), 'Path').click()

        await expect(sides.right.locator('.log-detail-panel')).toBeVisible()
        await expect(streams.panel.element).toContainText('/chat')
        await expect(page).toHaveURL(new RegExp(`\\?request=${sse}#tab-streaming$`))
        await expect(streams.row(sse)).toHaveAttribute('aria-selected', 'true')
        await expect(streams.rows).toHaveCount(4)
        // the button back is for little room only, the log is beside the panel
        await expect(streams.panel.element.getByRole('button', { name: 'Streaming' })).toBeHidden()
    })

    test('Escape closes the details and shows the overview of the service again', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        const sides = new ServiceSidesModel(page, 'Chat API')
        await page.goto(`${chat}?request=${sse}#tab-streaming`)
        await expect(streams.panel.element).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(page).toHaveURL(/#tab-streaming$/)
        await expect(streams.panel.element).toHaveCount(0)
        await expect(sides.right).toHaveAccessibleName('Overview')
    })

    test('the address opens the panel of a stream, another tab closes it', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.goto(`${chat}?request=${sse}#tab-streaming`)
        await expect(streams.panel.element).toBeVisible()
        await expect(streams.row(sse)).toHaveAttribute('aria-selected', 'true')

        await page.getByRole('tab', { name: 'Paths' }).click()

        await expect(streams.panel.element).toHaveCount(0)
    })

    test('the data of a message in the panel stays on one line', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.goto(`${chat}?request=${cut}#tab-streaming`)

        const data = streams.panel.element.getByRole('table', { name: 'Events' }).locator('td.data').first()
        await expect(data).toContainText('a long answer')
        await expect(data).toHaveCSS('white-space', 'nowrap')
    })

    test('a click on the URL of a stream selects it instead of leaving the log', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.goto(`${chat}#tab-streaming`)

        await streams.row(sse).getByRole('link').click()

        await expect(page).toHaveURL(new RegExp(`/dashboard/http/services/Chat%20API\\?request=${sse}#tab-streaming$`))
        await expect(streams.selectedRow).toHaveCount(1)
        await expect(streams.row(sse)).toHaveAttribute('aria-selected', 'true')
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

test.describe('HTTP Streaming tab: little room', () => {
    // the area right of the sidebar has 700 px: one side only
    test.use({ viewport: { width: 700 + 56 + 280, height: 800 } })

    test('the details fill the width, the button back names the tab and leads to the log', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.goto(`${chat}?request=${sse}#tab-streaming`)
        const back = streams.panel.element.getByRole('button', { name: 'Streaming' })
        await expect(back).toBeVisible()

        await back.click()

        await expect(page).toHaveURL(/#tab-streaming$/)
        await expect(streams.panel.element).toHaveCount(0)
        await expect(streams.rows).toHaveCount(4)
    })
})

test.describe('HTTP Streaming tab: Open as tab', () => {
    test('the log opens in a tab named after the API', async ({ page }) => {
        const { tabs } = layoutLocators(page)
        const streams = new HttpStreamLogModel(page)
        await page.goto(streamLog)

        await expect(tabs).toHaveText(['Chat API streams'])
        await expect(streams.rows).toHaveCount(4)
    })

    test('Open as tab replaces the tab with a plain click', async ({ page }) => {
        const { tabs } = layoutLocators(page)
        const streams = new HttpStreamLogModel(page)
        await page.goto(`${chat}#tab-streaming`)
        await expect(streams.rows).toHaveCount(4)
        const link = page.getByRole('link', { name: 'Open as tab' })
        await expect(link).toHaveAttribute('href', /\/dashboard\/http\/log\/Chat%20API\/streams$/)

        await link.click()

        await expect(tabs).toHaveText(['Chat API streams'])
        await expect(page).toHaveURL(/\/dashboard\/http\/log\/Chat%20API\/streams$/)
        await expect(streams.rows).toHaveCount(4)
    })

    test('the page keeps its docked panel, with the same two lines per stream', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.goto(streamLog)

        await expect(streams.cell(streams.row(sse), 'Kind')).toHaveText('SSE, 3 events')
        await streams.cell(streams.row(sse), 'Time').click()

        await expect(streams.panel.element).toBeVisible()
        await expect(page.locator('.detail-side')).toHaveCount(0)
        await expect(streams.panel.element.locator('.log-detail-back')).toHaveText('Streams')
    })

    test('the log tab shows HTTP, the API and Streaming as breadcrumb', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(streamLog)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Chat API', 'Streaming'])
        await expect(breadcrumb.getByRole('link', { name: 'Chat API' })).toHaveAttribute('href', /\/dashboard\/http\/services\/Chat%20API$/)
    })
})
