import { test, expect } from '../models/fixture-website'
import { DashboardModel } from '../models/dashboard'
import { ProtocolMetricsModel, demoDashboardPath } from '../models/protocol-metrics'
import { HttpRequestLogModel, HttpStreamLogModel, HttpWebhooksModel } from '../models/http'
import { badgeLineCount, getCellByColumnName } from '../helpers/table'

test.use({ colorScheme: 'light' })
// reset storage state
test.use({ storageState: { cookies: [], origins: [] } });

test('Visit Petstore Demo', async ({ page, baseURL }) => {
    if (baseURL === 'http://localhost:8080') {
        await page.goto('/dashboard')
    } else {
        await page.goto('/dashboard-demo')
    }

    await new DashboardModel(page).sidebar.getByRole('link', { name: 'Swagger Petstore' }).click();

    await test.step('Verify service info', async () => {

        const info = page.getByRole('region', { name: 'Info' });
        await expect(info.getByLabel('Name')).toHaveText('Swagger Petstore');
        await expect(info.getByLabel('Version')).toHaveText('1.0.0');
        await expect(info.getByLabel('Version')).toHaveText('1.0.0');
        await expect(info.getByLabel('Contact').getByRole('link')).toHaveAttribute('href', 'mailto:apiteam@swagger.io');
        await expect(info.getByLabel('Type of API')).toHaveText('HTTP');

        const description = page.getByLabel('Description');
        await expect(description).toContainText('This is a sample server Petstore server.');
        await expect(description.getByRole('link', { name: 'http://swagger.io'})).toBeVisible();
    });

    await test.step('Verify Servers', async () => {

        await page.getByRole('tab', { name: 'Servers' }).click();
        const table = page.getByRole('table', { name: 'Servers'});
        const rows = table.locator('tbody tr')
        await expect(await getCellByColumnName(table, 'Url', rows.nth(0))).toHaveText('http://localhost/petstore');
        await expect(await getCellByColumnName(table, 'Url', rows.nth(1))).toHaveText('http://petstore.swagger.io/v2');

    });

    await test.step('Verify Paths', async () => {

        await page.getByRole('tab', { name: 'Paths' }).click();
        const region = page.getByRole('region', { name: 'Paths' });
        await expect(region).toBeVisible();

        await expect(region.getByRole('checkbox', { name: 'All' })).toBeChecked();
        await expect(region.getByRole('checkbox', { name: 'pet' })).toBeChecked();
        await expect(region.getByRole('checkbox', { name: 'store' })).toBeChecked();
        await expect(region.getByRole('checkbox', { name: 'user' })).toBeChecked();

        const table = page.getByRole('table', { name: 'Paths' });
        await expect(table.locator('tbody tr')).toHaveCount(15);
        const row = table.locator('tbody tr').nth(0);
        await expect(await getCellByColumnName(table, 'Path', row)).toHaveText('/pet', { useInnerText: true });
        await expect(await getCellByColumnName(table, 'Operations', row)).toHaveText('POST PUT');
        await expect(await getCellByColumnName(table, 'Requests', row)).toHaveText('1');
        await expect(await getCellByColumnName(table, 'Failed', row)).toHaveText('0');
        // the recording is made today, so a request shows the time only; the full timestamp is the tooltip
        const lastRequest = await getCellByColumnName(table, 'Last', row);
        await expect(lastRequest).toHaveText(/^\d{2}:\d{2}:\d{2}$/);
        await expect(lastRequest).toHaveAttribute('title', /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);

        await test.step('Verify three methods of /pet/{petId} are on one line', async () => {
            await page.setViewportSize({ width: 1600, height: 900 });
            const petId = table.locator('tbody tr').filter({ has: page.getByRole('link', { name: '/pet/{petId}', exact: true }) });
            const operations = await getCellByColumnName(table, 'Operations', petId);
            await expect(operations).toHaveText('GET POST DELETE');
            expect(await badgeLineCount(operations)).toBe(1);
        });

        await region.getByRole('checkbox', { name: 'store' }).click();
        await region.getByRole('checkbox', { name: 'user' }).click();
        await expect(region.getByRole('checkbox', { name: 'All' })).not.toBeChecked();
        await expect(region.getByRole('checkbox', { name: 'pet' })).toBeChecked();
        await expect(region.getByRole('checkbox', { name: 'store' })).not.toBeChecked();
        await expect(region.getByRole('checkbox', { name: 'user' })).not.toBeChecked();

        await expect(table.locator('tbody tr')).toHaveCount(5);

        const deprecatedRow = table.locator('tbody tr').nth(4);
        const deprecated = deprecatedRow.getByRole('link', { name: '/pet/findByTags deprecated', exact: true });
        await expect(deprecated).toHaveCSS('text-decoration-line', 'line-through');
        await expect(deprecated).toHaveAttribute('title', 'deprecated');
    });

    await test.step('Verify Configs', async () => {

        await page.getByRole('tab', { name: 'Configs' }).click();
        const table = page.getByRole('table', { name: 'Configs' });
        const rows = table.locator('tbody tr');

        await expect(await getCellByColumnName(table, 'URL', rows.nth(0))).toContainText('/petstore.patch.yaml');
        await expect(await getCellByColumnName(table, 'Provider', rows.nth(0))).toHaveText('File');

        await expect(await getCellByColumnName(table, 'URL', rows.nth(1))).toContainText('/petstore.yaml');
        await expect(await getCellByColumnName(table, 'Provider', rows.nth(1))).toHaveText('File');

        await expect(await getCellByColumnName(table, 'URL', rows.nth(2))).toContainText('/z.petstore.fix.yaml');
        await expect(await getCellByColumnName(table, 'Provider', rows.nth(2))).toHaveText('File');

    });

    await test.step('Verify Recent Requests', async () => {

        await page.getByRole('tab', { name: 'Requests', exact: true }).click();
        const log = new HttpRequestLogModel(page)
        const rows = log.rows;

        await expect(rows).toHaveCount(17);
        const link = (n: number) => log.cell(rows.nth(n), 'Request').getByRole('link');
        await expect(link(14).locator('.badge')).toHaveText('POST');
        await expect(link(14)).toHaveAttribute('title', 'http://localhost/v2/pet');
        await expect(log.cell(rows.nth(14), 'Status')).toHaveText('200 OK');

        await expect(link(15).locator('.badge')).toHaveText('GET');
        await expect(link(15)).toHaveAttribute('title', 'http://localhost/v2/pet/10');
        await expect(log.cell(rows.nth(15), 'Status')).toHaveText('200 OK');

        let popover = await log.openAddFilter('Method')
        await popover.getByRole('combobox', { name: 'Method' }).selectOption('GET');
        await expect(rows).toHaveCount(12);

        await popover.getByRole('button', { name: 'Select several' }).click();
        await popover.getByRole('checkbox', { name: 'GET' }).click();
        await expect(rows).toHaveCount(0);

        await page.keyboard.press('Escape');
        await log.chips.getByRole('button', { name: /^Remove Method/ }).click();
        await expect(log.chips).toHaveCount(0);
        await expect(rows).toHaveCount(17);

        popover = await log.openAddFilter('URL');
        await popover.getByRole('textbox', { name: 'URL filter'}).fill('/pet/10');
        await expect(rows).toHaveCount(1);

        await page.keyboard.press('Escape');
        await expect(log.chips).toHaveText(['URL: /pet/10']);
    });

    await test.step('Verify /pet/{petId}', async () => {
        await page.getByRole('tab', { name: 'Paths' }).click();
        await page.getByText('/pet/{petId}', { exact: true }).click()

        await expect(page.getByLabel('Path', { exact: true })).toHaveText('/pet/{petId}')

        const region = page.getByRole('region', { name: 'Methods' });
        await expect(region).toBeVisible();

        const table = page.getByRole('table', { name: 'Methods' });
        const rows = table.locator('tbody tr');
        await expect(rows).toHaveCount(3);
        await expect(await getCellByColumnName(table, 'Method', rows.nth(0))).toHaveText('DELETE');
        await expect(await getCellByColumnName(table, 'Operation ID', rows.nth(0))).toHaveText('deletePet');
        await expect(await getCellByColumnName(table, 'Summary', rows.nth(0))).toHaveText('Deletes a pet');
        await expect(await getCellByColumnName(table, 'Last', rows.nth(0))).toHaveText('-');
        await expect(await getCellByColumnName(table, 'Req / Err', rows.nth(0))).toHaveText('0 / 0');

        await expect(await getCellByColumnName(table, 'Method', rows.nth(1))).toHaveText('GET');
        await expect(await getCellByColumnName(table, 'Operation ID', rows.nth(1))).toHaveText('getPetById');
        await expect(await getCellByColumnName(table, 'Summary', rows.nth(1))).toHaveText('Find pet by ID');
        const lastRequest = await getCellByColumnName(table, 'Last', rows.nth(1));
        await expect(lastRequest).toHaveText(/^\d{2}:\d{2}:\d{2}$/);
        await expect(lastRequest).toHaveAttribute('title', /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);
        await expect(await getCellByColumnName(table, 'Req / Err', rows.nth(1))).toHaveText('2 / 0');

        await expect(await getCellByColumnName(table, 'Method', rows.nth(2))).toHaveText('POST');
        await expect(await getCellByColumnName(table, 'Operation ID', rows.nth(2))).toHaveText('updatePetWithForm');
        await expect(await getCellByColumnName(table, 'Summary', rows.nth(2))).toHaveText('Updates a pet in the store with form data');
        await expect(await getCellByColumnName(table, 'Last', rows.nth(2))).toHaveText('-');
        await expect(await getCellByColumnName(table, 'Req / Err', rows.nth(2))).toHaveText('0 / 0');

        const requests = page.getByRole('table', { name: 'Recent Requests' });
        await expect(requests.locator('tbody tr')).toHaveCount(2);
    });

    await test.step('Verify DELETE /pet/{petId}', async () => {
        await page.getByText('DELETE', { exact: true }).click()

        await expect(page.getByLabel('Operation', { exact: true })).toHaveText('DELETE /pet/{petId}');
        await expect(page.getByLabel('Operation ID')).toHaveText('deletePet');
        await expect(page.getByLabel('Summary')).toHaveText('Deletes a pet');

        await test.step('Verify request', async () => {

            const request = page.getByRole('region', { name: 'Request' });
            await expect(request.getByRole('tab', { name: 'Body' })).toBeDisabled();
            await expect(request.getByRole('tab', { name: 'Parameters' })).not.toBeDisabled();
            await expect(request.getByRole('tab', { name: 'Security' })).not.toBeDisabled();
            await expect(request.getByRole('tabpanel', { name: 'Parameters' })).toBeVisible();
            
            const parameters = request.getByRole('table', { name: 'Parameters' });
            const rows = parameters.locator('tbody tr');
            await expect(rows).toHaveCount(2)

            await test.step('Verify parameters', async () => {

                await expect(await getCellByColumnName(parameters, 'Name', rows.nth(0))).toHaveText('petId');
                await expect(await getCellByColumnName(parameters, 'Location', rows.nth(0))).toHaveText('path');
                await expect(await getCellByColumnName(parameters, 'Type', rows.nth(0))).toHaveText('integer');
                await expect(await getCellByColumnName(parameters, 'Required', rows.nth(0))).toHaveText('true');
                await expect(await getCellByColumnName(parameters, 'Description', rows.nth(0))).toHaveText('Pet id to delete');

                await rows.nth(0).click();
                const dialog = page.getByRole('dialog', { name: 'Parameter Details' });
                await expect(dialog.getByLabel('Name')).toHaveText('petId');
                await expect(dialog.getByLabel('Location')).toHaveText('path');
                await expect(dialog.getByLabel('Required')).toHaveText('true');
                await expect(dialog.getByLabel('Style')).toHaveText('simple');
                await expect(dialog.getByLabel('Explode')).toHaveText('false');
                await expect(dialog.getByLabel('Allow Reserved')).toHaveText('false');
                await expect(dialog.getByLabel('Description')).toHaveText('Pet id to delete');
                await dialog.getByRole('button', { name: 'Close' }).click();

            });

            await request.getByRole('tab', { name: 'Security' }).click();
            const security = request.getByRole('tabpanel', { name: 'Security' });
            await expect(security).toBeVisible();
            await expect(security.getByLabel('Name')).toHaveText('petstore_auth');
            await expect(security.getByLabel('Type')).toHaveText('oauth2');
            await expect(security.getByLabel('Scopes')).toHaveText('write:pets, read:pets');
            const flows = security.getByRole('table', { name: 'Flows' });
            await expect(flows.locator('tbody tr')).toHaveCount(1);
            await expect(await getCellByColumnName(flows, 'Type')).toHaveText('implicit');
            await expect(await getCellByColumnName(flows, 'Scopes')).toHaveText('read:petswrite:pets');
            await expect(await getCellByColumnName(flows, 'Authorization URL')).toHaveText('http://petstore.swagger.io/oauth/dialog');

        });

        await test.step('Verify response', async () => {
            
            const response = page.getByRole('region', { name: 'Response' });
            await expect(response.getByRole('tab', { name: '400 Bad Request' })).toBeVisible();
            await expect(response.getByRole('tab', { name: '404 Not Found' })).toBeVisible();
            
            const tab400 = response.getByRole('tabpanel', { name: '400 Bad Request' });
            await expect(tab400).toBeVisible();
            await expect(tab400.getByLabel('Description')).toHaveText('Invalid ID supplied');

            await response.getByRole('tab', { name: '404 Not Found' }).click();
            const tab404 = response.getByRole('tabpanel', { name: '404 Not Found' });
            await expect(tab404).toBeVisible();
            await expect(tab404.getByLabel('Description')).toHaveText('Pet not found');

        });
    });
});

