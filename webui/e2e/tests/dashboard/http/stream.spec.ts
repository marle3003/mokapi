import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { HttpRequestLogModel, HttpStreamLogModel } from '../../models/http'
import { pauseClock } from '../../helpers/clock'

// A Chat API request answered with an SSE stream (e2e/mocks/http.ts). The response has `events`.
const chatStream = '/dashboard/http/requests/ff000001-0000-4000-8000-000000000001'

const openFeed = '/dashboard/http/requests/ff000004-0000-4000-8000-000000000004'

test.describe('HTTP streamed response', () => {
    test('shows the events of the stream, a click expands one and Raw shows the body', async ({ page }) => {
        await page.goto(chatStream)

        const response = page.getByRole('region', { name: 'Response' })
        await expect(response.getByRole('tab', { name: 'Events' })).toHaveAttribute('aria-selected', 'true')

        const events = response.getByRole('table', { name: 'Events' })
        await expect(events.getByRole('row')).toHaveCount(4)
        await expect(events.getByRole('row').nth(2)).toContainText('+102 ms')

        await events.getByRole('row').nth(1).click()
        await expect(events.getByRole('row')).toHaveCount(5)
        await expect(events).toContainText('Retry')
        await expect(events).toContainText('3000')
        await expect(events.getByRole('row').nth(2)).toContainText('"content": "Hello"')

        await response.getByRole('tab', { name: 'Raw' }).click()
        await expect(events).toHaveCount(0)
        await expect(response).toContainText('data: [DONE]')
    })

    test('a feed that is still open shows open as duration and the events so far', async ({ page }) => {
        await page.goto(openFeed)

        await expect(page.getByRole('main').getByText('open', { exact: true })).toBeVisible()
        const events = page.getByRole('region', { name: 'Response' }).getByRole('table', { name: 'Events' })
        await expect(events.getByRole('row')).toHaveCount(2)
        await expect(events).toContainText('order created')
    })
})

test.describe('HTTP request log: stream badge', () => {
    const chatRequests = '/dashboard/http/services/Chat%20API#tab-requests'

    test('the Requests tab marks every stream of the Chat API', async ({ page }) => {
        await page.goto(chatRequests)

        const log = new HttpRequestLogModel(page)
        await expect(log.rows).toHaveCount(4)
        for (const row of await log.rows.all()) {
            await expect(log.cell(row, 'Method').locator('.badge.stream')).toHaveText('stream')
        }
    })

    test('the log of an endpoint marks its streams', async ({ page }) => {
        await page.goto('/dashboard/http/services/Chat%20API/paths/chat')

        const log = new HttpRequestLogModel(page)
        await expect(log.rows).toHaveCount(1)
        await expect(log.cell(log.rows.first(), 'Method').locator('.badge.stream')).toHaveText('stream')
    })

    test('the log of all APIs marks the streams of the Chat API', async ({ page }) => {
        await page.goto('/dashboard/http/log')

        const log = new HttpRequestLogModel(page)
        const popover = await log.openAddFilter('API Name')
        await popover.getByRole('combobox', { name: 'API Name' }).selectOption('Chat API')
        await page.keyboard.press('Escape')

        await expect(log.rows).toHaveCount(4)
        await expect(log.table.locator('.badge.stream')).toHaveCount(4)
    })

    test('requests that are not streams have no badge', async ({ page }) => {
        await page.goto('/dashboard/http/services/Books%20API#tab-requests')

        const log = new HttpRequestLogModel(page)
        await expect(log.rows).not.toHaveCount(0)
        await expect(log.table.locator('.badge.stream')).toHaveCount(0)
    })
})

// The four Chat API streams of the mock (e2e/mocks/http.ts), newest first
const feed = 'ff000004-0000-4000-8000-000000000004' // open feed, 1 event
const cut = 'ff000003-0000-4000-8000-000000000003' // cut off, 2 events logged
const ndjson = 'ff000002-0000-4000-8000-000000000002'
const sse = 'ff000001-0000-4000-8000-000000000001'

const chat = '/dashboard/http/services/Chat%20API'
const streamLog = '/dashboard/http/log/Chat%20API/streams'

test.describe('HTTP Streaming tab', () => {
    test('an API with streaming operations has a Streaming tab between Requests and Servers, one without has none', async ({ page }) => {
        const { tab } = new HttpStreamLogModel(page)
        await page.goto(chat)

        await expect(page.getByRole('tab')).toHaveText(['Paths', 'Requests', 'Streaming', 'Servers', 'Configs'])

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
        await expect(streams.cell(first, 'Format')).toHaveText('SSE')
        await expect(streams.cell(first, 'Events')).toHaveText('1')
        await expect(streams.cell(first, 'Duration')).toHaveText('open')
        await expect(streams.cell(second, 'Events')).toHaveText('2+')
        await expect(streams.cell(second, 'Events')).toHaveAttribute('title', 'Stream cut off at 1 MiB, later events are not logged')
        await expect(streams.cell(second, 'Size')).toHaveText('1.05 MB')
        await expect(streams.cell(third, 'Format')).toHaveText('JSONL')
        await expect(streams.cell(third, 'Size')).toHaveText('71 B')
        await expect(streams.cell(fourth, 'Events')).toHaveText('3')
        await expect(streams.cell(fourth, 'Events')).not.toHaveAttribute('title')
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

    test('a click on a stream opens its details beside the list', async ({ page }) => {
        const streams = new HttpStreamLogModel(page)
        await page.goto(`${chat}#tab-streaming`)

        await streams.cell(streams.row(sse), 'Time').click()

        await expect(streams.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`\\?request=${sse}#tab-streaming$`))
        await expect(streams.panel.element).toContainText('/chat')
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

test.describe('HTTP Streaming tab: Open as tab', () => {
    test.use({ layout: 'new' })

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

    test('the log tab shows HTTP, the API and Streaming as breadcrumb', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(streamLog)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['HTTP', 'Chat API', 'Streaming'])
        await expect(breadcrumb.getByRole('link', { name: 'Chat API' })).toHaveAttribute('href', /\/dashboard\/http\/services\/Chat%20API$/)
    })
})
