import { test, expect } from '../models/fixture-website'
import { DashboardModel } from '../models/dashboard'
import { ProtocolMetricsModel, demoDashboardPath } from '../models/protocol-metrics'
import { EntryListModel } from '../models/entry-list'
import { HttpOperationModel, HttpPathModel, HttpRequestLogModel, HttpStreamLogModel, HttpWebhooksModel } from '../models/http'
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

        const header = page.getByRole('region', { name: 'Service header' });
        await expect(header.getByTestId('service-name')).toHaveText('Swagger Petstore');
        await expect(header.getByTestId('service-type')).toHaveText('HTTP');

        // without a selection the right side shows the overview of the service
        const facts = page.getByRole('region', { name: 'Facts' });
        await expect(facts.getByLabel('Version')).toHaveText('1.0.0');
        await expect(facts.getByLabel('Contact').getByRole('link')).toHaveAttribute('href', 'mailto:apiteam@swagger.io');

        const description = facts.getByLabel('Description');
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
        const list = new EntryListModel(page);
        await expect(list.region).toBeVisible();

        await expect(list.links).toHaveCount(15);
        // name and number of requests, the methods and the time of the last request are in the view of the path
        await expect(list.links.first()).toHaveText(/^\/pet\s+1$/);

        await test.step('Verify the methods of /pet and its last request', async () => {
            await list.entry('/pet').click();
            const path = new HttpPathModel(page.getByTestId('http-path'));
            await expect(path.methods).toHaveText(['POST', 'PUT']);
            await expect(page.getByTestId('method-requests')).toHaveText('1');
            await expect(page.getByTestId('method-failed')).toHaveText('0');
            // the recording is made today, so a request shows the time only; the full timestamp is the tooltip
            const lastRequest = page.getByTestId('method-last');
            await expect(lastRequest).toHaveText(/^\d{2}:\d{2}:\d{2}$/);
            await expect(lastRequest).toHaveAttribute('title', /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);
        });

        await test.step('Verify three methods of /pet/{petId} are on one line', async () => {
            await page.setViewportSize({ width: 1600, height: 900 });
            await list.entry('/pet/{petId}').click();
            const methods = new HttpPathModel(page.getByTestId('http-path')).methods;
            await expect(methods).toHaveText(['GET', 'POST', 'DELETE']);
            expect(await badgeLineCount(page.getByTestId('http-path').getByRole('group', { name: 'Method' }))).toBe(1);
        });

        await page.getByRole('button', { name: 'Tags' }).click();
        await expect(page.getByRole('checkbox', { name: 'All' })).toBeChecked();
        await expect(page.getByRole('checkbox', { name: 'pet', exact: true })).toBeChecked();
        await expect(page.getByRole('checkbox', { name: 'store' })).toBeChecked();
        await expect(page.getByRole('checkbox', { name: 'user' })).toBeChecked();

        await page.getByRole('checkbox', { name: 'store' }).click();
        await page.getByRole('checkbox', { name: 'user' }).click();
        await expect(page.getByRole('checkbox', { name: 'All' })).not.toBeChecked();
        await expect(page.getByRole('checkbox', { name: 'pet', exact: true })).toBeChecked();
        await expect(page.getByRole('checkbox', { name: 'store' })).not.toBeChecked();
        await expect(page.getByRole('checkbox', { name: 'user' })).not.toBeChecked();

        await expect(list.links).toHaveCount(5);

        const deprecated = list.entry('/pet/findByTags');
        await expect(deprecated).toBeVisible();
        await expect(deprecated.locator('.entry-name')).toHaveCSS('text-decoration-line', 'line-through');
        await expect(deprecated).toContainText('deprecated');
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

        await expect(rows).toHaveCount(18);
        const link = (n: number) => log.cell(rows.nth(n), 'Request').getByRole('link');
        await expect(link(15).locator('.badge')).toHaveText('POST');
        await expect(link(15)).toHaveAttribute('title', 'http://localhost/v2/pet');
        await expect(log.cell(rows.nth(15), 'Status')).toHaveText('200 OK');

        await expect(link(16).locator('.badge')).toHaveText('GET');
        await expect(link(16)).toHaveAttribute('title', 'http://localhost/v2/pet/10');
        await expect(log.cell(rows.nth(16), 'Status')).toHaveText('200 OK');

        let popover = await log.openAddFilter('Method')
        await popover.getByRole('combobox', { name: 'Method' }).selectOption('GET');
        await expect(rows).toHaveCount(12);

        await popover.getByRole('button', { name: 'Select several' }).click();
        await popover.getByRole('checkbox', { name: 'GET' }).click();
        await expect(rows).toHaveCount(0);

        await page.keyboard.press('Escape');
        await log.chips.getByRole('button', { name: /^Remove Method/ }).click();
        await expect(log.chips).toHaveCount(0);
        await expect(rows).toHaveCount(18);

        popover = await log.openAddFilter('URL');
        await popover.getByRole('textbox', { name: 'URL filter'}).fill('/pet/10');
        await expect(rows).toHaveCount(1);

        await page.keyboard.press('Escape');
        await expect(log.chips).toHaveText(['URL: /pet/10']);
    });

    await test.step('Verify /pet/{petId}', async () => {
        await page.getByRole('tab', { name: 'Paths' }).click();
        await new EntryListModel(page).entry('/pet/{petId}').click()

        const path = new HttpPathModel(page.getByTestId('http-path'));
        const operation = new HttpOperationModel(page.getByTestId('http-operation'));
        await expect(path.path).toHaveText('/pet/{petId}')

        await test.step('Verify the methods, the first one is shown', async () => {
            await expect(path.methods).toHaveText(['GET', 'POST', 'DELETE']);
            await expect(path.methods.nth(0)).toHaveAttribute('aria-pressed', 'true');
            await expect(operation.operationId).toHaveText('getPetById');
            await expect(operation.summary).toHaveText('Find pet by ID');
            const lastRequest = page.getByTestId('method-last');
            await expect(lastRequest).toHaveText(/^\d{2}:\d{2}:\d{2}$/);
            await expect(lastRequest).toHaveAttribute('title', /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);
            await expect(page.getByTestId('method-requests')).toHaveText('2');
            await expect(page.getByTestId('method-failed')).toHaveText('0');
        });

        await test.step('Verify the requests of the method', async () => {
            const requests = page.getByRole('table', { name: 'Requests for GET' });
            await expect(requests.locator('tbody tr')).toHaveCount(2);
        });

        await test.step('Verify POST', async () => {
            await path.clickMethod('POST');

            await expect(operation.operationId).toHaveText('updatePetWithForm');
            await expect(operation.summary).toHaveText('Updates a pet in the store with form data');
            await expect(page.getByTestId('method-requests')).toHaveText('0');
            await expect(page.getByTestId('method-last')).toHaveText('never');
        });
    });

    await test.step('Verify DELETE /pet/{petId}', async () => {
        await new HttpPathModel(page.getByTestId('http-path')).clickMethod('DELETE');

        await expect(page).toHaveURL(/\/http\/services\/Swagger%20Petstore\/paths\/pet\/%7BpetId%7D\/delete$/);
        const operation = new HttpOperationModel(page.getByTestId('http-operation'));
        await expect(operation.operationId).toHaveText('deletePet');
        await expect(operation.summary).toHaveText('Deletes a pet');

        await test.step('Verify request', async () => {

            await expect(operation.request.getByText('This method has no request body.')).toBeVisible();

            const parameters = operation.parameters.getByRole('table', { name: 'Parameters' });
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

            await test.step('Verify security', async () => {

                const security = page.getByRole('region', { name: 'Security' });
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
        });

        await test.step('Verify response', async () => {

            const response = operation.response;
            await expect(response.getByRole('button', { name: '400 Bad Request' })).toHaveAttribute('aria-pressed', 'true');
            await expect(response.getByRole('button', { name: '404 Not Found' })).toHaveAttribute('aria-pressed', 'false');
            await expect(response.getByLabel('Response body description')).toHaveText('Invalid ID supplied');

            await response.getByRole('button', { name: '404 Not Found' }).click();
            await expect(response.getByRole('button', { name: '404 Not Found' })).toHaveAttribute('aria-pressed', 'true');
            await expect(response.getByLabel('Response body description')).toHaveText('Pet not found');

        });
    });
});

