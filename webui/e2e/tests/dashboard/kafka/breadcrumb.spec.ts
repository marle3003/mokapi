import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'

// Mock data of e2e/mocks/kafka.ts
const messageId = '5d549ffe-97cd-477d-8db6-27ed4963c08d'
const joinGroupRequestId = 'b0000000-0000-4000-8000-000000000011'

test.describe('Kafka breadcrumb', () => {
    test('a message shows the service, the topic and Message, the first two are links', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`/dashboard/kafka/messages/${messageId}`)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Kafka', 'Kafka World', 'mokapi.shop.products', 'Message'])
        await expect(breadcrumb.getByRole('link', { name: 'Kafka', exact: true })).toHaveAttribute('href', /\/dashboard\/kafka$/)
        await expect(breadcrumb.getByRole('link', { name: 'Kafka World' })).toHaveAttribute('href', /\/dashboard\/kafka\/service\/Kafka%20World$/)
        await expect(breadcrumb.getByRole('link', { name: 'mokapi.shop.products' })).toHaveAttribute('href', /\/dashboard\/kafka\/service\/Kafka%20World\/topics\/mokapi\.shop\.products$/)
        await expect(breadcrumb.getByRole('link', { name: 'Message' })).toHaveCount(0)
    })

    test('a click on the topic of a message opens the topic', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`/dashboard/kafka/messages/${messageId}`)

        await breadcrumb.getByRole('link', { name: 'mokapi.shop.products' }).click()

        await expect(page).toHaveURL(/\/topics\/mokapi\.shop\.products$/)
    })

    test('a request shows the service once and Request', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto(`/dashboard/kafka/service/Kafka%20World/requests/${joinGroupRequestId}`)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Kafka', 'Kafka World', 'Request'])
        await expect(breadcrumb.getByRole('link', { name: 'Kafka World' })).toHaveAttribute('href', /\/dashboard\/kafka\/service\/Kafka%20World$/)
    })

    test('a server shows the service and the server name', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto('/dashboard/kafka/service/Kafka%20World/servers/Broker')

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Kafka', 'Kafka World', 'Broker'])
    })

    test('the Kafka crumb of a service links to the Kafka page', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)
        await page.goto('/dashboard/kafka/service/Kafka%20World/servers/Broker')

        await breadcrumb.getByRole('link', { name: 'Kafka', exact: true }).click()

        await expect(page).toHaveURL(/\/dashboard\/kafka$/)
    })
})
