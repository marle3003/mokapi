import { test, expect } from '../../models/fixture-dashboard'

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