test('Webhooks of the Petstore demo', async ({ page, baseURL }) => {
    await page.goto(`${demoDashboardPath(baseURL)}/http/services/Swagger%20Petstore`)

    const webhooks = new HttpWebhooksModel(page)
    await webhooks.tab.click()

    await test.step('lists the webhook', async () => {
        await expect(webhooks.rows).toHaveCount(1)
        await expect(webhooks.cell(webhooks.rows.nth(0), 'Webhook')).toHaveText('newUser')
        await expect(webhooks.cell(webhooks.rows.nth(0), 'Operations')).toHaveText('POST')
        await expect(webhooks.cell(webhooks.rows.nth(0), 'Summary')).toHaveText('A user was created')
    })

    await test.step('lists one successful and one failed call, newest first', async () => {
        const { calls } = webhooks
        await expect(calls.rows).toHaveCount(2)
        await expect(calls.cell(calls.rows.nth(0), 'Webhook')).toHaveText('newUser')
        await expect(calls.cell(calls.rows.nth(0), 'URL')).toHaveText('http://localhost:1/hooks')
        await expect(calls.cell(calls.rows.nth(0), 'Status Code')).toHaveText('failed')
        await expect(calls.cell(calls.rows.nth(1), 'URL')).toHaveText('http://localhost/v2/user')
        await expect(calls.cell(calls.rows.nth(1), 'Status Code')).toHaveText('200 OK')
    })

    await test.step('shows the error of the failed call', async () => {
        const { calls } = webhooks
        await calls.cell(calls.rows.nth(0), 'Time').click()
        await expect(calls.panel.element).toContainText('Not delivered')
        await expect(calls.panel.element).toContainText('connection refused')
    })
})

