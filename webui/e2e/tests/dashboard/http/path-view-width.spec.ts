import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { dashboardView } from '../../helpers/log-layout'

const petstore = '/dashboard/http/services/Swagger%20Petstore'
const longPath = '/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'
const allMethods = ['get', 'post', 'put', 'patch', 'delete', 'head', 'options', 'trace']

const request = (page: Page) => page.getByRole('region', { name: 'Request body' })
const response = (page: Page) => page.getByRole('region', { name: 'Response', exact: true })

// The long path of the Swagger Petstore with every method, so that its buttons need the room. The
// operations are copies of its POST.
async function serveLongPathWithAllMethods(page: Page) {
    await page.route(/\/api\/services\/http\/Swagger%20Petstore$/, async route => {
        const service = await (await route.fetch()).json()
        const path = service.paths.find((p: { path: string }) => p.path === longPath)
        path.operations = allMethods.map(method => ({ ...path.operations[0], method }))
        await route.fulfill({ json: service })
    })
    await page.route(/\/api\/services\/http\/Swagger%20Petstore\/operations\?/, async route => {
        if (new URL(route.request().url()).searchParams.get('path') !== longPath) {
            await route.fallback()
            return
        }
        const operations = await (await route.fetch()).json()
        const post = operations.find((o: { method: string }) => o.method === 'post')
        await route.fulfill({ json: allMethods.map(method => ({ ...post, method })) })
    })
}

