import type { Locator, Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'
import { HttpPathModel, HttpRequestLogModel } from '../../models/http'

// The paths of the Swagger Petstore on the left, the selected path on the right (spec dashboard-list-detail-layout).
const petstore = '/dashboard/http/services/Swagger%20Petstore'
const petById = `${petstore}/paths/pet/%7BpetId%7D`

// Room of the area right of the sidebar (activity bar 56 px, sidebar 280 px): both sides from 760 px
const wide = { width: 1280, height: 800 }
const withRoom = (room: number) => ({ width: room + 56 + 280, height: 800 })

// 60 more paths, so that the list scrolls. The operations of each one are those of /pet/findByStatus.
// `update()` is what a live update brings: 5 more requests for each of them and one more path.
async function serveManyPaths(page: Page, count = 60, extra: string[] = []) {
    const template = '/pet/findByStatus'
    let updated = false
    await page.route(/\/api\/services\/http\/Swagger%20Petstore$/, async route => {
        const service = await (await route.fetch()).json()
        const path = service.paths.find((p: { path: string }) => p.path === template)
        const operations = (extra: number) => path.operations.map((o: { metrics: { requests_total: number } }) =>
            ({ ...o, metrics: { ...o.metrics, requests_total: o.metrics.requests_total + extra } }))
        const many = [...extra, ...Array.from({ length: count + (updated ? 1 : 0) }, (_, i) => `/many/item${String(i).padStart(2, '0')}`)]
            .map(name => ({ ...path, path: name, operations: operations(updated ? 5 : 0) }))
        await route.fulfill({ json: { ...service, paths: [...service.paths, ...many] } })
    })
    await page.route(/\/api\/services\/http\/Swagger%20Petstore\/operations\?/, async route => {
        const url = new URL(route.request().url())
        const wanted = url.searchParams.get('path') ?? ''
        if (wanted.startsWith('/many/') || extra.includes(wanted)) {
            url.searchParams.set('path', template)
            await route.fulfill({ response: await route.fetch({ url: url.toString() }) })
            return
        }
        await route.fallback()
    })
    return { update: () => { updated = true } }
}

test.describe('HTTP paths: list and detail', () => {
    test.use({ viewport: wide })

    test('shows the list with the tabs on the left and the overview on the right until a path is selected', async ({ page }) => {
        await page.goto(petstore)
        const list = new EntryListModel(page)
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')

        await expect(sides.left.getByTestId('service-name')).toHaveText('Swagger Petstore')
        await expect(sides.left.getByRole('tab', { name: 'Paths', exact: false })).toHaveAttribute('aria-selected', 'true')
        await expect(list.links).toHaveCount(4)
        await expect(sides.right.getByTestId('service-version')).toHaveText('1.0.6')
        await expect(sides.right.getByTestId('http-path')).toHaveCount(0)
        await expect(list.region.locator('[aria-current]')).toHaveCount(0)
    })

    test('shows a path on the right and marks it, the left side stays', async ({ page }) => {
        await page.goto(petstore)
        const list = new EntryListModel(page)
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')

        await list.entry('/pet/{petId}').click()

        await expect(page).toHaveURL(petById)
        await expect(list.entry('/pet/{petId}')).toHaveAttribute('aria-current', 'page')
        await expect(new HttpPathModel(sides.right).path).toHaveText('/pet/{petId}')
        await expect(sides.left.getByTestId('service-name')).toBeVisible()
        await expect(sides.right.getByRole('navigation', { name: 'Breadcrumb' })).toHaveCount(0)
        await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toHaveCount(0)
    })

    // The tab row is a scroll area (it scrolls sideways), so a flex column may squeeze it when the list has more entries than room.
    test('keeps the header and the tab row at their height when the list is longer than the room', async ({ page }) => {
        await page.goto(petstore)
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        const heights = async () => ({
            header: (await sides.left.getByRole('region', { name: 'Service header' }).boundingBox())!.height,
            tabs: (await sides.left.getByRole('tablist').boundingBox())!.height,
        })
        await expect(new EntryListModel(page).links).toHaveCount(4)
        const short = await heights()

        await serveManyPaths(page)
        await page.goto(petstore)
        await expect(new EntryListModel(page).links).toHaveCount(64)

        expect(await heights()).toEqual(short)
    })

    test('keeps the star at the right edge, in the line of the title, when a long title wraps', async ({ page }) => {
        const long = '/organizations/{organizationId}/projects/{projectId}/environments/{environmentId}/deployments/{deploymentId}/rollbacks'
        await serveManyPaths(page, 0, [long])
        await page.goto(`${petstore}/paths${long.replace(/[{}]/g, c => encodeURIComponent(c))}/get`)
        const path = new HttpPathModel(page.getByTestId('http-path'))
        await expect(path.path).toHaveText(long)

        const title = (await path.path.boundingBox())!
        const star = (await page.getByTestId('http-path').getByRole('button', { name: /^Pin/ }).boundingBox())!

        expect(title.height).toBeGreaterThan(60)
        expect(star.y).toBeLessThan(title.y + 40)
        expect(star.x).toBeGreaterThan(title.x + title.width - 10)
    })

    test('shows a parameter of a path like the rest of its name: no bold text, no other color', async ({ page }) => {
        await page.goto(petById)
        const list = new EntryListModel(page)
        const style = (selector: string) => list.entry('/pet/{petId}').locator(selector).first()
            .evaluate(el => ({ weight: getComputedStyle(el).fontWeight, color: getComputedStyle(el).color }))

        const param = await style('.param')
        const name = await style('.entry-name')

        expect(param).toEqual({ weight: '400', color: name.color })
        expect(name.weight).toBe('400')
    })

    test('keeps the filter, the scroll position and the focus of the list for another path', async ({ page }) => {
        await serveManyPaths(page)
        await page.goto(petstore)
        const list = new EntryListModel(page)
        await list.filter.fill('item')
        await expect(list.links).toHaveCount(60)
        await list.scrollTo(300)
        await expect.poll(() => list.scrollTop()).toBeGreaterThan(250)
        const scrolled = await list.scrollTop()

        await list.entry('/many/item12').click()
        await expect(new HttpPathModel(page.getByTestId('http-path')).path).toHaveText('/many/item12')
        await list.entry('/many/item14').click()

        await expect(new HttpPathModel(page.getByTestId('http-path')).path).toHaveText('/many/item14')
        await expect(list.filter).toHaveValue('item')
        expect(Math.abs(await list.scrollTop() - scrolled)).toBeLessThan(2)
        await expect(list.entry('/many/item14')).toBeFocused()
    })

    test('shows what a live update brings, and keeps the selection, the filter, the scroll position and the focus', async ({ page }) => {
        const server = await serveManyPaths(page)
        await page.goto(`${petstore}?refresh=1`)
        const list = new EntryListModel(page)
        await list.filter.fill('item')
        await expect(list.links).toHaveCount(60)
        await list.scrollTo(300)
        await expect.poll(() => list.scrollTop()).toBeGreaterThan(250)
        const scrolled = await list.scrollTop()
        await list.entry('/many/item12').click()
        await expect(list.entry('/many/item12')).toHaveAttribute('aria-current', 'page')
        const before = Number((await list.entry('/many/item12').innerText()).match(/(\d+)\s*$/)![1])

        server.update()

        await expect(list.links).toHaveCount(61)
        await expect(list.entry('/many/item12')).toContainText(String(before + 5))
        await expect(list.entry('/many/item12')).toHaveAttribute('aria-current', 'page')
        await expect(new HttpPathModel(page.getByTestId('http-path')).path).toHaveText('/many/item12')
        await expect(list.filter).toHaveValue('item')
        expect(Math.abs(await list.scrollTop() - scrolled)).toBeLessThan(2)
        await expect(list.entry('/many/item12')).toBeFocused()
    })

    test('starts the path at the top of the right side', async ({ page }) => {
        await page.setViewportSize({ width: 1280, height: 500 })
        await page.goto(`${petstore}/paths/pet/post`)
        const scroll = page.locator('.detail-scroll')
        await expect(page.getByTestId('http-operation')).toBeVisible()
        await scroll.evaluate(el => { el.scrollTop = 200 })
        await expect.poll(() => scroll.evaluate(el => el.scrollTop)).toBeGreaterThan(0)

        await new EntryListModel(page).entry('/pet/findByStatus').click()

        await expect(new HttpPathModel(page.getByTestId('http-path')).path).toHaveText('/pet/findByStatus')
        expect(await page.locator('.detail-scroll').evaluate(el => el.scrollTop)).toBe(0)
    })

    test('keeps the path on the right while another method of it is shown', async ({ page }) => {
        await page.goto(petById)
        const list = new EntryListModel(page)
        await list.filter.fill('pet')
        await page.getByTestId('http-path').evaluate(el => { el.dataset.mounted = 'yes' })

        await new HttpPathModel(page.getByTestId('http-path')).clickMethod('POST')

        await expect(page).toHaveURL(`${petById}/post`)
        await expect(page.getByTestId('http-path')).toHaveAttribute('data-mounted', 'yes')
        await expect(list.entry('/pet/{petId}')).toHaveAttribute('aria-current', 'page')
        await expect(list.filter).toHaveValue('pet')
    })

    test('goes back and forward through the selected paths', async ({ page }) => {
        await page.goto(petstore)
        const list = new EntryListModel(page)
        await list.entry('/pet/findByStatus').click()
        await list.entry('/pet/{petId}').click()
        await expect(page).toHaveURL(petById)

        await page.goBack()

        await expect(page).toHaveURL(`${petstore}/paths/pet/findByStatus`)
        await expect(list.entry('/pet/findByStatus')).toHaveAttribute('aria-current', 'page')
        await expect(new HttpPathModel(page.getByTestId('http-path')).path).toHaveText('/pet/findByStatus')

        await page.goForward()

        await expect(page).toHaveURL(petById)
        await expect(list.entry('/pet/{petId}')).toHaveAttribute('aria-current', 'page')
    })

    test('brings Back to a path that is out of view in the list', async ({ page }) => {
        await serveManyPaths(page)
        await page.goto(`${petstore}/paths/many/item55`)
        const list = new EntryListModel(page)
        await expect(list.entry('/many/item55')).toBeInViewport()
        await list.entry('/pet/findByStatus').click()
        await list.scrollTo(0)

        await page.goBack()

        await expect(list.entry('/many/item55')).toHaveAttribute('aria-current', 'page')
        await expect(list.entry('/many/item55')).toBeInViewport()
    })

    test('shows the list with the selected path marked and in view for a direct link', async ({ page }) => {
        await serveManyPaths(page)
        await page.goto(`${petstore}/paths/many/item50`)
        const list = new EntryListModel(page)

        await expect(list.entry('/many/item50')).toHaveAttribute('aria-current', 'page')
        await expect(list.entry('/many/item50')).toBeInViewport()
        await expect(new HttpPathModel(page.getByTestId('http-path')).path).toHaveText('/many/item50')
    })

    test('moves the focus with the arrow keys and opens the path with Enter, only while the list has the focus', async ({ page }) => {
        await page.goto(petstore)
        const list = new EntryListModel(page)
        await list.entry('/pet/{petId}').focus()

        await page.keyboard.press('ArrowDown')
        await expect(list.entry('/pet/findByStatus')).toBeFocused()
        // the focus ring is around the whole line
        await expect(list.entry('/pet/findByStatus').locator('xpath=..')).toHaveCSS('outline-style', 'solid')
        await page.keyboard.press('ArrowUp')
        await expect(list.entry('/pet/{petId}')).toBeFocused()
        await page.keyboard.press('ArrowDown')
        await page.keyboard.press('Enter')

        await expect(page).toHaveURL(`${petstore}/paths/pet/findByStatus`)
        await expect(list.entry('/pet/findByStatus')).toHaveAttribute('aria-current', 'page')
    })

    test('closes the menu of the tags with a click outside of it', async ({ page }) => {
        await page.goto(petstore)
        const tags = page.getByRole('button', { name: 'Tags' })

        await tags.click()
        await expect(page.getByRole('checkbox', { name: 'pet', exact: true })).toBeVisible()
        await page.locator('.detail-scroll').click({ position: { x: 5, y: 300 } })

        await expect(page.getByRole('checkbox', { name: 'pet', exact: true })).toHaveCount(0)
    })

    test('shows another path after the tab Paths while a request of a path is open, with nothing left of the request', async ({ page }) => {
        await page.goto('/dashboard/http/services/Books%20API/paths/books')
        const list = new EntryListModel(page)
        const log = new HttpRequestLogModel(page, 'Requests for GET')
        await log.cell(log.rows.first(), 'Time').click()
        await expect(log.panel.element).toBeVisible()
        await expect(page.getByTestId('http-path')).toBeHidden()
        // the log of the path is on the left now, the tab Paths leads to the list
        await expect(list.region).toHaveCount(0)
        await page.getByRole('tab', { name: /^Paths/ }).click()

        await list.entry('/users').click()

        await expect(new HttpPathModel(page.getByTestId('http-path')).path).toHaveText('/users')
        await expect(log.panel.element).toHaveCount(0)
        await expect(page).not.toHaveURL(/request=/)
        await page.locator('.detail-scroll').evaluate(el => { el.scrollTop = 20 })
        await expect(page.locator('.detail-scroll')).toBeVisible()
    })

    test('leaves a path that the filter hides on the right', async ({ page }) => {
        await page.goto(petById)
        const list = new EntryListModel(page)

        await list.filter.fill('Zorem')

        await expect(list.links).toHaveCount(1)
        await expect(list.entry('/pet/{petId}')).toHaveCount(0)
        await expect(new HttpPathModel(page.getByTestId('http-path')).path).toHaveText('/pet/{petId}')
        await expect(page).toHaveURL(petById)
    })

    test('says that an unknown path is not there and the list still works', async ({ page }) => {
        await page.goto(`${petstore}/paths/does/not/exist`)
        const list = new EntryListModel(page)
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')

        await expect(sides.right.getByRole('heading', { name: /Path 'does\/not\/exist' not found/ })).toBeVisible()
        await expect(list.links).toHaveCount(4)
        await expect(list.region.locator('[aria-current]')).toHaveCount(0)

        await list.entry('/pet/{petId}').click()

        await expect(new HttpPathModel(page.getByTestId('http-path')).path).toHaveText('/pet/{petId}')
    })

    test('says that the service is not there on the address of a path, instead of an empty page', async ({ page }) => {
        await page.route(/\/api\/services\/http\/Gone$/, route => route.fulfill({ status: 404, body: 'not found' }))

        await page.goto('/dashboard/http/services/Gone/paths/pet')

        await expect(page.getByRole('heading', { name: 'Service "Gone" not found' })).toBeVisible()
    })

    test('keeps the list when a line is linked in the address', async ({ page }) => {
        await page.goto(petById)
        const list = new EntryListModel(page)
        await list.filter.fill('pet')
        await list.region.evaluate(el => { el.dataset.mounted = 'yes' })

        await page.evaluate(() => {
            history.pushState(history.state, '', `${location.pathname}#L3`)
            dispatchEvent(new PopStateEvent('popstate', { state: history.state }))
        })

        await expect(page).toHaveURL(/#L3$/)
        await expect(list.region).toHaveAttribute('data-mounted', 'yes')
        await expect(list.filter).toHaveValue('pet')
        await expect(page.getByTestId('http-path')).toBeVisible()
    })

    test('keeps refreshing after a click in the list', async ({ page }) => {
        await page.goto(`${petstore}?refresh=2`)

        await new EntryListModel(page).entry('/pet/{petId}').click()

        await expect(page).toHaveURL(`${petById}?refresh=2`)
        await expect(page.locator('.refresh-progress-bar')).toBeVisible()
    })

    test('shows the overview of the service for its name, and the path again for a click in the list', async ({ page }) => {
        await page.goto(petById)
        const list = new EntryListModel(page)
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')

        await sides.left.getByRole('button', { name: 'Swagger Petstore' }).click()

        await expect(sides.right.getByTestId('service-version')).toHaveText('1.0.6')
        await expect(page.getByTestId('http-path')).toHaveCount(0)
        await expect(page).toHaveURL(petById)

        await list.entry('/pet/{petId}').click()

        await expect(page.getByTestId('http-path')).toBeVisible()
        await expect(sides.right.getByTestId('service-version')).toHaveCount(0)
    })

    test.describe('tabs of the service', () => {
        test('lead from a path to the service with that tab, and Back returns to the path', async ({ page }) => {
            await page.goto(petById)
            const sides = new ServiceSidesModel(page, 'Swagger Petstore')
            await expect(sides.left.getByRole('tab', { name: /^Paths/ })).toHaveAttribute('aria-selected', 'true')

            await sides.left.getByRole('tab', { name: 'Servers', exact: true }).click()

            await expect(page).toHaveURL(`${petstore}#tab-servers`)
            await expect(sides.left.getByRole('tab', { name: 'Servers', exact: true })).toHaveAttribute('aria-selected', 'true')
            await expect(page.getByTestId('servers')).toBeVisible()
            await expect(sides.right).toHaveCount(0)

            await page.goBack()

            await expect(page).toHaveURL(petById)
            await expect(page.getByTestId('http-path')).toBeVisible()
        })

        test('keep the filter of the list of the paths', async ({ page }) => {
            await page.goto(petstore)
            const list = new EntryListModel(page)
            const sides = new ServiceSidesModel(page, 'Swagger Petstore')
            await list.filter.fill('Zorem')

            await sides.left.getByRole('tab', { name: 'Servers', exact: true }).click()
            await expect(page.getByTestId('servers')).toBeVisible()
            await sides.left.getByRole('tab', { name: /^Paths/ }).click()

            await expect(list.filter).toHaveValue('Zorem')
            await expect(list.links).toHaveCount(1)
        })

        test('show their table in the full width, header and tabs stay where they are', async ({ page }) => {
            await page.goto(petstore)
            const sides = new ServiceSidesModel(page, 'Swagger Petstore')
            const name = sides.left.getByTestId('service-name')
            const before = await name.boundingBox()

            await sides.left.getByRole('tab', { name: 'Servers', exact: true }).click()

            await expect(page.getByTestId('servers')).toBeVisible()
            const after = await name.boundingBox()
            expect(Math.abs(after!.x - before!.x)).toBeLessThan(20)
            const table = (await page.getByTestId('servers').boundingBox())!
            const view = (await page.locator('.dashboard-body').boundingBox())!
            expect(table.width).toBeGreaterThan(view.width / 2)
        })
    })
})

// The overview on the right while no path is selected: the last failures of the service (Swagger Petstore: one failed request).
test.describe('HTTP paths: overview', () => {
    test.use({ viewport: wide })

    test('opens a failure in the tab of the requests, with the failed request selected', async ({ page }) => {
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        await page.goto(petstore)
        const failed = sides.right.getByRole('region', { name: 'Failed last' })
        const rows = failed.locator('li')
        await expect(rows).toHaveCount(1)
        await expect(rows).toContainText('GET /pet/findByStatus')
        await expect(rows).toContainText('An example script error message')

        await failed.getByRole('link', { name: /findByStatus/ }).click()

        await expect(page).toHaveURL(/\?request=a5348a42-b69d-409f-8698-044d2ba845a3#tab-requests$/)
        await expect(page.getByRole('tab', { name: 'Requests' })).toHaveAttribute('aria-selected', 'true')
        // the whole log is on the left, the failure on the right
        const log = new HttpRequestLogModel(page)
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.panel.element).toBeVisible()
        await expect(page.locator('.sides-left .entry-chip')).toHaveCount(0)
    })

    test('says that nothing failed when the service has had requests', async ({ page }) => {
        await page.route(/\/api\/events\?.*failed=true/, route => route.fulfill({ json: { items: [], page: 1, size: 5, total: 0 } }))
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        await page.goto(petstore)

        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toContainText('Nothing failed.')
    })

    test('says that there are no requests yet when the service has had none', async ({ page }) => {
        await page.route(/\/api\/events\?/, route => route.fulfill({ json: { items: [], page: 1, size: 5, total: 0 } }))
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        await page.goto(petstore)

        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toContainText('No requests yet.')
    })

    test('wraps the failures in a window of 390 px instead of scrolling sideways', async ({ page }) => {
        await page.setViewportSize({ width: 390, height: 800 })
        await page.route(/\/api\/events\?.*failed=true/, async route => {
            if (new URL(route.request().url()).searchParams.get('size') !== '5') {
                return route.fallback()
            }
            const body = await (await route.fetch()).json()
            const [failure] = body.items
            const reason = 'response status code 500 is not defined in the specification for PUT /store/order/{orderId}/status/history'
            const items = ['500 Internal Server Error', '404 Not Found', 'Script error'].map((status, i) => ({
                ...failure, id: `failure-${i}`, traits: { ...failure.traits, path: '/store/order/{orderId}/status/history' }, failure: { status, reason },
            }))
            await route.fulfill({ json: { ...body, items, total: items.length } })
        })
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        await page.goto(petstore)
        await sides.left.getByRole('button', { name: 'Overview', exact: true }).click()
        await expect(sides.right.locator('.failed-last li')).toHaveCount(3)

        const overflow = await page.evaluate(() => [...document.querySelectorAll('.dashboard-view, .detail-scroll')].map(el => el.scrollWidth - el.clientWidth))
        expect(Math.max(...overflow)).toBeLessThanOrEqual(0)
        await expect(sides.right.locator('.failed-last li').first().locator('.failed-time')).toBeVisible()
    })

    test('shows the errors of the specification above the last failures', async ({ page }) => {
        await page.route(/\/api\/services\/http\/Swagger%20Petstore$/, async route => {
            const service = await (await route.fetch()).json()
            service.paths[0].status = 'invalid'
            service.paths[0].errors = [{ message: 'schema of /pet is invalid' }]
            await route.fulfill({ json: service })
        })
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        await page.goto(petstore)

        await expect(sides.right.getByRole('region', { name: 'Errors' })).toContainText('schema of /pet is invalid')
        await expect(sides.right.getByRole('region', { name: 'Failed last' })).toBeVisible()
    })
})

// The colors of a theme: what the user reads in the list and in the overview has the contrast that WCAG asks for (4.5:1 for
// small text), and the selected entry is set off from the others.
test.describe('HTTP paths: both themes', () => {
    test.use({ viewport: wide })

    // the color as the browser paints it, over the first background below the element that isn't transparent
    async function contrastOf(element: Locator): Promise<number> {
        return element.evaluate(el => {
            const canvas = document.createElement('canvas').getContext('2d', { willReadFrequently: true })!
            const rgba = (css: string) => {
                canvas.clearRect(0, 0, 1, 1)
                canvas.fillStyle = '#000'
                canvas.fillStyle = css
                canvas.fillRect(0, 0, 1, 1)
                const [r, g, b, a] = canvas.getImageData(0, 0, 1, 1).data
                return [r!, g!, b!, a! / 255]
            }
            const over = (top: number[], bottom: number[]) => [0, 1, 2].map(i => top[i]! * top[3]! + bottom[i]! * (1 - top[3]!)).concat(1)
            let background = [255, 255, 255, 1]
            const chain: Element[] = []
            for (let node: Element | null = el; node; node = node.parentElement) chain.push(node)
            for (const node of chain.reverse()) {
                background = over(rgba(getComputedStyle(node).backgroundColor), background)
            }
            const text = over(rgba(getComputedStyle(el).color), background)
            const luminance = ([r, g, b]: number[]) => 0.2126 * channel(r!) + 0.7152 * channel(g!) + 0.0722 * channel(b!)
            const channel = (v: number) => { const c = v / 255; return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4 }
            const [a, b] = [luminance(text), luminance(background)]
            return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
        })
    }

    for (const theme of ['dark', 'light']) {
        test(`${theme}: the entries, the counts, the group titles and the overview can be read, the selected entry stands out`, async ({ page }) => {
            await page.addInitScript(t => localStorage.setItem('theme', t), theme)
            await page.goto(`${petstore}/paths/pet/%7BpetId%7D`)
            const list = new EntryListModel(page)
            const sides = new ServiceSidesModel(page, 'Swagger Petstore')
            await page.getByRole('button', { name: 'By tag' }).click()
            await expect(list.links.first()).toBeVisible()

            const selected = list.region.locator('a[aria-current="page"]').first()
            const other = list.region.locator('a:not([aria-current])').first()
            for (const text of [
                selected.locator('.entry-name'), other.locator('.entry-name'), selected.locator('.entry-count'), list.region.locator('.entry-failed').first(),
                list.region.getByRole('heading', { level: 3 }).first(),
            ]) {
                expect(await contrastOf(text), `${await text.innerText()} in the ${theme} theme`).toBeGreaterThanOrEqual(4.5)
            }
            const background = (link: Locator) => link.locator('xpath=..').evaluate(li => getComputedStyle(li).backgroundColor)
            expect(await background(selected)).not.toBe(await background(other))

            await sides.left.getByTestId('service-name').click()
            await expect(sides.right.getByRole('list', { name: 'Failed last' })).toBeVisible()
            for (const text of [sides.right.getByTestId('service-version'), sides.right.getByRole('heading', { name: 'Failed last' }), sides.right.locator('.failed-reason').first()]) {
                expect(await contrastOf(text), `${await text.innerText()} in the ${theme} theme`).toBeGreaterThanOrEqual(4.5)
            }
        })
    }
})

test.describe('HTTP paths: room', () => {
    test('shows both sides from 760 px and one below', async ({ page }) => {
        await page.setViewportSize(withRoom(760))
        await page.goto(petById)
        const list = new EntryListModel(page)
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        await expect(list.links).toHaveCount(4)
        await expect(sides.right.getByTestId('http-path')).toBeVisible()
        await expect(sides.back).toHaveCount(0)

        await page.setViewportSize(withRoom(759))

        await expect(list.region).toHaveCount(0)
        await expect(sides.right.getByTestId('http-path')).toBeVisible()
        await expect(sides.back).toHaveText('Paths')
    })

    test('gives the list 38 % of the room, at least 320 and at most 520 px', async ({ page }) => {
        const widthOf = async () => (await page.getByRole('region', { name: 'Swagger Petstore', exact: true }).boundingBox())!.width
        await page.setViewportSize(withRoom(760))
        await page.goto(petstore)
        await expect(page.getByRole('region', { name: 'Paths', exact: true })).toBeVisible()
        expect(await widthOf()).toBeCloseTo(320, 0)

        await page.setViewportSize(withRoom(1000))
        await expect.poll(widthOf).toBeCloseTo(380, 0)

        await page.setViewportSize(withRoom(1600))
        await expect.poll(widthOf).toBeCloseTo(520, 0)
    })

    test('shows the list with a link to the overview, and the path with a button back that leads to the list as it was', async ({ page }) => {
        await serveManyPaths(page)
        await page.setViewportSize(withRoom(700))
        await page.goto(petstore)
        const list = new EntryListModel(page)
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')
        await expect(sides.right).toHaveCount(0)
        await expect(sides.left.getByRole('button', { name: 'Overview', exact: true })).toBeVisible()
        await list.filter.fill('item')
        await list.scrollTo(300)
        await expect.poll(() => list.scrollTop()).toBeGreaterThan(250)
        const scrolled = await list.scrollTop()

        await list.entry('/many/item12').click()

        await expect(page.getByTestId('http-path')).toBeVisible()
        await expect(list.region).toHaveCount(0)
        await expect(sides.back).toBeVisible()

        await sides.back.click()

        await expect(page).toHaveURL(`${petstore}#tab-paths`)
        await expect(list.filter).toHaveValue('item')
        await expect.poll(async () => Math.abs(await list.scrollTop() - scrolled)).toBeLessThan(2)
        await expect(list.entry('/many/item12')).toBeFocused()
    })

    test('has the link to the overview as plain text in one line above the filter, not as a button', async ({ page }) => {
        await page.setViewportSize({ width: 390, height: 800 })
        await page.goto(petstore)
        const list = new EntryListModel(page)
        const link = page.getByRole('button', { name: 'Overview', exact: true })

        const style = await link.evaluate(el => ({ border: getComputedStyle(el).borderTopWidth, background: getComputedStyle(el).backgroundColor, height: el.getBoundingClientRect().height }))

        expect(style).toEqual({ border: '0px', background: 'rgba(0, 0, 0, 0)', height: expect.any(Number) })
        expect(style.height).toBeLessThan(26)
        const [linkBox, filterBox] = [await link.boundingBox(), await list.filter.boundingBox()]
        expect(linkBox!.y + linkBox!.height).toBeLessThanOrEqual(filterBox!.y)
        expect(filterBox!.x + filterBox!.width).toBeLessThanOrEqual(390)
    })

    test('shows the overview in the full width with a button back to the list', async ({ page }) => {
        await page.setViewportSize(withRoom(700))
        await page.goto(petstore)
        const list = new EntryListModel(page)
        const sides = new ServiceSidesModel(page, 'Swagger Petstore')

        await sides.left.getByRole('button', { name: 'Overview', exact: true }).click()

        await expect(sides.right.getByTestId('service-version')).toHaveText('1.0.6')
        await expect(list.region).toHaveCount(0)

        await sides.back.click()

        await expect(list.links).toHaveCount(4)
        await expect(page).toHaveURL(petstore)
    })

    test('has request body and response side by side from 700 px of the path view, and below each other under it', async ({ page }) => {
        const request = page.getByRole('region', { name: 'Request body' })
        const response = page.getByRole('region', { name: 'Response', exact: true })
        const sideBySide = async () => {
            const [a, b] = [(await request.boundingBox())!, (await response.boundingBox())!]
            return b.x > a.x + a.width - 1
        }
        await page.setViewportSize({ width: 1550, height: 900 })
        await page.goto(`${petstore}/paths/pet/post`)
        await expect(response.locator('.source-view')).toBeVisible()

        expect(await sideBySide()).toBe(true)
        expect((await page.locator('.operation-view').boundingBox())!.width).toBeGreaterThanOrEqual(700)

        await page.setViewportSize({ width: 1540, height: 900 })

        await expect.poll(sideBySide).toBe(false)
    })
})
