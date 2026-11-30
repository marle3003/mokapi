import { test, expect } from '../models/fixture-dashboard'
import { DashboardModel } from '../models/dashboard'
import { layoutLocators } from '../models/layout'
import { ProtocolMetricsModel, demoDashboardPath } from '../models/protocol-metrics'
import { getCellByColumnName } from '../helpers/table'
import { useMqttMessages } from '../components/mqtt'

test('Visit MQTT overview', async ({ page, baseURL }) => {
    if (baseURL === 'http://localhost:8080') {
        await page.goto('/dashboard')
    } else {
        await page.goto('/dashboard-demo')
    }
    const { sidebar } = new DashboardModel(page)
    const { breadcrumb } = layoutLocators(page)
    const { openFullView } = useMqttMessages(page)

    await test.step('Verify Dashboard', async () => {

        await expect(page.getByLabel('MQTT Messages')).toHaveText('1')

        // the overview shows only the metrics, the services are on the protocol page
        await expect(page.getByRole('table', { name: 'MQTT Clusters' })).toHaveCount(0)

        await sidebar.getByRole('link', { name: 'MQTT', exact: true }).click()
        await expect(page.getByRole('table', { name: 'Recent Messages' })).toBeVisible()

        const table = page.getByRole('table', { name: 'MQTT Clusters' });
        const rows = table.locator('tbody tr');
        await expect(rows).toHaveCount(1);
        await expect(await getCellByColumnName(table, 'Name', rows.nth(0))).toHaveText('Smart Home MQTT API');

    })

    await test.step('Visit Smart Home MQTT API', async () => {

        await sidebar.getByRole('link', { name: 'Smart Home MQTT API' }).click();

        const region = page.getByRole('region', { name: 'Info' });
        await expect(region.getByLabel('Name')).toHaveText('Smart Home MQTT API')
        await expect(region.getByLabel('Description')).toHaveText('Example specification for controlling sensors via MQTT.')

        const table = page.getByRole('table', { name: 'Topics' });
        const rows = table.locator('tbody tr');
        await expect(rows).toHaveCount(1);

        await expect(await getCellByColumnName(table, 'Name', rows.nth(0))).toHaveText('Template sensors/{sensorId}/data, 1 topic');
        await expect(await getCellByColumnName(table, 'Summary', rows.nth(0))).toHaveText('');
        await expect(await getCellByColumnName(table, 'Last Message', rows.nth(0))).not.toBeEmpty();
        await expect(await getCellByColumnName(table, 'Messages', rows.nth(0))).toHaveText('1');

        await test.step('Visit sensors/{sensorId}/data', async () => {
            const topics = page.getByRole('table', { name: 'Topics' });
            await topics.getByText('sensors/{sensorId}/data').click();

            await expect(page.getByLabel('Topic Template', { exact: true })).toHaveText('sensors/{sensorId}/data');
            await expect(page.getByLabel('Description')).not.toBeVisible();
            await expect(page.getByLabel('Type of API')).toHaveText('MQTT');

            let rows = topics.locator('tbody tr');
            await expect(rows).toHaveCount(1);
            await expect(await getCellByColumnName(topics, 'Topic', rows.nth(0))).toHaveText('sensors/12345/data');
            await expect(await getCellByColumnName(topics, 'Last Message', rows.nth(0))).not.toBeEmpty();
            await expect(await getCellByColumnName(topics, 'Messages', rows.nth(0))).toHaveText('1')

            const messages = page.getByRole('table', { name: 'Messages' });

            await test.step('Visit sensors/12345/data', async () => {
                await rows.nth(0).click();

                await expect(page.getByLabel('Topic', { exact: true })).toHaveText('sensors/12345/data');
                await expect(page.getByLabel('Description')).not.toBeVisible();
                await expect(page.getByLabel('Type of API')).toHaveText('MQTT');
                await expect(messages.locator('tbody tr')).toHaveCount(1);

                await breadcrumb.getByRole('link', { name: 'sensors/{sensorId}/data' }).click();

            });

            
            rows = messages.locator('tbody tr');
            await expect(rows).toHaveCount(1);
            await expect(await getCellByColumnName(messages, 'Topic', rows.nth(0))).toHaveText('sensors/12345/data');
            await expect(await getCellByColumnName(messages, 'Value', rows.nth(0))).toContainText('{"temp":24,"timestamp":"');
            await expect(await getCellByColumnName(messages, 'Time', rows.nth(0))).not.toBeEmpty();

            await test.step('Visit message', async () => {

                await openFullView(rows.nth(0));

                const meta = page.getByRole('region', { name: 'Meta' })
                await expect(meta.getByLabel('Topic')).toHaveText('sensors/12345/data');
                await expect(meta.getByLabel('Time')).not.toBeEmpty();
                await expect(meta.getByLabel('Client')).toContainText('mqttjs');
                await expect(meta.getByLabel('Content Type')).toHaveText('application/json');
                await expect(meta.getByLabel('Service Type')).toHaveText('MQTT');

                const value = page.getByRole('region', { name: 'Value' });
                await expect(value.getByLabel('Content Type')).toHaveText('application/json');
                await expect(value.getByLabel('Lines of Code')).toHaveText('4 lines');
                await expect(value.getByLabel('Size of Code')).toHaveText('67 B');
                await expect(value.getByLabel('Content', { exact: true })).toContainText('"temp": 24,');

                await test.step('Visit client', async () => {

                    await meta.getByLabel('Client').getByRole('link').click();

                    const info = page.getByRole('region', { name: 'Info' })
                    await expect(info.getByLabel('Client Id')).toContainText('mqttjs');
                    await expect(info.getByLabel('Address')).not.toBeEmpty();
                    await expect(info.getByLabel('Broker')).toContainText(':1883');
                    await expect(info.getByLabel('Protocol Version')).toHaveText('4 (v3.1.1)');
                    await expect(info.getByLabel('Type of API')).toHaveText('MQTT');

                    const messages = page.getByRole('table', { name: 'Messages' });
                    const rows = messages.locator('tbody tr');
                    await expect(rows).toHaveCount(1);

                    await openFullView(rows.nth(0))

                })

                await meta.getByLabel('Topic').click();
                await sidebar.getByRole('link', { name: 'Smart Home MQTT API' }).click();
            })

        })

        await test.step('Verify Clients', async () => {

            await page.getByRole('tab', { name: 'Clients' }).click();

            const clients = page.getByRole('table', { name: 'Clients' });
            const rows = clients.locator('tbody tr');
            await expect(rows).toHaveCount(1);
            await expect(await getCellByColumnName(clients, 'Client Id', rows.nth(0))).toContainText('mqttjs');
            await expect(await getCellByColumnName(clients, 'Address', rows.nth(0))).not.toBeEmpty();
            await expect(await getCellByColumnName(clients, 'Protocol Version', rows.nth(0))).toHaveText('4 (v3.1.1)');

        })

        await test.step('Verify Messages', async () => {

            await page.getByRole('tab', { name: 'Messages', exact: true }).click();

            const messages = page.getByRole('region', { name: 'Recent Messages' }).getByRole('table', { name: 'Recent Messages' });
            await expect(messages.locator('tbody tr')).toHaveCount(1);
            await expect(page.getByRole('link', { name: 'Open as tab' })).toBeVisible();

        })

    })
    
})

test('Metric tiles of the mqtt page', async ({ page, baseURL }) => {
    await page.goto(`${demoDashboardPath(baseURL)}/mqtt`)
    const { count, second, last } = new ProtocolMetricsModel(page, 'mqtt')

    await expect(count.value).toHaveText('1')
    await expect(second.value).toHaveText('1')
    // the recording is renewed on every build, so only the format of the time is fixed
    await expect(last.value).toHaveText(/ ago$/)
    await expect(last.additional).toHaveText(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
})
