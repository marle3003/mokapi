import { test, expect } from '../models/fixture-dashboard'
import { formatDate, formatTimestamp } from '../helpers/format'


test.describe('Dashboard', () => {
    test.use({ colorScheme: 'dark' })

    test('Overview shows correct data', async ({ dashboard }) => {
        await dashboard.open()

        await expect(dashboard.activeTab).toHaveText('Overview')

        await test.step("metric App Start", async () => {
            const metricAppStart = dashboard.metricAppStart
            await expect(metricAppStart.title).toHaveText('Uptime Since')
            await expect(metricAppStart.value).not.toHaveText('-')
            await expect(metricAppStart.additional).toHaveText(formatTimestamp(1652025690))
        })
        
        await test.step("metric Memory Usage", async () => {
            const metricMemoryUsage = dashboard.metricMemoryUsage
            await expect(metricMemoryUsage.title).toHaveText('Memory Usage')
            await expect(metricMemoryUsage.value).toHaveText('52.45 MB')
            await expect(metricMemoryUsage.additional).not.toBeVisible()
        })

        await test.step("metric HTTP Requests", async () => {
            const metricHttpRequests = dashboard.http.metricHttpRequests
            await expect(metricHttpRequests.title).toHaveText('HTTP Requests / Errors')
            await expect(metricHttpRequests.value).toHaveText('4 / 1')
            await expect(metricHttpRequests.value.locator('.text-danger')).toBeVisible()
            await expect(metricHttpRequests.additional).not.toBeVisible()
        })

        await test.step("service table HTTP",async () => {
            await expect(dashboard.http.serviceList.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last request')
            const rows = dashboard.http.serviceList.locator('tbody tr')
            let httpCells = rows.nth(0).getByRole('cell')
            await expect(httpCells.nth(0)).toHaveText('Books API')

            httpCells = rows.nth(1).getByRole('cell')
            await expect(httpCells.nth(0)).toHaveText('Chat API')

            httpCells = rows.nth(2).getByRole('cell')
            await expect(httpCells.nth(0)).toHaveText('Swagger Petstore')
            await expect(httpCells.nth(1)).toHaveText('This is a sample server Petstore server. You can find out more about at http://swagger.io')
            await expect(httpCells.nth(1).locator('a')).toHaveAttribute('href', 'http://swagger.io')
            // the mock request is from an earlier year: date only, the full timestamp as tooltip
            await expect(httpCells.nth(2)).toHaveText(formatDate(1652237690))
            await expect(httpCells.nth(2)).toHaveAttribute('title', formatTimestamp(1652237690))
            await expect(httpCells.nth(3)).toHaveText('4 / 1')
            await expect(httpCells.nth(3).locator('.text-danger')).toBeVisible()
        })

        await test.step("metric Kafka Messages",async () => {
            const metricKafkaMessages = dashboard.kafka.metricKafkaMessages
            await expect(metricKafkaMessages.title).toHaveText('Kafka Messages')
            await expect(metricKafkaMessages.value).toHaveText('12')
            await expect(metricKafkaMessages.additional).not.toBeVisible()
        })

        await test.step("service table Kafka",async () => {
            await expect(dashboard.kafka.serviceList.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last message')
            const kafkaCells = dashboard.kafka.serviceList.getByRole('cell')
            await expect(kafkaCells.nth(0)).toHaveText('Kafka World')
            await expect(kafkaCells.nth(1)).not.toHaveText('')
            await expect(kafkaCells.nth(2)).toHaveText(formatDate(1676278165))
            await expect(kafkaCells.nth(2)).toHaveAttribute('title', formatTimestamp(1676278165))
            await expect(kafkaCells.nth(3)).toHaveText('12')
        })

        await test.step("metric SMTP Mails",async () => {
            const metricSmtpMessages = dashboard.mail.metricSmtpMessages
            await expect(metricSmtpMessages.title).toHaveText('SMTP Mails')
            await expect(metricSmtpMessages.value).toHaveText('12')
            await expect(metricSmtpMessages.additional).not.toBeVisible() 
        })

        await test.step("service table SMTP",async () => {
            // sorted by name: the second service comes first
            await expect(dashboard.mail.serviceList.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last mail')
            const smtpCells = dashboard.mail.serviceList.getByRole('cell')
            await expect(smtpCells.nth(0)).toHaveText('Mail Second Server')
            await expect(smtpCells.nth(3)).toHaveText('4')
            await expect(smtpCells.nth(4)).toHaveText('Mail Testserver')
            await expect(smtpCells.nth(5)).toHaveText('This is a sample smtp server')
            await expect(smtpCells.nth(6)).toHaveText(formatDate(1652635690))
            await expect(smtpCells.nth(6)).toHaveAttribute('title', formatTimestamp(1652635690))
            await expect(smtpCells.nth(7)).toHaveText('8')
        })

        await test.step('correct header nav is active', async () => {
            await expect(dashboard.header.getActiveNavLink()).toHaveText('Dashboard')    
        })
    })
})

test.describe('LDAP server list', () => {
    test('shows the Last column short, the full timestamp as tooltip', async ({ page }) => {
        await page.goto('/dashboard/ldap')

        const table = page.getByRole('table', { name: 'LDAP Servers' })
        await expect(table.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last request')
        const lastRequest = table.getByRole('cell').nth(2)
        await expect(lastRequest).toHaveText(formatDate(1652635690))
        await expect(lastRequest).toHaveAttribute('title', formatTimestamp(1652635690))
    })
})
