import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'

// The topics of the MQTT mock on the left, the selected topic on the right. What every service shares (filter, scroll
// position, keys, history, widths) is tested once in http/list-detail.spec.ts, the Kafka topics in kafka/list-detail.spec.ts.
const service = '/dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API'
const topic = (name: string) => `${service}/topics/${encodeURIComponent(name)}`

test.use({ viewport: { width: 1600, height: 900 } })

test.describe('MQTT topics: list and detail', () => {
    test('shows the topic on the right and marks it, the left side stays and there is no breadcrumb', async ({ page }) => {
        await page.goto(service)
        const list = new EntryListModel(page, 'topics')
        const sides = new ServiceSidesModel(page, 'MQTT Temperature Sensor API')
        await expect(sides.right).toHaveAccessibleName('Overview')

        await list.entry('home/livingroom/temperature').click()

        await expect(page).toHaveURL(topic('home/livingroom/temperature'))
        await expect(list.entry('home/livingroom/temperature')).toHaveAttribute('aria-current', 'page')
        await expect(sides.right.getByLabel('Topic', { exact: true })).toHaveText('home/livingroom/temperature')
        await expect(sides.left.getByTestId('service-name')).toBeVisible()
        await expect(layoutLocators(page).breadcrumb).toHaveCount(0)
    })

    test('keeps the sub tab Config for the next topic', async ({ page }) => {
        await page.goto(`${topic('home/livingroom/temperature')}#tab-config`)
        const list = new EntryListModel(page, 'topics')
        const sides = new ServiceSidesModel(page, 'MQTT Temperature Sensor API')
        const selected = sides.right.getByRole('region', { name: 'Channel Data' }).getByRole('tablist').first().getByRole('tab', { selected: true })
        await expect(selected).toHaveText('Config')

        await list.entry('sensors/{sensorId}/data').click()

        await expect(page).toHaveURL(`${topic('sensors/{sensorId}/data')}#tab-config`)
        await expect(selected).toHaveText('Config')
    })

    test('has the star beside the title of the topic, not in the list', async ({ page }) => {
        await page.goto(topic('home/livingroom/temperature'))
        const list = new EntryListModel(page, 'topics')

        await expect(list.region.getByRole('button', { name: /^Pin/ })).toHaveCount(0)
        await expect(page.getByRole('button', { name: 'Pin home/livingroom/temperature' }).first()).toBeVisible()
    })
})
