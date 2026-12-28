import type { Locator, Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'

// The files of the Configs view (e2e/mocks/configs.ts). orders/asyncapi.yaml has a change that was not applied, its
// line 17 misses a colon. The folders of the shop have 12 files, so they are closed at first.
const id = (n: number) => `cf000000-0000-4000-8000-${String(n).padStart(12, '0')}`
const measurement = id(13)
const orders = id(6)
const lastSchema = id(28)

function configs(page: Page) {
    const list = page.getByRole('region', { name: 'Configs' })
    const tree = list.getByRole('tree', { name: 'Configs' })
    const detail = page.getByRole('region', { name: 'Config', exact: true })
    return {
        list,
        tree,
        item: (name: string | RegExp) => tree.getByRole('treeitem', { name }),
        failed: list.getByRole('list', { name: 'Failed' }),
        filter: list.getByRole('searchbox', { name: 'Filter configs' }),
        detail,
        title: detail.getByRole('heading', { level: 2 }),
        line: (n: number) => detail.locator('.ace_gutter-cell').getByText(String(n), { exact: true }),
    }
}

// an empty inline block stands with its bottom on the baseline of the text around it
function baseline(element: Locator) {
    return element.evaluate(el => {
        const probe = el.appendChild(document.createElement('span'))
        probe.style.display = 'inline-block'
        const y = probe.getBoundingClientRect().bottom
        probe.remove()
        return y
    })
}

test('Go to line scrolls to the line of the error, each time', async ({ page }) => {
    await page.setViewportSize({ width: 1400, height: 500 })
    await page.goto('/dashboard/configs')
    const view = configs(page)

    await view.failed.getByRole('link', { name: /orders\/asyncapi\.yaml/ }).click()

    await expect(view.title).toHaveText('asyncapi.yaml')
    await expect(view.detail.getByRole('alert')).toContainText('Last change not applied')
    await expect(view.item(/asyncapi\.yaml failed/)).toHaveAttribute('aria-selected', 'true')
    const goTo = view.detail.getByRole('button', { name: 'Go to line 17' })
    await expect(view.line(1)).toBeAttached()

    for (const attempt of ['first', 'again']) {
        await test.step(attempt, async () => {
            await view.detail.locator('.detail-scroll').evaluate(el => el.scrollTop = 0)
            await expect(view.line(17)).not.toBeInViewport()

            await goTo.click()

            await expect(view.line(17)).toBeInViewport()
            await expect(view.detail.locator('.error-marker')).toBeInViewport()
            // the text stays beside its line numbers: the editor itself has not moved
            const number = (await view.line(17).boundingBox())!
            const marker = (await view.detail.locator('.error-marker').boundingBox())!
            expect(Math.abs(number.y - marker.y)).toBeLessThan(2)
        })
    }
    await expect(page).toHaveURL(new RegExp(`/dashboard/config/${orders}$`))
})

test('another file changes only the right side, Back and Forward go through the files', async ({ page }) => {
    const { tabs } = layoutLocators(page)
    await page.goto('/dashboard/configs')
    const view = configs(page)
    await view.failed.getByRole('link', { name: /orders\/asyncapi\.yaml/ }).click()
    await expect(view.title).toHaveText('asyncapi.yaml')
    await view.item(/^data/).click()

    await view.item('petstore.yaml').click()

    await expect(view.title).toHaveText('petstore.yaml')
    await expect(view.item(/^data/)).toHaveAttribute('aria-expanded', 'false')
    await expect(tabs).toHaveText(['petstore.yaml'])

    await page.goBack()
    await expect(view.title).toHaveText('asyncapi.yaml')
    await page.goBack()
    await expect(page).toHaveURL(/\/dashboard\/configs$/)
    await expect(view.detail).toHaveCount(0)
    await expect(view.item(/^data/)).toHaveAttribute('aria-expanded', 'false')
    await page.goForward()
    await expect(view.title).toHaveText('asyncapi.yaml')
    await expect(tabs).toHaveText(['asyncapi.yaml'])
})

test('a direct link shows the file marked and in view in the list', async ({ page }) => {
    await page.setViewportSize({ width: 1400, height: 600 })

    await page.goto(`/dashboard/config/${lastSchema}`)
    const view = configs(page)

    const item = view.tree.locator('[aria-selected="true"]')
    await expect(item).toHaveText(/Response\.yaml/)
    await expect(item).toBeInViewport()
})

test('a link to a line shows the source at that line', async ({ page }) => {
    await page.setViewportSize({ width: 1400, height: 500 })

    await page.goto(`/dashboard/config/${orders}#L17`)
    const view = configs(page)

    await expect(view.detail.getByRole('tab', { name: 'Source' })).toHaveAttribute('aria-selected', 'true')
    await expect(view.line(17)).toBeInViewport()
})

test('the tree works with the keys, Enter selects and Escape closes', async ({ page }) => {
    await page.goto('/dashboard/configs')
    const view = configs(page)
    const folder = view.item(/^Users\/anna/)
    await view.filter.press('ArrowDown')

    await expect(view.item(/^\//)).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(folder).toBeFocused()
    await page.keyboard.press('ArrowRight')
    await expect(folder).toHaveAttribute('aria-expanded', 'true')
    await page.keyboard.press('ArrowRight')
    await expect(view.item(/^data/)).toBeFocused()
    await page.keyboard.press('ArrowRight')
    await page.keyboard.press('ArrowRight')
    await expect(view.item(/^broken\.json/)).toBeFocused()
    await expect(view.detail).toHaveCount(0)

    await page.keyboard.press('Enter')
    await expect(view.title).toHaveText('broken.json')
    await expect(view.item(/^broken\.json/)).toBeFocused()
    await page.keyboard.press('ArrowLeft')
    await expect(view.item(/^data/)).toBeFocused()

    await page.keyboard.press('Escape')
    await expect(page).toHaveURL(/\/dashboard\/configs$/)
    await expect(view.detail).toHaveCount(0)
})

test('a file under Used by opens its folders in the list', async ({ page }) => {
    await page.goto(`/dashboard/config/${measurement}`)
    const view = configs(page)
    const chat = view.item(/^chat( |$)/)
    await expect(chat).toHaveAttribute('aria-expanded', 'true')
    await chat.click()
    await expect(chat).toHaveAttribute('aria-expanded', 'false')

    await view.detail.getByRole('tab', { name: 'Used by 2' }).click()

    // the age stands on the line of the file name
    const cells = view.detail.getByRole('table', { name: 'Used by' }).locator('tbody tr').first().locator('td')
    expect(await baseline(cells.last())).toBeCloseTo(await baseline(cells.first().getByRole('link')), 0)

    await view.detail.getByRole('link', { name: 'chat/websocket.yaml' }).click()

    await expect(view.title).toHaveText('websocket.yaml')
    await expect(chat).toHaveAttribute('aria-expanded', 'true')
    await expect(view.item('websocket.yaml')).toHaveAttribute('aria-selected', 'true')
})

test('a live update keeps selection, folders, filter and focus', async ({ page }) => {
    let fixed = false
    await page.route('**/api/configs', async route => {
        const response = await route.fetch()
        const list = await response.json() as { id: string, error?: unknown }[]
        if (fixed) {
            delete list.find(config => config.id === orders)!.error
        }
        await route.fulfill({ response, json: list })
    })
    await page.goto(`/dashboard/config/${orders}?refresh=1`)
    const view = configs(page)
    await view.item(/^data/).click()
    const petstore = view.item('petstore.yaml')
    await petstore.focus()
    await expect(view.detail.getByRole('alert')).toBeVisible()

    fixed = true

    await expect(view.detail.getByRole('alert')).toHaveCount(0)
    await expect(view.failed.getByRole('link', { name: /orders\/asyncapi\.yaml/ })).toHaveCount(0)
    await expect(view.title).toHaveText('asyncapi.yaml')
    await expect(view.item(/^data/)).toHaveAttribute('aria-expanded', 'false')
    await expect(petstore).toBeFocused()
})

test('below 760 px either the list or the file is shown', async ({ page }) => {
    // the room right of the activity bar and the sidebar
    await page.setViewportSize({ width: 759 + 56 + 280, height: 800 })
    await page.goto('/dashboard/configs')
    const view = configs(page)
    await expect(view.list).toBeVisible()
    await expect(page.getByRole('region', { name: 'Overview' })).toHaveCount(0)

    await view.failed.getByRole('link', { name: /orders\/asyncapi\.yaml/ }).click()

    await expect(view.title).toHaveText('asyncapi.yaml')
    await expect(view.list).toHaveCount(0)

    await view.detail.getByRole('button', { name: 'Configs' }).click()

    await expect(view.list).toBeVisible()
    await expect(view.detail).toHaveCount(0)

    await page.setViewportSize({ width: 760 + 56 + 280, height: 800 })
    await expect(page.getByRole('region', { name: 'Overview' })).toBeVisible()
    await expect(view.list).toBeVisible()

    // on a phone the header of the source wraps its text, its buttons stay side by side
    await page.setViewportSize({ width: 390, height: 844 })
    await view.failed.getByRole('link', { name: /orders\/asyncapi\.yaml/ }).click()
    const top = async (name: string) => (await view.detail.getByRole(name === 'Raw' ? 'link' : 'button', { name }).boundingBox())!.y
    expect(await top('Download raw content')).toBe(await top('Copy raw content'))
})
