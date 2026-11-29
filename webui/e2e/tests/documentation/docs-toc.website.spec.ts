import { expect, test } from '@playwright/test'

// Resources (blogs, tutorials, examples) exist only in the website build.
test.describe('On this page on resources', () => {
    test.use({ viewport: { width: 1600, height: 900 } })

    for (const path of [
        '/resources',
        '/resources/tutorials/get-started-with-rest-api',
        '/resources/examples/mokapi-behind-reverse-proxy',
    ]) {
        test(`${path} shows no column`, async ({ page }) => {
            await page.goto(path)

            await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
            await expect(page.getByRole('navigation', { name: 'On this page' })).toHaveCount(0)
        })
    }
})
