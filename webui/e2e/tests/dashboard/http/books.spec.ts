import { getCellByColumnName } from '../../helpers/table'
import { test, expect } from '../../models/fixture-dashboard'
import { EntryListModel } from '../../models/entry-list'
import { HttpOperationModel, HttpPathModel } from '../../models/http'

test.describe('Visit Books API', () => {
    test.use({ colorScheme: 'dark' })

    test('Verify overview', async ({ page }) => {
        await page.goto('/dashboard/http')

        const service = page.getByRole('table', { name: 'HTTP APIs' }).getByRole('link', { name: 'Books API' })
        await expect(service.getByRole('img')).toBeVisible();

        await service.click();

        await test.step('Verify service info', async () => {

            // the name is in the header, the rest in the overview on the right
            await expect(page.getByRole('region', { name: 'Service header' }).getByTestId('service-name')).toHaveText('Books API');
            const facts = page.getByRole('region', { name: 'Facts' });
            await expect(facts.getByLabel('Version')).toHaveText('1.0.0');
            await expect(facts.getByLabel('Contact')).not.toBeVisible();
            await expect(facts.getByLabel('Description')).toHaveText('A simple API to manage books in a library');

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

            const list = new EntryListModel(page);
            await expect(list.links).toHaveCount(3);
            await expect(list.links).toHaveText(['/books 0', '/books/{id} 0', '/users 0'], { useInnerText: true });
            // the methods are in the view of the path, not in the list
            await expect(list.region.locator('.badge')).toHaveCount(0);
            await expect(list.region.locator('.entry-failed')).toHaveCount(0);
            // the summary is the tooltip of the entry
            await expect(list.entry('/users').locator('xpath=..')).toHaveAttribute('title', 'Get users from the store');

            await test.step('Verify all paths start at the same position', async () => {
                const positions: (number | undefined)[] = []
                for (const link of await list.links.all()) {
                    positions.push((await link.locator('.entry-name').boundingBox())?.x)
                }
                expect(positions).toHaveLength(3)
                expect(new Set(positions).size, `x positions of the path links: ${positions}`).toBe(1)
            })

            await test.step('Verify an invalid method is marked on its button', async () => {
                await list.entry('/users').click();
                const button = new HttpPathModel(page.getByTestId('http-path')).methods.first();
                await expect(button).toHaveText(/GET/);
                await expect(button).toHaveAttribute('title', 'An example error message for this operation');
                await expect(button.getByTestId('button-invalid')).toBeVisible();
                await expect(button.locator('.badge')).toHaveCSS('border-color', 'rgb(220, 53, 69)');
            });

            await test.step('Verify path', async () => {

                await new EntryListModel(page).entry('/books').click();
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
