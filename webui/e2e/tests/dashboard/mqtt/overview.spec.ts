import dayjs from 'dayjs'
import { test, expect } from '../../models/fixture-dashboard'
import { getCellByColumnName } from '../../helpers/table'
import { useMqttMessages } from '../../components/mqtt'
import { formatDateTime, formatTimestamp } from '../../helpers/format'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'

// Mock timestamp (e2e/mocks/metrics.ts): the template topic's latest instance is from February 2026
const lastInstanceMessage = 1771058965

test('Visit MQTT overview', async ({ page }) => {
    const { openFullView } = useMqttMessages(page)
    await page.goto('/dashboard/mqtt')
    const breadcrumb = page.getByRole('navigation', { name: 'Breadcrumb' })

    await test.step('Verify Dashboard', async () => {

        const table = page.getByRole('table', { name: 'MQTT Clusters' });
        const rows = table.locator('tbody tr');
        await expect(rows).toHaveCount(1);
        await expect(await getCellByColumnName(table, 'Name', rows.nth(0))).toHaveText('MQTT Temperature Sensor API');
        await expect(table.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last message');
        await expect(await getCellByColumnName(table, 'Last', rows.nth(0))).not.toHaveText('never');

        await expect(page.getByRole('table', { name: 'Recent Messages' })).toBeVisible()

    })

    await test.step('Visit MQTT Temperature Sensor API', async () => {

        await page.getByRole('table', { name: 'MQTT Clusters' }).getByRole('link', { name: 'MQTT Temperature Sensor API' }).click();

        // the header is on the left, what the specification says about the service is the overview on the right
        const sides = new ServiceSidesModel(page, 'MQTT Temperature Sensor API')
        await expect(sides.left.getByTestId('service-name')).toHaveText('MQTT Temperature Sensor API')
        await expect(sides.left.getByTestId('service-type')).toHaveText('MQTT')
        await expect(sides.right.getByLabel('Description')).toHaveText('API for an MQTT-based temperature sensor. The sensor publishes measurement data and receives configuration commands.')

        const list = new EntryListModel(page, 'topics')
        await expect(list.links).toHaveCount(2);
        await expect(list.links.nth(0)).toHaveText(/^home\/livingroom\/temperature\s+1$/);
        await expect(list.entry('home/livingroom/temperature').locator('xpath=..')).toHaveAttribute('title', 'Channel for messages FROM the sensor (Publish)');
        await expect(list.links.nth(1)).toHaveText(/^sensors\/\{sensorId\}\/data\s+1$/);
        await expect(list.entry('sensors/{sensorId}/data').locator('xpath=..')).not.toHaveAttribute('title', /.+/);

        await test.step('Visit home/livingroom/temperature', async () => {
            await list.entry('home/livingroom/temperature').click();

            await expect(page.getByLabel('Topic', { exact: true })).toHaveText('home/livingroom/temperature');
            await expect(page.getByLabel('Summary')).toHaveText('Channel for messages FROM the sensor (Publish)');
            await expect(sides.right.getByLabel('Type of API')).toHaveText('MQTT');

            const messages = page.getByRole('table', { name: 'Messages' });
            const rows = messages.locator('tbody tr');
            await expect(rows).toHaveCount(6);
            // the lines and columns of the log are tested in message-log.spec.ts and MqttMessages.test.ts
            await expect(rows.nth(0).locator('.log-detail')).toHaveText('{"sensorId":"12345","temperature":30,"unit":"celsius","timestamp":"2026-02-13T09:49:25.482366+01:00"}');

            await test.step('Visit message', async () => {

                await openFullView(rows.nth(0));

                const meta = page.getByRole('region', { name: 'Meta' })
                await expect(meta.getByLabel('Topic')).toHaveText('home/livingroom/temperature');
                await expect(meta.getByLabel('Time')).not.toBeEmpty();
                await expect(meta.getByLabel('Client')).toHaveText('mqtt-client-1');
                await expect(meta.getByLabel('Content Type')).toHaveText('application/json');
                await expect(meta.getByLabel('Type of API')).toHaveText('MQTT');

                const value = page.getByRole('region', { name: 'Value' });
                await expect(value.getByLabel('Content Type')).toHaveText('application/json');
                await expect(value.getByLabel('Lines of Code')).toHaveText('6 lines');
                await expect(value.getByLabel('Size of Code')).toHaveText('118 B');
                await expect(value.getByLabel('Content', { exact: true })).toContainText('"sensorId": "12345",');

                await test.step('Visit client mqtt-client-1', async () => {

                    await meta.getByLabel('Client').getByRole('link').click();

                    const info = page.getByRole('region', { name: 'Info' })
                    await expect(info.getByLabel('Client Id')).toHaveText('mqtt-client-1');
                    await expect(info.getByLabel('Address')).toHaveText('127.0.0.1:83374');
                    await expect(info.getByLabel('Broker')).toHaveText('localhost:1883');
                    await expect(info.getByLabel('Protocol Version')).toHaveText('4 (v3.1.1)');
                    await expect(info.getByLabel('Type of API')).toHaveText('MQTT');

                    const messages = page.getByRole('table', { name: 'Messages' });
                    const rows = messages.locator('tbody tr');
                    await expect(rows).toHaveCount(6);

                    await openFullView(rows.nth(0))

                })

                await meta.getByLabel('Topic').click();
                await sides.left.getByTestId('service-name').click()
            })

        })

        await test.step('Visit sensors/{sensorId}/data', async () => {
            await list.entry('sensors/{sensorId}/data').click();

            await expect(page.getByLabel('Topic Template', { exact: true })).toHaveText('sensors/{sensorId}/data');
            await expect(page.getByLabel('Title')).not.toBeVisible();
            await expect(page.getByLabel('Summary')).not.toBeVisible();
            await expect(page.getByLabel('Description')).not.toBeVisible();
            await expect(sides.right.getByLabel('Type of API')).toHaveText('MQTT');

            const instances = sides.right.getByRole('table', { name: 'Topics' })
            await expect(instances.locator('tbody tr')).toHaveCount(2)
            const instance = instances.locator('tbody tr').nth(0);
            await expect(await getCellByColumnName(instances, 'Topic', instance)).toContainText('sensors/123/data')
            await expect(instances.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last message')
            await expect(await getCellByColumnName(instances, 'Last', instance)).not.toHaveText('-')
            await expect(await getCellByColumnName(instances, 'Messages', instance)).toContainText('1')

            const messages = page.getByRole('table', { name: 'Messages' });
            const rows = messages.locator('tbody tr');
            await expect(rows).toHaveCount(6);
            await expect(rows.nth(0).getByRole('link')).toHaveText('sensors/123/data');
            await expect(rows.nth(0).locator('.log-detail')).toHaveText('{"temp":33,"timestamp":"2026-02-14T09:49:25.482366+01:00"}');

            await test.step('Visit instance', async() => {
                await instance.click()

                const meta = sides.right.getByRole('region', { name: 'Info' })
                await expect(meta.getByLabel('Topic')).toHaveText('sensors/123/data');

                // no breadcrumb: the template is marked in the list, which leads back to it
                await expect(breadcrumb).toHaveCount(0)
                await expect(list.entry('sensors/{sensorId}/data')).toHaveAttribute('aria-current', 'page')
            })

            await test.step('Visit message', async () => {

                await openFullView(rows.nth(0));

                const meta = page.getByRole('region', { name: 'Meta' })
                await expect(meta.getByLabel('Topic')).toHaveText('sensors/123/data');
                await expect(meta.getByLabel('Time')).not.toBeEmpty();
                await expect(meta.getByLabel('Client')).toHaveText('mqtt-client-2');
                await expect(meta.getByLabel('Content Type')).toHaveText('application/json');
                await expect(meta.getByLabel('Type of API')).toHaveText('MQTT');

                const value = page.getByRole('region', { name: 'Value' });
                await expect(value.getByLabel('Content Type')).toHaveText('application/json');
                await expect(value.getByLabel('Lines of Code')).toHaveText('4 lines');
                await expect(value.getByLabel('Size of Code')).toHaveText('67 B');
                await expect(value.getByLabel('Content', { exact: true })).toContainText('"temp": 33,');

                await test.step('Visit client mqtt-client-2', async () => {

                    await meta.getByLabel('Client').getByRole('link').click();

                    const info = page.getByRole('region', { name: 'Info' })
                    await expect(info.getByLabel('Client Id')).toHaveText('mqtt-client-2');
                    await expect(info.getByLabel('Address')).toHaveText('127.0.0.1:83374');
                    await expect(info.getByLabel('Broker')).toHaveText('localhost:1883');
                    await expect(info.getByLabel('Protocol Version')).toHaveText('5 (v5)');
                    await expect(info.getByLabel('Type of API')).toHaveText('MQTT');

                    const messages = page.getByRole('table', { name: 'Messages' });
                    const rows = messages.locator('tbody tr');
                    await expect(rows).toHaveCount(5);

                    await openFullView(rows.nth(0))

                })

                await meta.getByLabel('Topic').click();
                await sides.left.getByTestId('service-name').click()
            })

        })

        await test.step('Verify Clients', async () => {

            await page.getByRole('tab', { name: 'Clients' }).click();

            const clients = page.getByRole('table', { name: 'Clients' });
            const rows = clients.locator('tbody tr');
            await expect(rows).toHaveCount(2);
            await expect(await getCellByColumnName(clients, 'Client Id', rows.nth(0))).toHaveText('mqtt-client-1');
            await expect(await getCellByColumnName(clients, 'Address', rows.nth(0))).toHaveText('127.0.0.1:83374');
            await expect(await getCellByColumnName(clients, 'Protocol Version', rows.nth(0))).toHaveText('4 (v3.1.1)');

            await expect(await getCellByColumnName(clients, 'Client Id', rows.nth(1))).toHaveText('mqtt-client-2');
            await expect(await getCellByColumnName(clients, 'Address', rows.nth(1))).toHaveText('127.0.0.1:83374');
            await expect(await getCellByColumnName(clients, 'Protocol Version', rows.nth(1))).toHaveText('5 (v5)');

        })

    })
    
})

test.describe('MQTT Last column', () => {
    // the short format depends on today's date, the mock messages are from February 2026
    test.beforeEach(async ({ page }) => {
        await page.clock.setFixedTime(new Date(2026, 5, 1, 12, 0, 0))
    })

    test('shows the short format and the full timestamp as tooltip in the services table', async ({ page }) => {
        await page.goto('/dashboard/mqtt')

        const table = page.getByRole('table', { name: 'MQTT Clusters' })
        const cell = await getCellByColumnName(table, 'Last', table.locator('tbody tr').nth(0))
        await expect(cell).toHaveText(dayjs.unix(lastInstanceMessage).format('MM-DD HH:mm'))
        await expect(cell).toHaveAttribute('title', formatTimestamp(lastInstanceMessage))
    })

    // the list of the topics has no column Last: the log of a topic starts with a message and its time
    test('shows the time of the first message in the log of a topic, and in the table of the instances of a template', async ({ page }) => {
        await page.goto('/dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API')
        const list = new EntryListModel(page, 'topics')

        await list.entry('home/livingroom/temperature').click()

        const first = page.getByRole('table', { name: 'Messages' }).locator('tbody tr').first()
        await expect(first.locator('.log-time')).toHaveAttribute('title', formatDateTime('2026-02-13T09:49:25.482366+01:00'))

        await test.step('instances of a topic template', async () => {
            await list.entry('sensors/{sensorId}/data').click()

            await expect(page.getByLabel('Topic Template', { exact: true })).toHaveText('sensors/{sensorId}/data')
            const instances = page.getByRole('table', { name: 'Topics' })
            const instance = await getCellByColumnName(instances, 'Last', instances.locator('tbody tr').nth(0))
            await expect(instance).toHaveText(dayjs.unix(lastInstanceMessage).format('MM-DD HH:mm'))
            await expect(instance).toHaveAttribute('title', formatTimestamp(lastInstanceMessage))
        })
    })
})
