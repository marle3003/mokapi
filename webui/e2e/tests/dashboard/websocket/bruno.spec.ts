import { test, expect } from '../../models/fixture-dashboard'

test('verify websocket bruno export dialog', async ({ page, context, baseURL }) => {
    const { host } = new URL(baseURL!)
    await page.goto('/dashboard/websocket/service/WebSocket%20Chat%20API')

    await test.step('export menu lists AsyncAPI specification and Bruno collection', async () => {
        const info = page.getByTestId('service-info')
        await info.getByRole('button', { name: 'Export', exact: true }).click()
        await expect(info.getByRole('button', { name: /specification$|collection$/ })).toHaveText(['AsyncAPI specification', 'Bruno collection'])
        await page.getByRole('button', { name: 'Bruno collection' }).click()
    })

    const dialog = page.getByRole('dialog', { name: 'Export Bruno Collection' })
    await expect(dialog).toBeVisible()
    const baseUrl = dialog.getByRole('textbox', { name: 'Base URL' })
    const downloadUrl = dialog.getByRole('textbox', { name: 'Download URL' })
    const downloadLink = dialog.getByRole('link', { name: 'Download' })

    await test.step('only the base url can be set', async () => {
        await expect(baseUrl).toHaveValue(host)
        await expect(dialog.getByRole('combobox')).toHaveCount(0)
    })

    let expectedUrl = `${baseURL}/api/services/websocket/WebSocket%20Chat%20API/bruno.yaml?baseUrl=${encodeURIComponent(host)}`
    await test.step('download URL contains the base url', async () => {
        await expect(downloadUrl).toHaveValue(expectedUrl)
        await expect(downloadLink).toHaveAttribute('href', expectedUrl)
    })

    await test.step('changed base url is reflected in download URL', async () => {
        await baseUrl.fill('example.org:9000')
        expectedUrl = `${baseURL}/api/services/websocket/WebSocket%20Chat%20API/bruno.yaml?baseUrl=${encodeURIComponent('example.org:9000')}`
        await expect(downloadUrl).toHaveValue(expectedUrl)
        await expect(downloadLink).toHaveAttribute('href', expectedUrl)
    })

    await test.step('download URL can be copied to clipboard', async () => {
        await context.grantPermissions(['clipboard-read', 'clipboard-write'])

        await dialog.getByRole('button', { name: 'Copy download URL to clipboard' }).click()
        const handle = await page.evaluateHandle(() => navigator.clipboard.readText())
        expect(await handle.jsonValue()).toEqual(expectedUrl)
    })
})