test('Streaming of the Petstore demo', async ({ page, baseURL }) => {
    await page.goto(`${demoDashboardPath(baseURL)}/http/services/Swagger%20Petstore`)

    const streams = new HttpStreamLogModel(page)
    await streams.tab.click()

    await test.step('lists the order status feed', async () => {
        await expect(streams.rows).toHaveCount(1)
        const row = streams.rows.nth(0)
        await expect(streams.cell(row, 'Method')).toHaveText('GET')
        await expect(streams.cell(row, 'URL')).toHaveText('http://localhost/v2/store/order/2/events')
        await expect(streams.cell(row, 'Format')).toHaveText('SSE')
        await expect(streams.cell(row, 'Events')).toHaveText('4')
    })

    await test.step('lists the messages of the feed, newest first', async () => {
        await streams.cell(streams.rows.nth(0), 'Format').click()
        const events = streams.panel.element.getByRole('table', { name: 'Events' })
        await expect(events.getByRole('row')).toHaveCount(5)
        await expect(events.getByRole('row').nth(1)).toContainText('delivered')
        await expect(events.getByRole('row').nth(4)).toContainText('placed')
    })

    await test.step('marks the stream in the request log', async () => {
        await page.getByRole('tab', { name: 'Requests', exact: true }).click()
        const requests = new HttpRequestLogModel(page)
        await expect(requests.rows.filter({ hasText: 'stream' })).toHaveCount(1)
        await expect(requests.rows.filter({ has: page.locator('.request-flag', { hasText: 'stream' }) })).toContainText('/v2/store/order/2/events')
    })
})

