import { badgeLineCount, getCellByColumnName } from '../../helpers/table'
import { test, expect } from '../../models/fixture-dashboard'
import { HttpOperationModel, HttpPathModel } from '../../models/http'

test.describe('Visit Books API', () => {
    test.use({ colorScheme: 'dark' })

    test('Verify overview', async ({ page }) => {
        await page.goto('/dashboard/http')

        const service = page.getByRole('table', { name: 'HTTP APIs' }).getByRole('link', { name: 'Books API' })
        await expect(service.getByRole('img')).toBeVisible();

        await service.click();

        await test.step('Verify service info', async () => {

            const region = page.getByRole('region', { name: 'Info' });
            await expect(region.getByLabel('Name')).toHaveText('Books API');
            await expect(region.getByLabel('Version')).toHaveText('1.0.0');
            await expect(region.getByLabel('Contact')).not.toBeVisible();
            await expect(region.getByLabel('Description')).toHaveText('A simple API to manage books in a library');

        });

        await test.step('Verify errors', async () => {
            const region = page.getByRole('region', { name: 'Errors' });
            await expect(region).toBeVisible();
            const table = page.getByRole('table', { name: 'Errors' });
            const rows = table.locator('tbody tr');
            await expect(await getCellByColumnName(table, 'Message', rows.nth(0))).toHaveText('An example error message for this operation');
        })

        await test.step('Verify servers', async () => {

            await page.getByRole('tab', { name: 'Servers' }).click();
            const table = page.getByRole('table', { name: 'Servers' });
            const rows = table.locator('tbody tr');
            await expect(rows).toHaveCount(1);
            await expect(await getCellByColumnName(table, 'Url', rows.nth(0))).toHaveText('https://api.example.com/v1');
            await expect(await getCellByColumnName(table, 'Description', rows.nth(0))).toHaveText('-');
            
        });

        await test.step('Verify configs', async () => {

            await page.getByRole('tab', { name: 'Configs' }).click();
            const table = page.getByRole('table', { name: 'Configs' });
            const rows = table.locator('tbody tr');
            await expect(rows).toHaveCount(6);
            await expect(await getCellByColumnName(table, 'URL', rows.nth(0))).toHaveText('file://cron.js');
            await expect(await getCellByColumnName(table, 'Provider', rows.nth(0))).toHaveText('File');
            await expect(await getCellByColumnName(table, 'Last Update', rows.nth(0))).not.toBeEmpty();
            
        });

        await test.step('Verify paths', async () => {

            await page.getByRole('tab', { name: 'Paths' }).click();

            const table = page.getByRole('table', { name: 'Paths' });
            const rows = table.locator('tbody tr');
            await expect(table.getByRole('columnheader')).toHaveText(['Path', 'Operations', 'Summary', 'Requests', 'Failed', 'Last']);
            await expect(rows).toHaveCount(3);
            await expect(table.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last request');
            // the cell of the path also holds the methods that a narrow view shows below it
            await expect(await getCellByColumnName(table, 'Path', rows.nth(0))).toHaveText('/books', { useInnerText: true });
            await expect(await getCellByColumnName(table, 'Summary', rows.nth(0))).toHaveText('');
            await expect(await getCellByColumnName(table, 'Operations', rows.nth(0))).toHaveText('GET POST');
            await expect(await getCellByColumnName(table, 'Last', rows.nth(0))).toHaveText('never');
            await expect(await getCellByColumnName(table, 'Requests', rows.nth(0))).toHaveText('0');
            await expect(await getCellByColumnName(table, 'Failed', rows.nth(0))).toHaveText('0');

            await expect(await getCellByColumnName(table, 'Path', rows.nth(1))).toHaveText('/books/{id}', { useInnerText: true });
            await expect(await getCellByColumnName(table, 'Operations', rows.nth(1))).toHaveText('GET PUT PATCH DELETE HEAD OPTIONS');

            await expect(await getCellByColumnName(table, 'Path', rows.nth(2))).toHaveText('/users', { useInnerText: true });
            await expect(await getCellByColumnName(table, 'Summary', rows.nth(2))).toHaveText('Get users from the store');
            await expect(await getCellByColumnName(table, 'Operations', rows.nth(2))).toHaveText('GET');
            const operations = await getCellByColumnName(table, 'Operations', rows.nth(2))
            await expect(operations.getByTitle('An example error message for this operation')).toHaveCSS('border-color', 'rgb(220, 53, 69)');
            await expect(await getCellByColumnName(table, 'Last', rows.nth(2))).toHaveText('never');
            await expect(await getCellByColumnName(table, 'Requests', rows.nth(2))).toHaveText('0');
            await expect(await getCellByColumnName(table, 'Failed', rows.nth(2))).toHaveText('0');

            await test.step('Verify the Operations column is narrower than the Path column', async () => {
                const operationsWidth = (await table.getByRole('columnheader', { name: 'Operations', exact: true }).boundingBox())!.width;
                const pathWidth = (await table.getByRole('columnheader', { name: 'Path', exact: true }).boundingBox())!.width;
                expect(operationsWidth).toBeLessThan(pathWidth);
            });

            await test.step('Verify badges stay compact', async () => {
                expect(await badgeLineCount(await getCellByColumnName(table, 'Operations', rows.nth(0)))).toBe(1);

                await page.setViewportSize({ width: 1920, height: 900 });
                const sixMethods = await getCellByColumnName(table, 'Operations', rows.nth(1));
                expect(await badgeLineCount(sixMethods)).toBeLessThanOrEqual(2);
            });

            await test.step('Verify all paths start at the same position', async () => {
                const pathLinks = table.locator('tbody tr').getByRole('link', { name: /^\// })
                const positions: (number | undefined)[] = []
                for (const link of await pathLinks.all()) {
                    positions.push((await link.boundingBox())?.x)
                }
                expect(positions).toHaveLength(3)
                expect(new Set(positions).size, `x positions of the path links: ${positions}`).toBe(1)
            })

            await test.step('Verify path', async () => {

                await page.getByRole('link', { name: '/books', exact: true }).click();
                await expect(page).toHaveURL(/Books%20API\/paths\/books/)

                const path = new HttpPathModel(page.getByTestId('http-path'));
                const operation = new HttpOperationModel(page.getByTestId('http-operation'));
                await expect(path.path).toHaveText('/books');

                await test.step('Verify methods', async () => {

                    await expect(path.methods).toHaveText(['GET', 'POST']);
                    await expect(path.methods.nth(0)).toHaveAttribute('aria-pressed', 'true');
                    await expect(path.methods.nth(1)).toHaveAttribute('aria-pressed', 'false');
                    await expect(operation.operationId).toHaveText('listBooks');
                    await expect(operation.summary).toHaveText('Get books from the store');
                    await expect(page.getByTestId('method-requests')).toHaveText('0');
                    await expect(page.getByTestId('method-failed')).toHaveText('0');
                    await expect(page.getByTestId('method-last')).toHaveText('never');

                    await test.step('Verify method post', async () => {

                        await path.clickMethod('POST');

                        await expect(page).toHaveURL(/Books%20API\/paths\/books\/post$/);
                        await expect(operation.operationId).toHaveText('addBook');
                        await expect(operation.summary).toHaveText('Add a new book');
                        await expect(operation.description).not.toBeVisible();

                        await test.step("Verify HTTP request", async () => {

                            const request = page.getByRole('region', { name: 'Request body' });
                            await expect(request.getByLabel('Request content type')).toHaveText('application/json');
                            await expect(request.getByLabel('Required')).toHaveText('true');

                            await test.step('Verify expand schema', async () => {
                                
                                await request.getByRole('button', { name: 'Expand' }).click();
                                const dialog = page.getByRole('dialog');
                                await expect(dialog).toBeVisible();
                                await expect(dialog.getByRole('region', { name: 'Content' })).not.toHaveText('');

                                // first press is effectively a focus reset, not a close.
                                await page.keyboard.press('Escape', { delay: 500 });
                                await page.keyboard.press('Escape', { delay: 500 });
                                await expect(dialog).not.toBeVisible();

                            });

                            await test.step('Verify example', async () => {

                                await request.getByRole('button', { name: 'Example' }).click();
                                const dialog = page.getByRole('dialog');
                                await expect(dialog).toBeVisible()
                                await dialog.getByRole('button', { name: 'Example' }).click();
                                await expect(dialog.getByRole('region', { name: 'Source' })).toContainText(`"id":`)

                                // first press is effectively a focus reset, not a close.
                                await page.keyboard.press('Escape', { delay: 500 });
                                await page.keyboard.press('Escape', { delay: 500 });
                                await expect(dialog).not.toBeVisible();

                            });
                        });

                        await test.step("Verify response", async () => {

                            const response = page.getByRole('region', { name: 'Response', exact: true });
                            await expect(response.getByRole('button', {name: '201 Created'})).toHaveAttribute('aria-pressed', 'true');
                            await expect(response.getByLabel('Response body description')).toHaveText('The created book');
                            await expect(response.getByLabel('Response content type')).toHaveText('application/json');
                            await expect(response.getByRole('heading', {name: 'Headers'})).toHaveCount(0);

                        })

                    })
                    
                });


            });

        });
    })
})

test.describe('Schemas of an operation', () => {
    test('a click on a line number marks the line only in its own editor and leaves the URL alone', async ({ page }) => {
        const url = '/dashboard/http/services/Books%20API/paths/books/post'
        await page.goto(url)
        const request = page.getByRole('region', { name: 'Request body' }).locator('.source-view')
        const response = page.getByRole('region', { name: 'Response', exact: true }).locator('.source-view')
        await expect(request.locator('.ace_gutter-cell').nth(2)).toBeVisible()
        await page.evaluate(() => { (document.querySelector('[data-testid="http-operation"]') as unknown as { mounted: boolean }).mounted = true })

        await request.locator('.ace_gutter-cell').nth(2).click()

        await expect(request.locator('.marker')).toHaveCount(1)
        await expect(response.locator('.marker')).toHaveCount(0)
        await expect(page).toHaveURL(new RegExp(`${url}$`))
        const sameView = await page.evaluate(() => (document.querySelector('[data-testid="http-operation"]') as unknown as { mounted?: boolean }).mounted)
        expect(sameView).toBe(true)

        await request.locator('.ace_gutter-cell').nth(2).click()

        await expect(request.locator('.marker')).toHaveCount(0)
    })
})
