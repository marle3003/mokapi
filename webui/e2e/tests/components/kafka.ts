import { Locator, expect, test, type Page } from "playwright/test"
import { useTable } from './table'
import type { EntryListModel } from '../models/entry-list'

export interface Topic {
    name: string
    summary: string
    messages: string
}

// A topic in the list of the service: its name and the number of messages in one line, the summary is the tooltip.
// The time of the last message is in the first row of the log of the topic.
export function useKafkaTopics(list: EntryListModel) {
    return {
        async testTopic(topic: Topic) {
            await test.step(`Check Kafka topic ${topic.name}`, async () => {
                const entry = list.entry(topic.name)
                await expect(entry).toHaveText(new RegExp(`^\\s*${topic.name.replace(/\./g, '\\.')}\\s+${topic.messages}$`))
                const row = entry.locator('xpath=..')
                if (topic.summary) {
                    await expect(row).toHaveAttribute('title', topic.summary)
                } else {
                    await expect(row).not.toHaveAttribute('title', /.+/)
                }
            })
        }
    }
}

export interface Group {
    name: string
    state: string
    protocol: string
    generation: string
    lastRebalancing: string
    members: number
}

export function useKafkaGroups(table: Locator) {
    return {
        async testGroup(row: number, group: Group, lags?: string) {
            await test.step(`Check Kafka group in row ${row}`, async () => {
                const columns = ['Name', 'State', 'Protocol', 'Generation', 'Last Rebalancing', 'Members']
                if (lags) {
                    columns.push('Lag')
                }
                const groups = useTable(table, columns)

                const g = groups.getRow(row + 1)
                await expect(g.getCellByName('Name')).toHaveText(group.name)
                await expect(g.getCellByName('State')).toHaveText(group.state)
                await expect(g.getCellByName('Protocol')).toHaveText(group.protocol)
                if (lags) {
                    await expect(g.getCellByName('Lag')).toHaveText(lags)
                }
            })
        }
    }
}

export interface Partition {
    id: string
    startOffset: string
    offset: string
    segments: string
}

export function useKafkaPartitions(table: Locator) {
    const partitions = useTable(table, ['ID', 'Start Offset', 'Offset', 'Segments'])
    return {
        async testPartition(row: number, partition: Partition) {
            await test.step(`Check Kafka partition in row ${row}`, async () => {
                const p = partitions.getRow(row + 1)
                await expect(p.getCellByName('ID')).toHaveText(partition.id)
                await expect(p.getCellByName('Start Offset')).toHaveText(partition.startOffset)
                await expect(p.getCellByName('Offset')).toHaveText(partition.offset)
                await expect(p.getCellByName('Segments')).toHaveText(partition.segments)
            })
        }
    }
}

export function useKafkaMessages(page: Page) {
    return {
        // The cells of the rows and the full view are tested in Vitest (KafkaMessages.test.ts, Message.test.ts).
        // The log of one cluster, without the Cluster column of the log of all clusters.
        async expectColumns(table: Locator) {
            await test.step('Check messages log columns', async () => {
                await expect(table.getByRole('columnheader')).toHaveText(['Time', 'Message'])
            })
        },

        // A click selects the row and shows the message beside the log, the full view opens with "Full details".
        async openFullView(row: Locator) {
            await row.click()
            await page.getByRole('region', { name: 'Message details' }).getByRole('link', { name: 'Full details' }).click()
            // the panel beside the log shows the same labels as the full view, so wait for the full view
            await expect(page).toHaveURL(/\/kafka\/messages\//)
        }
    }
}
export function useKafkaRequests(page: Page) {
    // A click selects the row and shows the request beside the log, the full view opens with "Full details".
    async function openFullView(row: Locator) {
        await row.click()
        await page.getByRole('region', { name: 'Request details' }).getByRole('link', { name: 'Full details' }).click()
    }

    return { openFullView }
}
