import { test, expect } from '../../models/fixture-dashboard'

// The text filter above the table of paths: name or path and summary, together with the tag filter.
const petstore = '/dashboard/http/services/Swagger%20Petstore'

test.describe('HTTP paths: text filter', () => {
    test('keeps the paths that contain the text and Clear filter shows all again', async ({ page }) => {
        await page.goto(petstore)
        const table = page.getByRole('table', { name: 'Paths' })
        const filter = page.getByRole('searchbox', { name: 'Filter paths' })
        await expect(table.locator('tbody tr')).toHaveCount(4)

        await filter.fill('FINDBY')

        await expect(table.locator('tbody tr')).toHaveCount(1)
        await expect(table.getByRole('link', { name: '/pet/findByStatus', exact: true })).toBeVisible()

        await filter.fill('nothing like this')

        await expect(page.getByRole('heading', { name: 'No match for "nothing like this"' })).toBeVisible()
        await expect(table).toHaveCount(0)

        await page.getByRole('button', { name: 'Clear filter' }).click()

        await expect(filter).toHaveValue('')
        await expect(table.locator('tbody tr')).toHaveCount(4)
    })

    test('is in one row with the tag filter and the grouping', async ({ page }) => {
        await page.goto(petstore)

        const filter = await page.getByRole('searchbox', { name: 'Filter paths' }).boundingBox()
        const grouping = await page.getByRole('group', { name: 'Group rows' }).boundingBox()

        expect(filter).not.toBeNull()
        expect(grouping).not.toBeNull()
        expect(Math.abs((filter!.y + filter!.height / 2) - (grouping!.y + grouping!.height / 2))).toBeLessThan(filter!.height)
    })

    test('the tag checkboxes are no larger than their text, which is as large as the text filter', async ({ page }) => {
        await page.goto(petstore)

        const filter = page.getByRole('searchbox', { name: 'Filter paths' })
        const checkbox = page.getByRole('checkbox', { name: 'pet', exact: true })
        const label = page.locator('label[for="pet"]')
        const fontSize = (locator: typeof label) => locator.evaluate(el => parseFloat(getComputedStyle(el).fontSize))

        expect(await fontSize(label)).toBe(await fontSize(filter))
        const box = await checkbox.boundingBox()
        expect(box!.height).toBeLessThanOrEqual(await fontSize(label))
    })
})
