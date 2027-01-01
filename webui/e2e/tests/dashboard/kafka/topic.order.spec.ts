import { cluster } from './cluster'
import { useDashboard } from '../../components/dashboard'
import { useKafkaGroups, useKafkaMessages, useKafkaPartitions } from '../../components/kafka'
import { test, expect } from '../../models/fixture-dashboard'
import { useSourceView } from '../../components/source'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'

// ace is a global of the dashboard page; page.evaluate runs in the browser
declare const ace: { edit(id: string | null): { setValue(value: string): void } }

test('Visit Kafka topic mokapi.shop.products', async ({ page, context }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"])
    const sides = new ServiceSidesModel(page, cluster.name)

    const topic = cluster.topics[0]
    await test.step('Browse to topic "mokapi.shop.products"', async () => {
        const { tabs, open } = useDashboard(page)
        await open()
        await tabs.kafka.click()

        await page.getByRole('table', { name: 'Clusters' }).getByText(cluster.name).click()
        await expect(page.getByRole('region', { name: 'Service header' })).toBeVisible()

        await new EntryListModel(page, 'topics').entry(topic.name).click()
    })

    await test.step('Check info section"', async () => {
        const info = sides.right.getByRole('region', { name: "Info" })
        await expect(info).toBeVisible()
        await expect(info.getByLabel('Topic')).toHaveText(topic.name)
        await expect(info.getByLabel('Type of API')).toHaveText('Kafka')
        if (topic.title) {
            await expect(info.getByLabel('Title')).toHaveText(topic.title)
        }
        if (topic.summary) {
            await expect(info.getByLabel('Summary')).toHaveText(topic.summary)
        }
        if (topic.description) {
            await expect(info.getByLabel('Description')).toHaveText(topic.description)
        }
    })

    await useKafkaMessages(page).expectColumns(page.getByRole('table', { name: 'Recent Messages' }))

    const tabList = page.getByRole('region', { name: 'Topic Data' }).getByRole('tablist')
    
    await test.step('Check partition"', async () => {
        await tabList.getByRole('tab', { name: 'Partitions' }).click()
        const table = page.getByRole('tabpanel', { name: 'Partitions' }).getByRole('table', { name: 'Topic Partitions' })
        await expect(table).toBeVisible()
        const partitions = useKafkaPartitions(table)
        await partitions.testPartition(0, topic.partitions[0])
        await partitions.testPartition(1, topic.partitions[1])
        await partitions.testPartition(2, topic.partitions[2])
    })

    await test.step('Check groups"', async () => {
        await tabList.getByRole('tab', { name: 'Groups' }).click()
        const table = page.getByRole('tabpanel', { name: 'Groups' }).getByRole('table', { name: 'Topic Groups' })
        await expect(table).toBeVisible()
        const group = useKafkaGroups(table)
        await group.testGroup(0, cluster.groups[0], '10')
    })

    await test.step('Check config', async () => {
        await tabList.getByRole('tab', { name: 'Configs' }).click()
        const configs = page.getByRole('tabpanel', { name: 'Configs' })
        await expect(configs.getByLabel('Title')).toHaveText(topic.messageConfigs[0].title!)
        await expect(configs.getByLabel('Name')).toHaveText(topic.messageConfigs[0].name)
        await expect(configs.getByLabel('Summary')).toHaveText(topic.messageConfigs[0].summary)
        await expect(configs.getByLabel('Description')).toHaveText(topic.messageConfigs[0].description)
        await expect(configs.getByLabel('Message Content Type')).toHaveText(topic.messageConfigs[0].contentType)

        

        const { test: testSourceView } = useSourceView(configs.getByRole('tabpanel', { name: 'Value' }))
        await testSourceView({
            lines: topic.messageConfigs[0].value.lines,
            size: topic.messageConfigs[0].value.size,
            content: /"features"/,
            filename: 'mokapi.shop.products-message.json',
            clipboard: '"features"'
        })

        await test.step('Check editor features', async () => {
            await expect(configs.getByText('"properties"')).toHaveCSS('color', 'rgb(126, 231, 135)')
        })

        await test.step('Check expand schema', async () => {
            await configs.getByRole('button', { name: 'Expand' }).click()
            const dialog = page.getByRole('dialog', { name: 'Value - mokapi.shop.products' })
            const { test: testSourceView } = useSourceView(dialog)
            await testSourceView({
                lines: topic.messageConfigs[0].value.lines,
                size: topic.messageConfigs[0].value.size,
                content: /"features"/,
                filename: 'mokapi.shop.products-message.json',
                clipboard: '"features"'
            })
            await dialog.getByRole('button', { name: 'Close' }).click()
        })

        await test.step('Check schema example', async () => {
            await configs.getByRole('button', { name: 'Example & Validate' }).click()
            const dialog = page.getByRole('dialog', { name: 'Value Validator - mokapi.shop.products' })

            await expect(dialog.getByRole('region', { name: 'Content' })).toBeVisible()

            await dialog.getByRole('button', { name: 'Example' }).click()
            const { test: testSourceView } = useSourceView(dialog)
            await testSourceView({
                lines: /\d+ lines/,
                size: /\d+ B/,
                content: /"features"/,
                filename: 'mokapi.shop.products-example.json',
                clipboard: '"features"'
            })
            await dialog.getByRole('button', { name: 'Close' }).click()
        })

        await test.step('Check data validation', async () =>{
            await configs.getByRole('button', { name: 'Example & Validate' }).click()
            const dialog = page.getByRole('dialog', { name: 'Value Validator - mokapi.shop.products' })

            await expect(dialog.getByRole('region', { name: 'Content' })).toBeVisible()

            await dialog.getByRole('button', { name: 'Example' }).click()
            // first we try data that are wrong against the schema
            const id = await dialog.locator('.modal-dialog .ace_editor').getAttribute('id')
            await page.evaluate((id) => {
                ace.edit(id).setValue('{"features":"foo","price":"bar"}')
                return id
            }, id)
            await dialog.getByRole('button', { name: 'Validate' }).click()

            const alert = dialog.getByRole('alert')
            await expect(alert).toBeVisible()
            await expect(alert).toContainText('1 validation error')
            const errors = alert.getByRole('table', { name: 'Validation errors' })
            await expect(errors.getByRole('row').nth(1)).toContainText('/price')
            await expect(errors.getByRole('row').nth(1)).toContainText('invalid type, expected number but got string')

            const status = dialog.getByRole('status')
            await expect(dialog.getByRole('status')).toBeVisible()
            await expect(dialog.getByRole('status')).toHaveText('Failed')

            // now with a valid one
            await page.evaluate((id) => {
                ace.edit(id).setValue('{"features":"foo","price":12}')
                return id
            }, id)
            await dialog.getByRole('button', { name: 'Validate' }).click()

            await expect(alert).not.toBeVisible()

            await expect(status).toBeVisible()
            await expect(status).toHaveText('Valid')

            await dialog.getByRole('button', { name: 'Close' }).click()
        })

        await test.step('Go back to cluster view', async () => {
            await sides.left.getByTestId('service-name').click()

            await expect(sides.right).toHaveAccessibleName('Overview')
            await expect(sides.left.getByTestId('service-name')).toHaveText(cluster.name)
        })
    })
})

