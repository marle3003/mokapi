import { test, expect } from '../models/fixture-dashboard'
import { formatDate, formatTimestamp } from '../helpers/format'

test.describe('HTTP service list', () => {
    test.use({ colorScheme: 'dark' })

    test('shows the services with description, requests, failed and last request', async ({ page, dashboard }) => {
        await page.goto('/dashboard/http')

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
        await expect(httpCells.nth(2)).toHaveText('4')
        await expect(httpCells.nth(3)).toHaveText('1')
        await expect(httpCells.nth(3)).toHaveClass(/num-failure/)
        // the mock request is from an earlier year: date only, the full timestamp as tooltip
        await expect(httpCells.nth(4)).toHaveText(formatDate(1652237690))
        await expect(httpCells.nth(4)).toHaveAttribute('title', formatTimestamp(1652237690))
        // no request yet
        await expect(rows.nth(1).getByRole('cell').nth(4)).toHaveText('never')
        await expect(rows.nth(1).getByRole('cell').nth(3)).toHaveText('0')
        await expect(rows.nth(1).getByRole('cell').nth(3)).not.toHaveClass(/num-failure/)
    })
})

test.describe('Mail service list', () => {
    test('shows the services sorted by name with description, last mail and mails', async ({ page, dashboard }) => {
        await page.goto('/dashboard/mail')

        // sorted by name: the second service comes first
        await expect(dashboard.mail.serviceList.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last mail')
        const smtpCells = dashboard.mail.serviceList.getByRole('cell')
        await expect(smtpCells.nth(0)).toHaveText('Mail Second Server')
        await expect(smtpCells.nth(2)).toHaveText('4')
        await expect(smtpCells.nth(4)).toHaveText('Mail Testserver')
        await expect(smtpCells.nth(5)).toHaveText('This is a sample smtp server')
        await expect(smtpCells.nth(6)).toHaveText('8')
        await expect(smtpCells.nth(7)).toHaveText(formatDate(1652635690))
        await expect(smtpCells.nth(7)).toHaveAttribute('title', formatTimestamp(1652635690))
    })
})

test.describe('LDAP server list', () => {
    test('shows the Last column short, the full timestamp as tooltip', async ({ page }) => {
        await page.goto('/dashboard/ldap')

        const table = page.getByRole('table', { name: 'LDAP Servers' })
        await expect(table.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last request')
        const lastRequest = table.getByRole('cell').nth(3)
        await expect(lastRequest).toHaveText(formatDate(1652635690))
        await expect(lastRequest).toHaveAttribute('title', formatTimestamp(1652635690))
    })
})
