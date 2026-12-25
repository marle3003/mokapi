import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'

// The channels of the WebSocket mock on the left, the selected channel on the right. What every service shares (filter,
// scroll position, keys, history, widths) is tested once in http/list-detail.spec.ts.
const service = '/dashboard/websocket/service/WebSocket%20Chat%20API'
const channel = (name: string) => `${service}/channels/${encodeURIComponent(name)}`

test.use({ viewport: { width: 1600, height: 900 } })

test.describe('WebSocket channels: list and detail', () => {
    test('shows the channel on the right and marks it, the left side stays and there is no breadcrumb', async ({ page }) => {
        await page.goto(service)
        const list = new EntryListModel(page, 'channels')
        const sides = new ServiceSidesModel(page, 'WebSocket Chat API')
        await expect(sides.right).toHaveAccessibleName('Overview')

        await list.entry('/chat').click()

        await expect(page).toHaveURL(channel('/chat'))
        await expect(list.entry('/chat')).toHaveAttribute('aria-current', 'page')
        await expect(sides.right.getByLabel('Path', { exact: true })).toHaveText('/chat')
        await expect(sides.left.getByTestId('service-name')).toBeVisible()
        await expect(layoutLocators(page).breadcrumb).toHaveCount(0)
    })

    test('marks the template for a path that belongs to it, the way back to the template and to the service', async ({ page }) => {
        await page.goto(channel('/chats/1234'))
        const list = new EntryListModel(page, 'channels')
        const sides = new ServiceSidesModel(page, 'WebSocket Chat API')

        await expect(list.entry('/chats/{chatId}')).toHaveAttribute('aria-current', 'page')
        await expect(list.links.filter({ hasText: '/chats/1234' })).toHaveCount(0)

        await list.entry('/chats/{chatId}').click()
        await expect(sides.right.getByLabel('Path Template', { exact: true })).toHaveText('/chats/{chatId}')

        await sides.left.getByTestId('service-name').click()
        await expect(sides.right).toHaveAccessibleName('Overview')
    })

    test('says that a path that is no instance of the template is not there, and the list still works', async ({ page }) => {
        await page.goto(channel('/chats/general'))
        const list = new EntryListModel(page, 'channels')

        await expect(page.getByText('WebSocket channel "/chats/general" not found')).toBeVisible()
        await expect(list.links).toHaveCount(2)
    })

    test('keeps the sub tab Config for the next channel', async ({ page }) => {
        await page.goto(`${channel('/chat')}#tab-config`)
        const list = new EntryListModel(page, 'channels')
        const sides = new ServiceSidesModel(page, 'WebSocket Chat API')
        const selected = sides.right.getByRole('region', { name: 'Channel Data' }).getByRole('tablist').first().getByRole('tab', { selected: true })
        await expect(selected).toHaveText('Config')

        await list.entry('/chats/{chatId}').click()

        await expect(page).toHaveURL(`${channel('/chats/{chatId}')}#tab-config`)
        await expect(selected).toHaveText('Config')
    })
})