test.describe('The path view answers to its own width', () => {
    test('has request body and response side by side in a wide view and below each other in a narrow one', async ({ page }) => {
        // the path view has 700 px at a window of 1550 px, beside the list of the paths and the open sidebar
        await page.setViewportSize({ width: 1550, height: 900 })
        await page.goto(`${petstore}/paths/pet/post`)
        await expect(response(page).locator('.source-view')).toBeVisible()
        const side = async () => {
            const [a, b] = [(await request(page).boundingBox())!, (await response(page).boundingBox())!]
            return b.x > a.x + a.width - 1
        }
        const viewWidth = async () => (await page.locator('.operation-view').boundingBox())!.width
        expect(await side()).toBe(true)
        expect(await viewWidth()).toBeGreaterThanOrEqual(700)

        await page.setViewportSize({ width: 1540, height: 900 })

        // the list and the sidebar take room: the view is below 700 px
        await expect.poll(side).toBe(false)
        expect(await viewWidth()).toBeLessThan(700)
        const [a, b] = [(await request(page).boundingBox())!, (await response(page).boundingBox())!]
        expect(b.y).toBeGreaterThanOrEqual(a.y + a.height - 1)
    })

    test('does not depend on the page around it: the same window with the sidebar closed is wide enough', async ({ page }) => {
        await page.setViewportSize({ width: 1500, height: 900 })
        await page.goto(`${petstore}/paths/pet/post`)
        await expect(response(page).locator('.source-view')).toBeVisible()
        const top = async (locator: ReturnType<typeof request>) => (await locator.boundingBox())!.y
        expect(await top(response(page))).toBeGreaterThan(await top(request(page)))

        await page.getByRole('button', { name: 'Services', exact: true }).click()

        await expect.poll(async () => Math.abs(await top(response(page)) - await top(request(page)))).toBeLessThan(1)
    })

    test('keeps the schemas at the same height when stacked, each below its own title', async ({ page }) => {
        await page.setViewportSize({ width: 700, height: 900 })
        await page.goto(`${petstore}/paths/pet/post`)

        await expect(request(page).locator('.source-view')).toBeVisible()
        await expect(response(page).locator('.source-view')).toBeVisible()
        const response2 = (await response(page).getByRole('heading', { name: 'Response' }).boundingBox())!
        const request2 = (await request(page).locator('.source-view').boundingBox())!
        expect(response2.y).toBeGreaterThan(request2.y + request2.height - 1)
    })

    for (const width of [1400, 1000, 700, 390]) {
        test(`does not scroll horizontally at ${width} px, also a long path with all methods`, async ({ page }) => {
            await serveLongPathWithAllMethods(page)
            await page.setViewportSize({ width, height: 900 })
            for (const url of [`${petstore}/paths${longPath}/post`, `${petstore}/paths/pet/post`, `${petstore}/paths/pet/%7BpetId%7D`]) {
                await page.goto(url)
                await expect(page.getByTestId('http-path')).toBeVisible()
                await expect(response(page).getByRole('button').first()).toBeVisible()
                const overflow = () => dashboardView(page).evaluate(el => el.scrollWidth - el.clientWidth)
                await expect.poll(overflow, { message: url }).toBeLessThanOrEqual(0)
            }
        })
    }

    test('lists all methods of the long path, wrapped, with the buttons inside the view', async ({ page }) => {
        await serveLongPathWithAllMethods(page)
        await page.setViewportSize({ width: 700, height: 900 })
        await page.goto(`${petstore}/paths${longPath}`)

        const buttons = page.getByRole('group', { name: 'Method' }).getByRole('button')
        await expect(buttons).toHaveCount(8)
        const view = (await page.getByTestId('http-path').boundingBox())!
        for (const box of await Promise.all((await buttons.all()).map(b => b.boundingBox()))) {
            expect(box!.x + box!.width).toBeLessThanOrEqual(view.x + view.width + 1)
        }
    })

    test('shows all columns of the parameters in a wide view, and fits a narrow one by leaving out Type and Required', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 900 })
        await page.goto(`${petstore}/paths/pet/%7BpetId%7D/delete`)
        const table = page.getByRole('region', { name: 'Parameters' }).getByRole('table', { name: 'Parameters' })
        await expect(table.getByRole('columnheader')).toHaveText(['Name', 'Location', 'Type', 'Required', 'Description'])

        await page.setViewportSize({ width: 390, height: 900 })

        await expect(table.getByRole('columnheader')).toHaveText(['Name', 'Location', 'Description'])
        const block = page.getByRole('region', { name: 'Parameters' })
        expect(await block.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
        const description = (await table.getByRole('cell', { name: 'Pet id to delete' }).boundingBox())!
        const view = (await dashboardView(page).boundingBox())!
        expect(description.x + description.width).toBeLessThanOrEqual(view.x + view.width)
    })

    test('the details of a parameter that a narrow view leaves out are in its dialog', async ({ page }) => {
        await page.setViewportSize({ width: 390, height: 900 })
        await page.goto(`${petstore}/paths/pet/%7BpetId%7D/delete`)

        await page.getByRole('region', { name: 'Parameters' }).getByRole('cell', { name: 'petId' }).click()

        const dialog = page.getByRole('dialog', { name: 'Parameter Details' })
        await expect(dialog.getByLabel('Required')).toBeVisible()
        await expect(dialog.getByRole('region', { name: 'Source' })).toBeVisible()
    })

    test('the dialog of a parameter covers the page, not only the view', async ({ page }) => {
        await page.setViewportSize({ width: 1000, height: 800 })
        await page.goto(`${petstore}/paths/pet/post`)

        await page.getByRole('region', { name: 'Parameters' }).getByRole('cell', { name: '$format' }).click()

        const dialog = page.getByRole('dialog', { name: 'Parameter Details' })
        await expect(dialog).toBeVisible()
        const backdrop = (await page.locator('.modal-backdrop').boundingBox())!
        expect(backdrop.x).toBe(0)
        expect(backdrop.width).toBe(1000)
        const box = (await dialog.boundingBox())!
        // centered in the window: a dialog trapped in the view would be centered in the view
        expect(Math.abs(box.x + box.width / 2 - 500)).toBeLessThan(5)
        await page.keyboard.press('Escape', { delay: 500 })
        await page.keyboard.press('Escape', { delay: 500 })
        await expect(page.getByRole('dialog')).toHaveCount(0)
    })

    test('the dialog of a response header covers the page', async ({ page }) => {
        await page.setViewportSize({ width: 1000, height: 800 })
        await page.goto(`${petstore}/paths/pet/post`)
        await response(page).getByRole('button', { name: /^400/ }).click()

        await response(page).getByRole('cell', { name: 'petId' }).click()

        const dialog = page.getByRole('dialog')
        await expect(dialog).toBeVisible()
        const box = (await dialog.boundingBox())!
        expect(Math.abs(box.x + box.width / 2 - 500)).toBeLessThan(5)
    })
})

