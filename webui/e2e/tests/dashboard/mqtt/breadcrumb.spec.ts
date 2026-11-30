import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'

// Mock data of e2e/mocks/mqtt.ts
const service = '/dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API'
const messageId = '9f8bd24d-1480-4d2d-a1b4-f022aeddeaf8'
const requestId = '93834ead-6c61-47eb-8068-c269fb3f606b'

test.describe('MQTT breadcrumb', () => {
    test('a message shows the service, the topic and Message, the first two are links', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`/dashboard/mqtt/messages/${messageId}`)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['MQTT', 'MQTT Temperature Sensor API', 'home/livingroom/temperature', 'Message'])
        await expect(breadcrumb.getByRole('link', { name: 'MQTT', exact: true })).toHaveAttribute('href', /\/dashboard\/mqtt$/)
        await expect(breadcrumb.getByRole('link', { name: 'MQTT Temperature Sensor API' })).toHaveAttribute('href', new RegExp(`${service}$`))
        await expect(breadcrumb.getByRole('link', { name: 'home/livingroom/temperature' })).toHaveAttribute('href', new RegExp(`${service}/topics/home%2Flivingroom%2Ftemperature$`))
        await expect(breadcrumb.getByRole('link', { name: 'Message' })).toHaveCount(0)
    })

    test('a topic of a template links to the template topic', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`${service}/topics/sensors%2F123%2Fdata`)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['MQTT', 'MQTT Temperature Sensor API', 'sensors/{sensorId}/data', 'sensors/123/data'])
        await expect(breadcrumb.getByRole('link', { name: 'sensors/{sensorId}/data' })).toHaveAttribute('href', new RegExp(`${service}/topics/sensors%2F%7BsensorId%7D%2Fdata$`))
    })

    test('a request shows the service once and Request', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`${service}/requests/${requestId}`)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['MQTT', 'MQTT Temperature Sensor API', 'Request'])
    })

    test('a server shows the service and the server name', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`${service}/servers/Broker`)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['MQTT', 'MQTT Temperature Sensor API', 'Broker'])
    })

    test('a client shows the service and the client id', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`${service}/clients/mqtt-client-1`)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['MQTT', 'MQTT Temperature Sensor API', 'mqtt-client-1'])
    })

    test('a click on the service of a message opens the service', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`/dashboard/mqtt/messages/${messageId}`)

        await breadcrumb.getByRole('link', { name: 'MQTT Temperature Sensor API' }).click()

        await expect(page).toHaveURL(new RegExp(`${service}$`))
    })
})
