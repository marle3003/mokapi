import { test, expect } from './models/fixture-website'

test.describe('comparison subpage', () => {
    test('/compare/wiremock has the seven sections in order', async ({ page }) => {
        await page.goto('/compare/wiremock')

        await expect(page.getByRole('heading', { level: 1 })).toHaveText('Mokapi vs WireMock')
        await expect(page.locator('main h2')).toHaveText([
            'Short answer',
            'Feature comparison',
            'Migrating from WireMock',
            'Frequently asked questions',
            'More comparisons',
        ])
        await expect(page.locator('main table tbody tr')).toHaveCount(9)
        await expect(page.getByText(/^Last checked: \w+ \d{4}$/)).toBeVisible()
    })

    test('an unknown tool shows the page not found view', async ({ page }) => {
        await page.goto('/compare/foo')

        await expect(page.locator('main .message')).toHaveText('Page not found')
        await expect(page).toHaveTitle('Page not found | Mokapi')
    })
})

test.describe('/compare', () => {
    test('the WireMock card links to its own page', async ({ page }) => {
        await page.goto('/compare')

        await page.locator('#wiremock').getByRole('link', { name: 'Full comparison' }).click()

        await expect(page).toHaveURL(/\/compare\/wiremock$/)
        await expect(page.getByRole('heading', { level: 1 })).toHaveText('Mokapi vs WireMock')
    })

    test('has a Mockoon card', async ({ page }) => {
        await page.goto('/compare')

        await expect(page.locator('#mockoon').getByRole('heading', { level: 2 })).toHaveText('Mokapi vs Mockoon')
    })
})

test('the footer links to /compare', async ({ page }) => {
    await page.goto('/http')

    await page.locator('footer').getByRole('link', { name: 'Compare', exact: true }).click()

    await expect(page).toHaveURL(/\/compare$/)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Mokapi vs Other API Mocking Tools')
})