// A real live update: the service is loaded again on its own (`?refresh=1`) and has changed. The new
// status code in the list shows that it has arrived.
test.describe('A live update of the path view', () => {
    const url = `${petstore}/paths/pet/post?refresh=1`

    // `revision` 1 adds the status 4XX and counts more requests
    async function serveRevisions(page: Page) {
        const state = { revision: 0 }
        await page.route(/\/api\/services\/http\/Swagger%20Petstore$/, async route => {
            const service = await (await route.fetch()).json()
            for (const operation of service.paths.flatMap((p: { operations: object[] }) => p.operations) as { metrics: { requests_total: number } }[]) {
                operation.metrics.requests_total += state.revision * 5
            }
            await route.fulfill({ json: service })
        })
        await page.route(/\/api\/services\/http\/Swagger%20Petstore\/operations\?/, async route => {
            const operations = await (await route.fetch()).json()
            if (state.revision > 0) {
                for (const operation of operations) {
                    operation.responses.push({ statusCode: '4XX', description: 'Another client error' })
                }
            }
            await route.fulfill({ json: operations })
        })
        return state
    }

    test('keeps the method, the status code, the content type, the filter and the scroll position', async ({ page }) => {
        const state = await serveRevisions(page)
        await page.setViewportSize({ width: 1400, height: 500 })
        await page.goto(url)
        await expect(response(page).locator('.source-view')).toBeVisible()
        await request(page).getByLabel('Request content type').selectOption('application/xml')
        await response(page).getByRole('button', { name: /^400/ }).click()
        const filter = page.getByRole('button', { name: /^Only failed/ })
        await filter.click()
        await expect(filter).toHaveAttribute('aria-pressed', 'true')
        // the right side of the service scrolls
        const view = page.locator('.detail-scroll')
        await view.evaluate(el => { el.scrollTop = 150 })
        const scrolled = await view.evaluate(el => el.scrollTop)
        expect(scrolled).toBeGreaterThan(0)

        state.revision = 1

        await expect(response(page).getByRole('button', { name: /^4XX/ })).toBeAttached()
        await expect(page.getByTestId('method-requests')).toHaveText('7')
        await expect(page.getByRole('group', { name: 'Method' }).getByRole('button', { name: /^POST/ })).toHaveAttribute('aria-pressed', 'true')
        await expect(response(page).getByRole('button', { name: /^400/ })).toHaveAttribute('aria-pressed', 'true')
        await expect(request(page).getByLabel('Request content type')).toHaveValue('application/xml')
        await expect(filter).toHaveAttribute('aria-pressed', 'true')
        await expect(page).toHaveURL(/\/paths\/pet\/post\?refresh=1$/)
        expect(await view.evaluate(el => el.scrollTop)).toBe(scrolled)
    })

    test('keeps the method shown under the URL of the path when a method is added', async ({ page }) => {
        const state = { added: false }
        await page.route(/\/api\/services\/http\/Swagger%20Petstore$/, async route => {
            const service = await (await route.fetch()).json()
            const path = service.paths.find((p: { path: string }) => p.path === '/pet/{petId}')
            if (state.added) {
                path.operations.push({ ...path.operations[0], method: 'put' })
                path.operations[0].metrics.requests_total += 5
            }
            await route.fulfill({ json: service })
        })
        await page.goto(`${petstore}/paths/pet/%7BpetId%7D?refresh=1`)
        const buttons = page.getByRole('group', { name: 'Method' }).getByRole('button')
        await expect(buttons).toHaveText(['GET', 'POST', 'DELETE'])
        await buttons.nth(2).click()
        await page.goBack()
        await expect(buttons.nth(0)).toHaveAttribute('aria-pressed', 'true')

        state.added = true

        await expect(buttons).toHaveText(['GET', 'POST', 'PUT', 'DELETE'])
        await expect(buttons.nth(0)).toHaveAttribute('aria-pressed', 'true')
    })
})
