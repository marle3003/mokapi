import dayjs from 'dayjs'
import { test, expect } from '../../models/fixture-dashboard'
import { getCellByColumnName, getCellByName } from '../../helpers/table'
import { useWebsocketMessages } from '../../components/websocket'
import { formatTimestamp } from '../../helpers/format'

// Mock timestamps (e2e/mocks/metrics.ts), all from February 2026
const lastChatMessage = 1770972720
const lastChatTemplateMessage = 1770972730

test('Visit Websocket overview', async ({ page }) => {
    const { openFullView } = useWebsocketMessages(page)
    await page.goto('/dashboard')
    const breadcrumb = page.getByRole('navigation', { name: 'Breadcrumb' })

    await test.step('Verify Dashboard', async () => {

        const dashboard = page.getByRole('region', { name: 'Dashboard' })

        await expect(page.getByLabel('Websocket Messages')).toHaveText('12')

        const table = page.getByRole('table', { name: 'Websocket Services' });
        const rows = table.locator('tbody tr');
        await expect(rows).toHaveCount(1);
        await expect(await getCellByColumnName(table, 'Name', rows.nth(0))).toHaveText('WebSocket Chat API');
        await expect(table.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last message');
        await expect(await getCellByColumnName(table, 'Last', rows.nth(0))).not.toHaveText('-');

        await dashboard.getByRole('link', { name: 'Websocket', exact: true }).click()
        await expect(page.getByRole('table', { name: 'Recent Messages' })).toBeVisible()

    })

    await test.step('Visit WebSocket Chat API', async () => {

        await page.getByText('WebSocket Chat API').click();

        const region = page.getByRole('region', { name: 'Info' });
        await expect(region.getByLabel('Name')).toHaveText('WebSocket Chat API')
        await expect(region.getByLabel('Description')).toHaveText('A simple chat app mocked over WebSocket. Clients open a single connection to /chat and exchange text frames in real time.')

        const table = page.getByRole('table', { name: 'Paths' });
        const rows = table.locator('tbody tr');
        await expect(rows).toHaveCount(2);
        await expect(await getCellByColumnName(table, 'Path', rows.nth(0))).toHaveText('/chat');
        await expect(await getCellByColumnName(table, 'Summary', rows.nth(0))).toHaveText('Single WS endpoint carrying all chat messages');
        await expect(table.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last message');
        await expect(await getCellByColumnName(table, 'Last', rows.nth(0))).not.toHaveText('-');
        await expect(await getCellByColumnName(table, 'Messages', rows.nth(0))).toHaveText('5');

        await expect(await getCellByColumnName(table, 'Path', rows.nth(1))).toHaveText('Template /chats/{chatId}, 2 paths');
        await expect(await getCellByColumnName(table, 'Summary', rows.nth(1))).toHaveText('');
        await expect(await getCellByColumnName(table, 'Last', rows.nth(1))).not.toHaveText('-');
        await expect(await getCellByColumnName(table, 'Messages', rows.nth(1))).toHaveText('7');

        await test.step('Visit /chat', async () => {
            const topics = page.getByRole('table', { name: 'Paths' });
            await topics.getByText('/chat', { exact: true }).click();

            await expect(page.getByLabel('Path', { exact: true })).toHaveText('/chat');
            await expect(page.getByLabel('Summary')).toHaveText('Single WS endpoint carrying all chat messages');
            await expect(page.getByLabel('Type of API')).toHaveText('Websocket');

            const messages = page.getByRole('table', { name: 'Messages' });
            const rows = messages.locator('tbody tr');
            await expect(rows).toHaveCount(5);
            await expect(await getCellByColumnName(messages, 'Value', rows.nth(0))).toHaveText('{"userId":"alice","username":"Alice","text":"Hello, world!","timestamp":"2026-02-13T09:49:25.482366+01:00"}');
            await expect(await getCellByColumnName(messages, 'Time', rows.nth(0))).not.toBeEmpty();

            await test.step('Visit message', async () => {

                await openFullView(rows.nth(0));

                const meta = page.getByRole('region', { name: 'Meta' })
                await expect(meta.getByLabel('Path')).toHaveText('/chat');
                await expect(meta.getByLabel('Time')).not.toBeEmpty();
                await expect(meta.getByLabel('Client')).toHaveText('127.0.0.1:53211');
                await expect(meta.getByLabel('Content Type')).toHaveText('application/json');
                await expect(meta.getByLabel('Service Type')).toHaveText('Websocket');

                const value = page.getByRole('region', { name: 'Value' });
                await expect(value.getByLabel('Content Type')).toHaveText('application/json');
                await expect(value.getByLabel('Lines of Code')).toHaveText('6 lines');
                await expect(value.getByLabel('Size of Code')).toHaveText('124 B');
                await expect(value.getByLabel('Content', { exact: true })).toContainText('"userId": "alice",');

                await test.step('Visit client 127.0.0.1:53211', async () => {

                    await meta.getByLabel('Client').getByRole('link').click();

                    const info = page.getByRole('region', { name: 'Info' })
                    await expect(info.getByLabel('Client Address')).toHaveText('127.0.0.1:53211');
                    await expect(info.getByLabel('Server')).toHaveText('localhost:8080');
                    await expect(info.getByLabel('Type of API')).toHaveText('Websocket');

                    const tblMessages = page.getByRole('table', { name: 'Messages' });
                    const messages = tblMessages.locator('tbody tr');
                    await expect(messages).toHaveCount(6);

                    const tblRequests = page.getByRole('table', { name: 'Requests' });
                    const requests = tblRequests.locator('tbody tr');
                    await expect(requests).toHaveCount(1);
                    await expect(await getCellByColumnName(tblRequests, 'Type', requests.nth(0))).toHaveText('Connect')
                    await expect(await getCellByColumnName(tblRequests, 'Channel', requests.nth(0))).toHaveText('/chats/general')
                    await expect(await getCellByColumnName(tblRequests, 'Reason', requests.nth(0))).toHaveText('')
                    await expect(await getCellByColumnName(tblRequests, 'Closed By', requests.nth(0))).toHaveText('')
                    await expect(await getCellByColumnName(tblRequests, 'Time', requests.nth(0))).not.toBeEmpty()

                    await openFullView(messages.nth(0))

                })

                await page.getByRole('region', { name: 'Meta' }).getByLabel('Path').click();
                await breadcrumb.getByRole('link', { name: 'WebSocket Chat API' }).click()
            })

        })

        await test.step('Visit chats/{chatId}', async () => {
            const topics = page.getByRole('table', { name: 'Paths' });
            await topics.getByText('/chats/{chatId}').click();

            await expect(page.getByLabel('Path Template', { exact: true })).toHaveText('/chats/{chatId}');
            await expect(page.getByLabel('Title')).not.toBeVisible();
            await expect(page.getByLabel('Summary')).not.toBeVisible();
            await expect(page.getByLabel('Description')).not.toBeVisible();
            await expect(page.getByLabel('Type of API')).toHaveText('Websocket');

            const instances = page.getByRole('table', { name: 'Paths' })
            const instance = instances.locator('tbody tr').nth(0);
            await expect(await getCellByColumnName(instances, 'Path', instance)).toContainText('/chats/1234')
            await expect(instances.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last message')
            await expect(await getCellByColumnName(instances, 'Last', instance)).not.toHaveText('-')
            await expect(await getCellByColumnName(instances, 'Messages', instance)).toContainText('4')

            const messages = page.getByRole('table', { name: 'Messages' });
            const rows = messages.locator('tbody tr');
            await expect(rows).toHaveCount(7);
            let channel = await getCellByColumnName(messages, 'Path', rows.nth(0))
            await expect(channel).toHaveText('/chats/1234');
            await expect(channel.getByRole('img')).not.toBeVisible();
            await expect(await getCellByColumnName(messages, 'Value', rows.nth(0))).toHaveText('{"userId":"carol","username":"Carol","text":"Hi Alice!","timestamp":"2026-02-13T09:49:26.100000+01:00"}');
            await expect(await getCellByColumnName(messages, 'Time', rows.nth(0))).not.toBeEmpty();

            channel = await getCellByColumnName(messages, 'Path', rows.nth(1))
            await expect(channel).toHaveText('/chats/1234');
            await expect(channel.getByRole('img')).toBeVisible();
            await expect(await getCellByColumnName(messages, 'Value', rows.nth(1))).toHaveText('{"bar": "not a number"}');
            await expect(await getCellByColumnName(messages, 'Time', rows.nth(1))).not.toBeEmpty();

            await test.step('Visit instance', async() => {
                await instance.click()

                const meta = page.getByRole('region', { name: 'Info' })
                await expect(meta.getByLabel('Path')).toHaveText('/chats/1234');

                await expect(breadcrumb).toContainText('/chats/{chatId}')
                await expect(breadcrumb).toContainText('/chats/1234')
            })

            await test.step('Visit message', async () => {

                await openFullView(rows.nth(0));

                const meta = page.getByRole('region', { name: 'Meta' })
                await expect(meta.getByLabel('Path')).toHaveText('/chats/1234');
                await expect(meta.getByLabel('Time')).not.toBeEmpty();
                await expect(meta.getByLabel('Client')).toHaveText('127.0.0.1:53298');
                await expect(meta.getByLabel('Content Type')).toHaveText('application/json');
                await expect(meta.getByLabel('Service Type')).toHaveText('Websocket');

                const value = page.getByRole('region', { name: 'Value' });
                await expect(value.getByLabel('Content Type')).toHaveText('application/json');
                await expect(value.getByLabel('Lines of Code')).toHaveText('6 lines');
                await expect(value.getByLabel('Size of Code')).toHaveText('120 B');
                await expect(value.getByLabel('Content', { exact: true })).toContainText('"userId": "carol",');

                await test.step('Visit client 127.0.0.1:53298', async () => {

                    await meta.getByLabel('Client').getByRole('link').click();

                    const info = page.getByRole('region', { name: 'Info' })
                    await expect(info.getByLabel('Client')).toHaveText('127.0.0.1:53298');
                    await expect(info.getByLabel('Service')).toHaveText('WebSocket Chat API');
                    await expect(info.getByLabel('Server')).toHaveText('localhost:8080');
                    await expect(info.getByLabel('Type of API')).toHaveText('Websocket');

                    const messages = page.getByRole('table', { name: 'Messages' });
                    const rows = messages.locator('tbody tr');
                    await expect(rows).toHaveCount(6);

                    await openFullView(rows.nth(1))

                })

                await meta.getByLabel('Path').click();
            })

            await test.step('Visit invalid message', async () => {

                await openFullView(rows.nth(1));

                const validationErrors = page.getByRole('region', { name: 'Validation Errors' })

                const table = validationErrors.getByRole('table', { name: 'Validation Errors' });
                const errors = table.getByRole('rowgroup');
                await expect(errors).toHaveCount(2);
                await expect(await getCellByName(table, 'Message Id', errors.nth(0))).toHaveText('ChatMessage');
                await expect(await getCellByName(table, 'Error', errors.nth(0))).toHaveText('Validation error count 1');

                await expect(await getCellByName(table, 'Message Id', errors.nth(1))).toHaveText('Foo');
                await expect(await getCellByName(table, 'Error', errors.nth(1))).toHaveText('Validation error count 2');

                await test.step('check first validation error', async () => {
                    await (await getCellByName(table, 'Message Id', errors.nth(0))).click()
                    const list = page.getByRole('list', { name: 'Validation error' })
                    await expect(list.getByRole('listitem')).toHaveCount(1)
                    await page.getByRole('button', { name: 'Validate'}).click()
                    const dialog = page.getByRole('dialog')
                    await expect(dialog.getByRole('region', { name: 'Content' })).toContainText('{"bar": "not a number"}')
                    await dialog.getByRole('button', { name: 'Close' }).click()
                })

                
                const meta = page.getByRole('region', { name: 'Meta' })
                await expect(meta.getByLabel('Path')).toHaveText('/chats/1234');
                await expect(meta.getByLabel('Time')).not.toBeEmpty();
                await expect(meta.getByLabel('Client')).toHaveText('127.0.0.1:53298');
                await expect(meta.getByLabel('Content Type')).toHaveText('-');
                await expect(meta.getByLabel('Service Type')).toHaveText('Websocket');

                const value = page.getByRole('region', { name: 'Value' });
                await expect(value.getByLabel('Content Type')).not.toBeVisible();
                await expect(value.getByLabel('Lines of Code')).toHaveText('1 lines');
                await expect(value.getByLabel('Size of Code')).toHaveText('23 B');
                await expect(value.getByLabel('Content', { exact: true })).toContainText('{"bar": "not a number"}');

                await meta.getByLabel('Path').click();
            })
            
            await breadcrumb.getByRole('link', { name: 'WebSocket Chat API' }).click()

        })

        await test.step('Verify Clients', async () => {

            await page.getByRole('tab', { name: 'Clients' }).click();

            const clients = page.getByRole('table', { name: 'Clients' });
            const rows = clients.locator('tbody tr');
            await expect(rows).toHaveCount(3);
            await expect(await getCellByColumnName(clients, 'Address', rows.nth(0))).toHaveText('127.0.0.1:53200');

            await expect(await getCellByColumnName(clients, 'Address', rows.nth(1))).toHaveText('127.0.0.1:53211')

            await expect(await getCellByColumnName(clients, 'Address', rows.nth(2))).toHaveText('127.0.0.1:53298')

        })

    })
    
})

test.describe('Websocket Last column', () => {
    // the short format depends on today's date, the mock messages are from February 2026
    test.beforeEach(async ({ page }) => {
        await page.clock.setFixedTime(new Date(2026, 5, 1, 12, 0, 0))
    })

    test('shows the short format and the full timestamp as tooltip in the services table', async ({ page }) => {
        await page.goto('/dashboard/websocket')

        const table = page.getByRole('table', { name: 'Websocket Services' })
        const cell = await getCellByColumnName(table, 'Last', table.locator('tbody tr').nth(0))
        await expect(cell).toHaveText(dayjs.unix(lastChatTemplateMessage).format('MM-DD HH:mm'))
        await expect(cell).toHaveAttribute('title', formatTimestamp(lastChatTemplateMessage))
    })

    test('shows the short format and the full timestamp as tooltip in the paths table', async ({ page }) => {
        await page.goto('/dashboard/websocket')
        await page.getByText('WebSocket Chat API').click()

        const table = page.getByRole('table', { name: 'Paths' })
        const rows = table.locator('tbody tr')
        const chat = await getCellByColumnName(table, 'Last', rows.nth(0))
        await expect(chat).toHaveText(dayjs.unix(lastChatMessage).format('MM-DD HH:mm'))
        await expect(chat).toHaveAttribute('title', formatTimestamp(lastChatMessage))
        const template = await getCellByColumnName(table, 'Last', rows.nth(1))
        await expect(template).toHaveText(dayjs.unix(lastChatTemplateMessage).format('MM-DD HH:mm'))
        await expect(template).toHaveAttribute('title', formatTimestamp(lastChatTemplateMessage))

        await test.step('instances of a path template', async () => {
            await table.getByText('/chats/{chatId}').click()
            await expect(page.getByLabel('Path Template', { exact: true })).toHaveText('/chats/{chatId}')

            const instances = page.getByRole('table', { name: 'Paths' })
            const instance = await getCellByColumnName(instances, 'Last', instances.locator('tbody tr').nth(0))
            await expect(instance).toHaveText(dayjs.unix(lastChatTemplateMessage).format('MM-DD HH:mm'))
            await expect(instance).toHaveAttribute('title', formatTimestamp(lastChatTemplateMessage))
        })
    })
})