test('Metric tiles of the http page', async ({ page, baseURL }) => {
    await page.goto(`${demoDashboardPath(baseURL)}/http`)
    const { count, second, last } = new ProtocolMetricsModel(page, 'http')

    // the login without a password counts as request and as error
    await expect(count.value).toHaveText('17')
    await expect(second.value).toHaveText('1')
    await expect(second.additional).toHaveText('5.9 %')
    // the recording is renewed on every build, so only the format of the time is fixed
    await expect(last.value).toHaveText(/ ago$/)
    await expect(last.additional).toHaveText(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
})

test('Override card of the Petstore demo is disabled', async ({ page, baseURL }) => {
    // only the recording is read-only, a running Mokapi can set the override
    test.skip(baseURL === 'http://localhost:8080', 'a live Mokapi allows overrides')
    await page.goto(`${demoDashboardPath(baseURL)}/http/services/Swagger%20Petstore/paths/pet/%7BpetId%7D/get`)

    const card = page.getByRole('region', { name: 'Override' })
    await expect(card).toBeVisible()
    await expect(card).toContainText('Overrides are not available in the demo.')
    await expect(card.getByLabel('Status', { exact: true })).toBeDisabled()
    await expect(card.getByLabel('Delay')).toBeDisabled()
    await expect(card.getByRole('button', { name: 'Apply' })).toBeDisabled()
    await expect(card.getByRole('button', { name: 'Remove' })).toBeDisabled()
    await expect(card.getByRole('button', { name: 'Show as script' })).toBeDisabled()
})