test('Webhooks of the Petstore demo', async ({ page, baseURL }) => {
    await page.setViewportSize({ width: 1920, height: 1000 })
    await page.goto(`${demoDashboardPath(baseURL)}/http/services/Swagger%20Petstore`)

    const webhooks = new HttpWebhooksModel(page)
    await webhooks.tab.click()

    await test.step('lists the webhook', async () => {
        const list = new EntryListModel(page, 'webhooks')
        await expect(list.links).toHaveText(['newUser'])
        await expect(list.entry('newUser').locator('..')).toHaveAttribute('title', 'A user was created')
    })

    await test.step('lists one successful and one failed call, newest first', async () => {
        const { calls } = webhooks
        await expect(calls.rows).toHaveCount(2)
        await expect(calls.cell(calls.rows.nth(0), 'Webhook')).toHaveText('newUser')
        // a call that failed shows its reason in the second line, with the URL in it
        await expect(calls.reason(calls.rows.nth(0))).toContainText('http://localhost:1/hooks')
        await expect(calls.cell(calls.rows.nth(0), 'Status')).toHaveText('failed')
        await expect(calls.cell(calls.rows.nth(1), 'URL')).toHaveText('http://localhost/v2/user')
        await expect(calls.cell(calls.rows.nth(1), 'Status')).toHaveText('200')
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
        await expect(streams.cell(row, 'Path')).toHaveText('/v2/store/order/2/events')
        await expect(streams.cell(row, 'Kind')).toHaveText('SSE, 4 events')
    })

    await test.step('lists the messages of the feed, newest first', async () => {
        await streams.cell(streams.rows.nth(0), 'Path').click()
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

test('A request of a path opens the log of the path in the Petstore demo', async ({ page, baseURL }) => {
    await page.goto(`${demoDashboardPath(baseURL)}/http/services/Swagger%20Petstore/paths/pet/%7BpetId%7D/get`)
    const pathLog = new HttpRequestLogModel(page, 'Requests for GET')
    await pathLog.cell(pathLog.rows.first(), 'Time').click()

    await test.step('shows the log on the left, filtered by the path, and the request on the right', async () => {
        const log = new HttpRequestLogModel(page)
        await expect(log.entryChip).toHaveText('Path: GET /pet/{petId}')
        await expect(log.panel.element).toBeVisible()
        await expect(log.selectedRow).toHaveCount(1)
    })

    await test.step('shows the whole log without the chip, the request stays', async () => {
        const log = new HttpRequestLogModel(page)
        const filtered = await log.rows.count()
        await log.removeEntry.click()
        await expect(log.entryChip).toHaveCount(0)
        await expect(log.rows).toHaveCount(18)
        expect(filtered).toBeLessThan(18)
        await expect(log.panel.element).toBeVisible()
    })
})

test('Failed last of the Petstore demo opens the failure in the log', async ({ page, baseURL }) => {
    await page.goto(`${demoDashboardPath(baseURL)}/http/services/Swagger%20Petstore`)

    await page.getByRole('region', { name: 'Failed last' }).getByRole('link').first().click()

    const log = new HttpRequestLogModel(page)
    await expect(page).toHaveURL(/\?request=[^#]+#tab-requests$/)
    await expect(log.rows).toHaveCount(18)
    await expect(log.selectedRow).toHaveCount(1)
    await expect(log.panel.element).toBeVisible()
})

test('Metric tiles of the http page', async ({ page, baseURL }) => {
    await page.goto(`${demoDashboardPath(baseURL)}/http`)
    const { count, second, last } = new ProtocolMetricsModel(page, 'http')

    // the login without a password and the order with an invalid body count as request and as error
    await expect(count.value).toHaveText('18')
    await expect(second.value).toHaveText('2')
    await expect(second.additional).toHaveText('11.1 %')
    // the recording is renewed on every build, so only the format of the time is fixed
    await expect(last.value).toHaveText(/ ago$/)
    await expect(last.additional).toHaveText(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
})

test('Override card of the Petstore demo is disabled', async ({ page, baseURL }) => {
    // only the recording is read-only, a running Mokapi can set the override
    test.skip(baseURL === 'http://localhost:8080', 'a live Mokapi allows overrides')
    await page.goto(`${demoDashboardPath(baseURL)}/http/services/Swagger%20Petstore/paths/pet/%7BpetId%7D/get`)

    const card = page.getByRole('region', { name: 'Override' })
    await card.getByRole('button', { name: 'Override', exact: true }).click()
    await expect(card).toContainText('Overrides are not available in the demo.')
    await expect(card.getByLabel('Status', { exact: true })).toBeDisabled()
    await expect(card.getByLabel('Delay')).toBeDisabled()
    await expect(card.getByRole('button', { name: 'Apply' })).toBeDisabled()
    await expect(card.getByRole('button', { name: 'Remove' })).toBeDisabled()
    await expect(card.getByRole('button', { name: 'Show as script' })).toBeDisabled()
})
