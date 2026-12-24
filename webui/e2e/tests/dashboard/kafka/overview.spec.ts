import { cluster } from './cluster'
import { test, expect } from '../../models/fixture-dashboard'
import { useTable } from '../../components/table'

test('Visit Kafka overview', async ({ page }) => {
    await page.goto('/dashboard/kafka')

    await test.step('Check clusters', async () => {
        const table = page.getByRole('region', { name: 'Kafka Clusters' }).getByRole('table', { name: 'Kafka Clusters' })
        const clusters = useTable(table, ['Name', 'Description', 'Last', 'Messages'])
        const row = clusters.getRow(1)
        await expect(row.getCellByName('Name')).toHaveText(cluster.name)
        await expect(row.getCellByName('Description')).toHaveText(cluster.description)
        await expect(table.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last message')
        await expect(row.getCellByName('Last')).toHaveText(cluster.lastMessage)
        await expect(row.getCellByName('Last')).toHaveAttribute('title', cluster.lastMessageTitle)
        await expect(row.getCellByName('Messages')).toHaveText(cluster.messages)
    })
})