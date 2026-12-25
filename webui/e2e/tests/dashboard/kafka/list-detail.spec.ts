import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'
import { formatDateTime } from '../../helpers/format'

// The topics of Kafka World on the left, the selected topic on the right (spec dashboard-list-detail-layout). What is
// the same for every service (filter, scroll position, keys, history, widths) is tested once in http/list-detail.spec.ts.
const kafka = '/dashboard/kafka/service/Kafka%20World'
const topic = (name: string) => `${kafka}/topics/${encodeURIComponent(name)}`

test.use({ viewport: { width: 1600, height: 900 } })

test.describe('Kafka topics: list and detail', () => {
    test('shows the topics on the left, one line each with the number of messages, and the overview on the right', async ({ page }) => {
        await page.goto(kafka)
        const list = new EntryListModel(page, 'topics')
        const sides = new ServiceSidesModel(page, 'Kafka World')

        await expect(sides.left.getByTestId('service-type')).toHaveText('Kafka')
        await expect(sides.left.getByTestId('service-name')).toHaveText('Kafka World')
        await expect(list.links).toHaveText([/^mokapi\.shop\.avro\s+0$/, /^mokapi\.shop\.products\s+10$/, /^mokapi\.shop\.userSignedUp\s+\d+$/, /^orders\.\{region\}\.\{eventType\}\s+0$/], { useInnerText: true })
        await expect(sides.left.getByRole('table', { name: 'Topics' })).toHaveCount(0)
        await expect(sides.right).toHaveAccessibleName('Overview')
        await expect(sides.right.getByTestId('service-version')).toHaveText('4.01')
        await expect(sides.right.getByLabel('Description')).toHaveText('To ours significant why upon tomorrow her faithful many motionless.')
        await expect(sides.right.getByTestId('service-contact').getByTitle('info@mokapi.io')).toHaveAttribute('href', /^mailto:/)
    })

    test('shows a topic on the right and marks it, the left side stays and there is no breadcrumb', async ({ page }) => {
        await page.goto(kafka)
        const list = new EntryListModel(page, 'topics')
        const sides = new ServiceSidesModel(page, 'Kafka World')

        await list.entry('mokapi.shop.products').click()

        await expect(page).toHaveURL(topic('mokapi.shop.products'))
        await expect(list.entry('mokapi.shop.products')).toHaveAttribute('aria-current', 'page')
        await expect(sides.right.getByLabel('Topic', { exact: true })).toHaveText('mokapi.shop.products')
        await expect(sides.left.getByTestId('service-name')).toBeVisible()
        await expect(layoutLocators(page).breadcrumb).toHaveCount(0)
    })

    test('names the header of the service and the header of the topic differently, so a screen reader tells them apart', async ({ page }) => {
        await page.goto(topic('mokapi.shop.products'))
        const sides = new ServiceSidesModel(page, 'Kafka World')

        await expect(sides.left.getByRole('region', { name: 'Service header' }).getByTestId('service-name')).toHaveText('Kafka World')
        await expect(sides.right.getByRole('region', { name: 'Info' })).toHaveCount(1)
        await expect(page.getByRole('region', { name: 'Info' })).toHaveCount(1)
    })

    test('keeps the sub tab for the next topic if it has that tab, otherwise it shows its first one', async ({ page }) => {
        await page.goto(`${topic('mokapi.shop.products')}#tab-partitions`)
        const list = new EntryListModel(page, 'topics')
        const sides = new ServiceSidesModel(page, 'Kafka World')
        const selected = sides.right.getByRole('region', { name: 'Topic Data' }).getByRole('tab', { selected: true })
        await expect(selected).toHaveText('Partitions')

        await list.entry('mokapi.shop.userSignedUp').click()

        await expect(page).toHaveURL(`${topic('mokapi.shop.userSignedUp')}#tab-partitions`)
        await expect(selected).toHaveText('Partitions')
        await expect(sides.right.getByRole('table', { name: 'Topic Partitions' })).toBeVisible()

        await list.entry('orders.{region}.{eventType}').click()

        await expect(page).toHaveURL(topic('orders.{region}.{eventType}'))
        await expect(selected).toHaveText('Messages')
    })

    test('has the tabs of the topic and of the service in two rows, a click on a tab of the service leaves the topic', async ({ page }) => {
        await page.goto(topic('mokapi.shop.products'))
        const sides = new ServiceSidesModel(page, 'Kafka World')
        await expect(sides.left.getByRole('tab', { name: 'Messages', exact: true })).toBeVisible()
        await expect(sides.right.getByRole('tab', { name: 'Messages', exact: true })).toHaveAttribute('aria-selected', 'true')

        await sides.left.getByRole('tab', { name: 'Groups', exact: true }).click()

        await expect(page).toHaveURL(`${kafka}#tab-groups`)
        await expect(page.getByRole('table', { name: 'Groups' })).toBeVisible()
    })

    test('marks the template for a topic that belongs to it', async ({ page }) => {
        await page.goto(`${kafka}/topics/orders.us.created`)
        const list = new EntryListModel(page, 'topics')

        await expect(list.entry('orders.{region}.{eventType}')).toHaveAttribute('aria-current', 'page')
        await expect(list.links.filter({ hasText: 'orders.us.created' })).toHaveCount(0)
    })

    // the table of the topics had a column Last, the list has none: the log of a topic starts with a message and its time
    test('shows the time of the first message in the log of the topic', async ({ page }) => {
        await page.goto(topic('mokapi.shop.products'))

        const first = page.getByRole('table', { name: 'Recent Messages' }).locator('tbody tr').first()

        await expect(first.locator('.log-time')).toHaveAttribute('title', formatDateTime('2023-02-13T09:49:25.482366+01:00'))
    })

    test('says that a topic is not there and the list still works', async ({ page }) => {
        await page.goto(topic('nope'))
        const list = new EntryListModel(page, 'topics')

        await expect(page.getByText('Kafka topic "nope" not found')).toBeVisible()

        await list.entry('mokapi.shop.avro').click()

        await expect(new ServiceSidesModel(page, 'Kafka World').right.getByLabel('Topic', { exact: true })).toHaveText('mokapi.shop.avro')
    })
})