test('with many errors the list of the Validate dialog scrolls and the editor stays visible', async ({ page }) => {
    const errors = Array.from({ length: 40 }, (_, i) => ({ path: `/items/${i}/price`, keyword: 'type', message: 'invalid type, expected number but got string' }))
    await page.route('**/api/schema/validate*', route => route.fulfill({ status: 400, json: errors }))
    await page.setViewportSize({ width: 1400, height: 800 })
    await page.goto(`/dashboard/kafka/service/${encodeURIComponent(cluster.name)}/topics/${cluster.topics[0].name}`)
    await page.getByRole('region', { name: 'Topic Data' }).getByRole('tab', { name: 'Configs' }).click()
    await page.getByRole('tabpanel', { name: 'Configs' }).getByRole('button', { name: 'Example & Validate' }).click()
    const dialog = page.getByRole('dialog')

    await dialog.getByRole('button', { name: 'Validate', exact: true }).click()

    const result = dialog.getByRole('alert')
    await expect(result).toContainText('40 validation errors')
    await expect(result.getByRole('row')).toHaveCount(41)
    const { height, scrollHeight, overflow } = await result.evaluate(el => ({ height: el.clientHeight, scrollHeight: el.scrollHeight, overflow: getComputedStyle(el).overflowY }))
    expect(scrollHeight).toBeGreaterThan(height)
    expect(overflow).toBe('auto')
    // at most about 40 % of the window
    expect(height).toBeLessThanOrEqual(0.4 * 800 + 1)
    // without scrolling the dialog: the list would push the editor out of it if it grew with the errors
    await expect(dialog.getByRole('region', { name: 'Content' })).toBeInViewport({ ratio: 0.3 })
})
