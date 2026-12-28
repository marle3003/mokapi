import { cluster } from './cluster'
import { useDashboard } from '../../components/dashboard'
import { useKafkaTopics, useKafkaGroups, useKafkaMessages } from '../../components/kafka'
import { test, expect } from '../../models/fixture-dashboard'
import { useTable } from '../../components/table'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'
import { formatDateTime } from '../../helpers/format'
import { useSourceView } from '../../components/source'

// the Time column of the log on the left of the service needs a window of 1400 px
test.use({ viewport: { width: 1400, height: 900 } })

test('Visit Kafka cluster "Kafka World"', async ({ page }) => {
    await test.step('Browse to cluster "Kafka World"', async () => {
        const { tabs, open } = useDashboard(page)
        await open()
        await tabs.kafka.click()

        await page.getByRole('table', { name: 'Kafka Clusters' }).getByRole('link', { name: cluster.name }).click()
    })

    await test.step('Check info section', async () => {
        // the header is on the left, what the specification says about the service is the overview on the right
        const { left, right } = new ServiceSidesModel(page, cluster.name)
        await expect(left.getByTestId('service-name')).toHaveText(cluster.name)
        await expect(left.getByTestId('service-type')).toHaveText('Kafka')
        await expect(right.getByTestId('service-version')).toHaveText(cluster.version)
        const mailto = right.getByLabel('Contact').getByTitle('info@mokapi.io')
        await expect(mailto).toBeVisible()
        await expect(mailto).toHaveAttribute("href", /^mailto:/)
        await expect(right.getByLabel('Description')).toHaveText(cluster.description)
    })

    await test.step('Check broker section', async () => {
        await page.getByRole('tab', { name: 'Servers' }).click();

        const brokers = useTable(page.getByRole('table', { name: 'Servers' }), ['Name', 'Host', 'Description', 'Tags'])
        const broker = brokers.getRow(1)
        await expect(broker.getCellByName('Name')).toHaveText(cluster.brokers[0].name)
        await expect(broker.getCellByName('Host')).toHaveText(cluster.brokers[0].url)
        await expect(broker.getCellByName('Tags').getByRole('listitem')).toHaveText('env:test', { useInnerText: true})
        await expect(broker.getCellByName('Description')).toHaveText('Dashwood contempt on mr unlocked resolved provided of of. Stanhill wondered it it welcomed oh. Hundred no prudent he however smiling at an offence. If earnestly extremity he he propriety something admitting convinced ye.')
    })

    await test.step('Check topic section', async () => {
        await page.getByRole('tab', { name: 'Topics' }).click();

        const list = new EntryListModel(page, 'topics')
        await expect(list.region).toBeVisible()
        const topics = useKafkaTopics(list)
        await topics.testTopic(cluster.topics[0])
        await topics.testTopic(cluster.topics[1])
    })

    await page.getByRole('tab', { name: 'Messages', exact: true }).click()
    const messages = page.getByRole('region', { name: "Recent Messages" }).getByRole('table', { name: 'Recent Messages' })
    await useKafkaMessages(page).expectColumns(messages)
    await useKafkaMessages(page).openFullView(messages.getByRole('row').nth(1))
    await expect(page.getByLabel('Kafka Key', { exact: true })).toHaveText('GGOEWXXX0827')
    await page.goBack()

    await test.step('Check groups section', async () => {
        await page.getByRole('tab', { name: 'Groups' }).click();

        const table = page.getByRole('table', { name: 'Groups' })
        await expect(table).toBeVisible()
        const groups = useKafkaGroups(table)
        await groups.testGroup(0, cluster.groups[0])
        await groups.testGroup(1, cluster.groups[1])
    })

    await test.step('Check config section', async () => {
        await page.getByRole('tab', { name: 'Configs' }).click();

        const configs = useTable(page.getByRole('table', { name: 'Configs' }), ['URL', 'Provider', 'Last Update'])
        const config = configs.getRow(1)
        await expect(config.getCellByName('URL')).toHaveText('https://www.example.com/foo/bar/communication/service/asyncapi.json')
        await expect(config.getCellByName('Provider')).toHaveText('HTTP')
        await expect(config.getCellByName('Last Update')).toHaveText(formatDateTime('2023-02-15T08:49:25.482366+01:00'))
    })
})

test('Visit Kafka cluster config file', async ({ page, context }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);

    const { tabs, open } = useDashboard(page)
    await open()
    await tabs.kafka.click()

    const dashboard = page.getByRole('region', { name: 'Dashboard' });

    await dashboard.getByRole('table', { name: 'Kafka Clusters' }).getByText(cluster.name).click()

    await dashboard.getByRole('tab', { name: 'Configs' }).click();
    await dashboard.getByRole('table', { name: 'Configs' }).getByText('https://www.example.com/foo/bar/communication/service/asyncapi.json').click()

    // the Configs view
    const config = dashboard.getByRole('region', { name: 'Config', exact: true })
    await expect(config.getByRole('heading', { level: 2 })).toHaveText('asyncapi.json')
    await expect(config.getByText('https://www.example.com/foo/bar/communication/service/asyncapi.json', { exact: true })).toBeVisible()
    await expect(config.getByRole('link', { name: 'HTTP' })).toBeVisible()

    const { test: testSourceView } = useSourceView(config)
    await testSourceView({
        // the content is shown as it is, the mock file is one line
        lines: '1 line',
        size: '2.44 kB',
        content: /"name":\s?"Kafka World"/,
        filename: 'asyncapi.json',
        clipboard: /"name":\s?"Kafka World"/
    })
})