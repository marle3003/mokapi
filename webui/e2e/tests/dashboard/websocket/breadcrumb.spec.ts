import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'

// Mock data of e2e/mocks/websocket.ts
const service = '/dashboard/websocket/service/WebSocket%20Chat%20API'
const messageId = 'a1b2c3d4-0001-4d2d-a1b4-f022aeddeaf8'
const connectEventId = '9ab700fa-55b6-4c32-9c53-8cd3926dacc4'
const clientId = '67bab4de-e477-4afe-8696-df3102f7a8d8'

test.describe('Websocket breadcrumb', () => {
    test('a message shows the service, the channel and Message, the first two are links', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`/dashboard/websocket/messages/${messageId}`)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Websocket', 'WebSocket Chat API', '/chat', 'Message'])
        await expect(breadcrumb.getByRole('link', { name: 'Websocket', exact: true })).toHaveAttribute('href', /\/dashboard\/websocket$/)
        await expect(breadcrumb.getByRole('link', { name: 'WebSocket Chat API' })).toHaveAttribute('href', new RegExp(`${service}$`))
        await expect(breadcrumb.getByRole('link', { name: '/chat' })).toHaveAttribute('href', new RegExp(`${service}/channels/%2Fchat$`))
        await expect(breadcrumb.getByRole('link', { name: 'Message' })).toHaveCount(0)
    })

    test('an event shows the service, the channel of its traits and Event', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`${service}/events/${connectEventId}`)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Websocket', 'WebSocket Chat API', '/chats/general', 'Event'])
    })

    test('a server shows the service and the server name', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`${service}/servers/Chat%20Server`)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Websocket', 'WebSocket Chat API', 'Chat Server'])
    })

    test('a client shows the service and the client id', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`${service}/clients/${clientId}`)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Websocket', 'WebSocket Chat API', clientId])
    })

    test('a click on the service of a message opens the service', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`/dashboard/websocket/messages/${messageId}`)

        await breadcrumb.getByRole('link', { name: 'WebSocket Chat API' }).click()

        await expect(page).toHaveURL(new RegExp(`${service}$`))
    })
})
