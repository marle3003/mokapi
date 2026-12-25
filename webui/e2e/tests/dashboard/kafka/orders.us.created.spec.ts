import dayjs from 'dayjs'
import type { Locator } from '@playwright/test'
import { cluster } from './cluster'
import { useDashboard } from '../../components/dashboard'
import { test, expect } from '../../models/fixture-dashboard'
import { getCellByColumnName } from '../../helpers/table'
import { formatDate, formatDateTime } from '../../helpers/format'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'

// the newest message of the topic orders.us.created: time, topic and key, value
async function expectMessage(row: Locator) {
    await expect(row.locator('.log-time')).toHaveAttribute('title', formatDateTime('2023-02-13T09:49:25.482366+01:00'))
    await expect(row.getByRole('link')).toContainText('orders.us.created')
    await expect(row.getByRole('link')).toContainText('a1b2c3d4-e5f6-7a8b-9c0d-1e2f3a4b5c6d')
    await expect(row.locator('.log-detail')).toContainText('"orderId":"a1b2c3d4-e5f6-7a8b-9c0d-1e2f3a4b5c6d"')
}

test('Visit Kafka topic orders.{region}.{eventType}', async ({ page, context }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"])

    const sides = new ServiceSidesModel(page, cluster.name)
    const list = new EntryListModel(page, 'topics')
    const messages = page.getByRole('table', { name: 'Recent Messages' })
    const tabList = page.getByRole('region', { name: 'Topic Data' }).getByRole('tablist')

    await test.step('Visit topic "orders.{region}.{eventType}"', async () => {
        const { tabs, open } = useDashboard(page)
        await open()
        await tabs.kafka.click()

        await page.getByRole('table', { name: 'Clusters' }).getByText(cluster.name).click()
        await expect(page.getByRole('region', { name: 'Service header' })).toBeVisible()

        await expect(list.entry('orders.{region}.{eventType}')).toHaveText(/^orders\.\{region\}\.\{eventType\}\s+0$/)

        await list.entry('orders.{region}.{eventType}').click()

        const info = sides.right.getByRole('region', { name: "Info" })
        await expect(info).toBeVisible()
        await expect(info.getByLabel('Topic Template')).toHaveText('orders.{region}.{eventType}')
        await expect(info.getByLabel('Type of API')).toHaveText('Kafka')

        await expect(tabList.getByRole('tab')).toHaveText(['Messages', 'Configs'])

        const instances = sides.right.getByRole('table', { name: 'Topics' })
        let rows = instances.locator('tbody tr')
        await expect(rows).toHaveCount(1)
        await expect(await getCellByColumnName(instances, 'Topic', rows.nth(0))).toHaveText('orders.us.created');
        await expect(instances.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last message');
        const last = await getCellByColumnName(instances, 'Last', rows.nth(0))
        await expect(last).toHaveText(formatDate(dayjs('2023-02-13T09:49:25.482366+01:00').unix()));
        await expect(last).toHaveAttribute('title', formatDateTime('2023-02-13T09:49:25.482366+01:00'));
        await expect(await getCellByColumnName(instances, 'Messages', rows.nth(0))).toHaveText('1');

        await test.step('Visit topic "orders.us.created"', async () => {
            await rows.nth(0).click()

            await expect(info.getByLabel('Topic')).toHaveText('orders.us.created')
            await expect(tabList.getByRole('tab')).toHaveText(['Messages', 'Partitions', 'Groups', 'Configs'])

            await expect(messages.locator('thead th')).toHaveText(['Time', 'Message'])
            rows = messages.locator('tbody tr')
            await expect(rows).toHaveCount(3)
            await expectMessage(rows.nth(0))

            // the template is marked in the list, the way back to it
            await expect(list.entry('orders.{region}.{eventType}')).toHaveAttribute('aria-current', 'page')
            await list.entry('orders.{region}.{eventType}').click()
        });

        await expect(messages.locator('thead th')).toHaveText(['Time', 'Message'])
        rows = messages.locator('tbody tr')
        await expect(rows).toHaveCount(3)
        await expectMessage(rows.nth(0))

        await sides.left.getByTestId('service-name').click()
    })

    await expect(sides.right).toHaveAccessibleName('Overview')
    await expect(sides.left.getByTestId('service-name')).toHaveText('Kafka World')

    await test.step('Check info section"', async () => {
        
    })
})
