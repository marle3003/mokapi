import { test, expect } from '../../models/fixture-dashboard'

test('verify bruno export dialog', async ({ dashboard, page, context, baseURL }) => {
    const { host } = new URL(baseURL!)
    await dashboard.open()

    const serviceName = 'Swagger Petstore'
    await page.getByRole('link', { name: serviceName }).click()

    await page.getByTestId('service-info').getByRole('button', { name: 'Export', exact: true }).click()
    await page.getByRole('button', { name: 'Bruno collection' }).click()
    const dialog = page.getByRole('dialog', { name: 'Export Bruno Collection' })
    await expect(dialog).toBeVisible()

    const downloadUrl = dialog.getByRole('textbox', { name: 'Download URL' })
    const downloadLink = dialog.getByRole('link', { name: 'Download' })

    await test.step('folder arrangement is reflected in download URL', async() => {
        
        const folder = dialog.getByRole('combobox', { name: 'Folder Arrangement' })
        await folder.selectOption({ label: 'Tags' })
        let expectedUrl = `${baseURL}/api/services/http/Swagger%20Petstore/bruno.yaml?baseUrl=${encodeURIComponent(host)}&folderArrangement=tags&itemName=summary`
        await expect(downloadUrl).toHaveValue(expectedUrl)
        await expect(downloadLink).toHaveAttribute('href', expectedUrl)

        await folder.selectOption({ label: 'Paths' })
        expectedUrl = `${baseURL}/api/services/http/Swagger%20Petstore/bruno.yaml?baseUrl=${encodeURIComponent(host)}&folderArrangement=paths&itemName=summary`
        await expect(downloadUrl).toHaveValue(expectedUrl)
        await expect(downloadLink).toHaveAttribute('href', expectedUrl)

        await test.step('changed base url is reflected in download URL', async() => {
            await dialog.getByRole('textbox', { name: 'Base URL' }).fill('example.org:9000')
            const changedUrl = `${baseURL}/api/services/http/Swagger%20Petstore/bruno.yaml?baseUrl=${encodeURIComponent('example.org:9000')}&folderArrangement=paths&itemName=summary`
            await expect(downloadUrl).toHaveValue(changedUrl)
            await expect(downloadLink).toHaveAttribute('href', changedUrl)
            await dialog.getByRole('textbox', { name: 'Base URL' }).fill(host)
        })

        await test.step('download URL can be copied to clipboard', async() => {
            await context.grantPermissions([ 'clipboard-read', 'clipboard-write' ]);

            await dialog.getByRole('button', { name: 'Copy download URL to clipboard' }).click()
            const handle = await page.evaluateHandle(() => navigator.clipboard.readText());
            const clipboardContent = await handle.jsonValue();
            await expect(clipboardContent).toEqual(expectedUrl)
        })

    })
})