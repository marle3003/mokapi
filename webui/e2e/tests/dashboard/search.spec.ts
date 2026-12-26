import type { Locator, Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'
import { HttpRequestLogModel } from '../models/http'
import { SearchModel } from '../models/search'
import { clickOnPausedClock, pauseClock } from '../helpers/clock'

// The search view: the results on the left, the selected one on the right in the view that the dashboard has for it
// (spec dashboard-search). The mock of the search API (e2e/mocks/search.ts) answers these texts:
//   pet            5 recorded, 8 defined, no file       findByStatus   3 recorded (one failed), 2 defined
//   chat           19 recorded, 7 defined, 2 files      api            48 recorded, 4 defined
//   mokapi         32 recorded, 10 defined, 4 files     quarterly      1 mail
//   alice          12 recorded, 2 defined (a mailbox and an LDAP entry)
//   ReferenceError 1 log entry                          books          12 recorded, 11 defined, 1 file
//   zzz            nothing                              crash          a 500           +++  a 400
// How the logic of the left side and the kinds of results on the right behave is tested in Vitest (SearchList.test.ts,
// SearchDetail.test.ts), here is the flow in a browser.

test.use({ viewport: { width: 1400, height: 900 } })

// Room of the area right of the sidebar (activity bar 56 px, sidebar 280 px)
const withRoom = (room: number) => ({ width: room + 56 + 280, height: 800 })

function useSearch(page: Page) {
    return { ...layoutLocators(page), search: new SearchModel(page) }
}

const searchRequests = (page: Page) => {
    const urls: string[] = []
    page.on('request', request => {
        if (request.url().includes('/api/search/query')) {
            urls.push(request.url())
        }
    })
    return urls
}

// ids and the key of a result, from the API that the dashboard asks
async function recorded(page: Page, q: string): Promise<{ id: string, title: string, failure?: unknown }[]> {
    const { results } = await (await page.request.get(`/api/search/query?q=${encodeURIComponent(q)}&group=recorded&limit=100`)).json()
    return results.map((r: { params: { id: string }, title: string, event: { failure?: unknown } }) => ({ id: r.params.id, title: r.title, failure: r.event.failure }))
}

const newTab = { modifiers: ['ControlOrMeta' as const] }

// The Search icon of the activity bar and `/` open the Search tab (or activate the open one) and focus the input. The sidebar
// has no mode of its own: it shows the services, whatever the search shows.
test.describe('Dashboard search: opening', () => {
    test('the Search icon opens a Search tab with the focus in the input, and the sidebar shows the services', async ({ page }) => {
        const { search, activityBar, sidebar, tabs, activeTab } = useSearch(page)
        await page.goto('/dashboard')
        await expect(sidebar).toBeVisible()
        const icon = activityBar.getByRole('button', { name: 'Search' })
        await expect(icon).not.toHaveAttribute('aria-current', 'page')

        await icon.click()

        await expect(page).toHaveURL(/\/dashboard\/search$/)
        await expect(tabs).toHaveText(['Overview', 'Search'])
        await expect(activeTab).toHaveText('Search')
        await expect(search.input).toBeFocused()
        await expect(search.input).toHaveValue('')
        await expect(sidebar).toBeVisible()
        await expect(sidebar.getByRole('link', { name: 'Overview' })).toBeVisible()
        await expect(icon).toHaveAttribute('aria-current', 'page')
    })

    test('the Search icon activates the open Search tab as it was left, and focuses the input again', async ({ page }) => {
        const { search, activityBar, tabs, activeTab } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')
        await search.rows.first().click()
        const address = page.url()
        await activityBar.getByRole('link', { name: 'Configs' }).click(newTab)
        await expect(activeTab).toHaveText('Configs')
        const icon = activityBar.getByRole('button', { name: 'Search' })

        await icon.click()

        await expect(page).toHaveURL(address)
        await expect(tabs).toHaveText(['Search', 'Configs'])
        await expect(activeTab).toHaveText('Search')
        await expect(search.input).toBeFocused()
        await expect(search.input).toHaveValue('pet')
        await expect(search.selectedRow).toHaveCount(1)

        // also while the tab is active already
        await search.tipsToggle.focus()
        await expect(search.input).not.toBeFocused()
        await icon.click()

        await expect(search.input).toBeFocused()
        await expect(tabs).toHaveCount(2)
        await expect(page).toHaveURL(address)
    })

    test('/ opens a Search tab with the focus in the input, a second / does not open another one', async ({ page }) => {
        const { search, sidebar, tabs, activeTab } = useSearch(page)
        await page.goto('/dashboard')
        await expect(sidebar).toBeVisible()

        await page.keyboard.press('/')

        await expect(page).toHaveURL(/\/dashboard\/search$/)
        await expect(tabs).toHaveText(['Overview', 'Search'])
        await expect(activeTab).toHaveText('Search')
        await expect(search.input).toBeFocused()
        await expect(search.input).toHaveValue('')
        await expect(sidebar).toBeVisible()

        await search.tipsToggle.focus()
        await expect(search.input).not.toBeFocused()
        await page.keyboard.press('/')

        await expect(search.input).toBeFocused()
        await expect(tabs).toHaveCount(2)
    })

    test('/ is typed into the input, not taken as shortcut', async ({ page }) => {
        const { search, tabs } = useSearch(page)
        await page.goto('/dashboard/search')
        await expect(search.input).toBeFocused()

        await search.input.press('/')

        await expect(search.input).toHaveValue('/')
        await expect(tabs).toHaveCount(1)
    })

    test('the icon and / are gone when the search is not enabled', async ({ page }) => {
        const { activityBar, sidebar, tabs } = useSearch(page)
        await page.route('**/api/info', route => route.fulfill({
            json: { version: '0.11.0', activeServices: ['http'], search: { enabled: false } }
        }))
        await page.goto('/dashboard')
        await expect(sidebar).toBeVisible()

        await expect(activityBar.getByRole('button', { name: 'Search' })).toHaveCount(0)
        await page.keyboard.press('/')

        await expect(page).toHaveURL(/\/dashboard$/)
        await expect(tabs).toHaveText(['Overview'])
    })

    test('a collapsed sidebar stays as it is, the Services icon opens it with the services', async ({ page }) => {
        const { search, activityBar, sidebar } = useSearch(page)
        await page.addInitScript(() => localStorage.setItem('dashboard-sidebar-collapsed', 'true'))
        await page.goto('/dashboard')
        await expect(sidebar).toBeHidden()
        const services = activityBar.getByRole('button', { name: 'Services' })
        await expect(services).toHaveAttribute('aria-pressed', 'false')

        await activityBar.getByRole('button', { name: 'Search' }).click()

        await expect(search.input).toBeFocused()
        await expect(sidebar).toBeHidden()

        await services.click()

        await expect(sidebar).toBeVisible()
        await expect(services).toHaveAttribute('aria-pressed', 'true')
        await expect(sidebar.getByRole('link', { name: 'Overview' })).toBeVisible()
    })

    test('the texts that the old panel saved are not read: a new Search tab starts empty', async ({ page }) => {
        const { search, activityBar } = useSearch(page)
        const urls = searchRequests(page)
        await page.addInitScript(() => {
            localStorage.setItem('dashboard-search-query', JSON.stringify('pet'))
            localStorage.setItem('dashboard-search-facets', JSON.stringify({ type: 'Kafka' }))
        })
        await page.goto('/dashboard')

        await activityBar.getByRole('button', { name: 'Search' }).click()

        await expect(search.input).toHaveValue('')
        await expect(search.left.getByText('Finds what you defined')).toBeVisible()
        expect(urls).toEqual([])
    })

    test.describe('in a narrow window', () => {
        test.use({ viewport: { width: 600, height: 800 } })

        test('/ opens the Search tab with the focus in the input, the overlay of the sidebar stays closed', async ({ page }) => {
            const { search, activityBar, sidebar, tabs } = useSearch(page)
            await page.goto('/dashboard')
            await expect(activityBar).toBeVisible()

            await page.keyboard.press('/')

            await expect(tabs).toHaveText(['Overview', 'Search'])
            await expect(search.input).toBeFocused()
            await expect(sidebar).toBeHidden()
        })

        test('the Search icon closes the overlay of the sidebar, which would cover the search', async ({ page }) => {
            const { search, activityBar, sidebar } = useSearch(page)
            await page.goto('/dashboard')
            await activityBar.getByRole('button', { name: 'Services' }).click()
            await expect(sidebar).toBeVisible()

            await activityBar.getByRole('button', { name: 'Search' }).click()

            await expect(search.input).toBeFocused()
            await expect(sidebar).toBeHidden()
        })
    })
})

test.describe('Dashboard search: nothing typed', () => {
    test('says what the search finds, offers three example queries and the search tips, and the input has the focus', async ({ page }) => {
        const { search } = useSearch(page)
        const urls = searchRequests(page)
        await page.goto('/dashboard/search')

        await expect(search.left.getByText('Finds what you defined, what Mokapi recorded and your files.')).toBeVisible()
        await expect(search.examples).toHaveText([
            '+statusCode:>=400 +type:eventRequests that were answered with an error',
            'method:GETGET operations and the GET requests that were sent',
            'type:configYour configuration files',
        ])
        await expect(search.tipsToggle).toBeVisible()
        await expect(search.input).toBeFocused()
        await expect(search.chips).toHaveCount(0)
        await expect(search.alert).toHaveCount(0)
        // there is nothing to select from yet
        await expect(search.right.getByRole('heading')).toHaveCount(0)
        expect(urls).toEqual([])
    })

    test('a click on an example query searches for it', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search')

        await search.examples.nth(1).click()

        await expect(search.input).toHaveValue('method:GET')
        await expect(page).toHaveURL(/\/dashboard\/search\?q=method:GET$/)
        await expect(search.left.getByRole('heading', { name: 'Nothing contains "method:GET"' })).toBeVisible()
    })

    test('the search tips open and close below the list', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search')
        await expect(search.tips).toBeHidden()

        await search.tipsToggle.click()
        await expect(search.tips).toBeVisible()
        await expect(search.tips).toContainText('Words are combined with OR.')
        await expect(search.tipsToggle).toHaveAttribute('aria-expanded', 'true')

        await search.tipsToggle.click()
        await expect(search.tips).toBeHidden()
    })

    test('a link with the old parameters type and index opens the search with its text only', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet&type=Kafka&index=3')

        await expect(search.input).toHaveValue('pet')
        await expect(search.chip('All')).toContainText('13')
        await expect(search.chip('Recorded')).toHaveAttribute('aria-pressed', 'false')
    })
})

test.describe('Dashboard search: typing', () => {
    test('searches 1 s after the last key and writes the text into the address', async ({ page }) => {
        const { search } = useSearch(page)
        const urls = searchRequests(page)
        await page.goto('/dashboard/search')

        await search.input.pressSequentially('pet')
        await page.waitForTimeout(500)
        expect(urls).toEqual([])

        await expect(search.rows.first()).toBeVisible()
        await expect(page).toHaveURL(/\/dashboard\/search\?q=pet$/)
        expect(urls.length).toBe(3)
    })

    test('searches at once with Enter', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search')

        await search.input.fill('quarterly')
        await search.input.press('Enter')

        await expect(search.rows).toHaveCount(1)
        await expect(search.row('Quarterly report')).toBeVisible()
    })

    test('does not search for less than 3 characters', async ({ page }) => {
        const { search } = useSearch(page)
        const urls = searchRequests(page)
        await page.goto('/dashboard/search?q=pet')
        await expect(search.rows.first()).toBeVisible()
        urls.length = 0

        await search.input.fill('pe')
        await search.input.press('Enter')

        await expect(search.left.getByText('Finds what you defined')).toBeVisible()
        expect(urls).toEqual([])
    })

    test('does not search again by itself', async ({ page }) => {
        const { search } = useSearch(page)
        const urls = searchRequests(page)
        await page.clock.install()
        await page.goto('/dashboard/search?q=pet')
        await expect(search.rows.first()).toBeVisible()
        const asked = urls.length

        await page.clock.fastForward(120_000)
        await page.waitForTimeout(500)

        expect(urls.length).toBe(asked)
    })

    test('Enter searches again with the same text and keeps the selected result', async ({ page }) => {
        const { search } = useSearch(page)
        const urls = searchRequests(page)
        await page.goto('/dashboard/search?q=pet')
        await search.rows.first().click()
        await expect(page).toHaveURL(/selected=/)
        urls.length = 0

        await search.input.press('Enter')

        await expect.poll(() => urls.length).toBe(3)
        await expect(page).toHaveURL(/selected=/)
    })

    test('the button and Escape clear the text, the selected result goes with it', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')
        await expect(search.rows.first()).toBeVisible()

        await search.clear.click()
        await expect(search.input).toHaveValue('')
        await expect(page).toHaveURL(/\/dashboard\/search$/)
        await expect(search.clear).toHaveCount(0)

        await search.input.fill('quarterly')
        await search.input.press('Enter')
        await search.rows.first().click()
        await expect(search.selectedRow).toHaveCount(1)
        await search.input.focus()
        await search.input.press('Escape')
        await expect(search.input).toHaveValue('')
        await expect(page).toHaveURL(/\/dashboard\/search$/)
    })

    test('Escape in an empty input closes the selected result of a link', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?selected=event%3Ahttp%3Ano-such-event')
        await expect(search.right.getByRole('heading', { name: 'HTTP request not found' })).toBeVisible()
        await expect(search.input).toBeFocused()

        await search.input.press('Escape')

        await expect(page).not.toHaveURL(/selected=/)
        await expect(search.right.getByRole('heading', { name: 'HTTP request not found' })).toHaveCount(0)
    })

    test('names an open quote at once, with the search tips open, and searches when the text is complete', async ({ page }) => {
        const { search } = useSearch(page)
        const urls = searchRequests(page)
        await page.goto('/dashboard/search')

        await search.input.fill('"open')

        await expect(search.alert).toContainText('A quote is not closed')
        await expect(search.alert).toContainText('Close it with " or remove it.')
        await expect(search.tips).toBeVisible()
        await expect(search.tipsToggle).toHaveCount(0)
        expect(urls).toEqual([])

        await search.input.fill('"pet"')
        await search.input.press('Enter')
        await expect(search.alert).toHaveCount(0)
        await expect(search.tips).toBeHidden()
    })

    test('names a field without a value', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search')

        await search.input.fill('name:')

        await expect(search.alert).toContainText('"name:" needs a value')
    })
})

test.describe('Dashboard search: states', () => {
    test('says what nothing contains, with the text and a wildcard to try, and that older events are no longer kept', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=zzz')

        await expect(search.left.getByRole('heading', { name: 'Nothing contains "zzz"' })).toBeVisible()
        await expect(search.left.getByText('Try zzz* to find words that start with it.')).toBeVisible()
        await expect(search.left.getByText('Older events are no longer kept.')).toBeVisible()
        await expect(search.chips).toHaveCount(0)
    })

    test('says Search failed with the reason and searches again with Try again', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=crash')

        await expect(search.alert).toContainText('Search failed')
        await expect(search.alert).toContainText('index closed')

        await search.input.fill('quarterly')
        await search.input.press('Enter')
        await expect(search.alert).toHaveCount(0)
        await expect(search.rows).toHaveCount(1)
    })

    test('tries the same search again with Try again', async ({ page }) => {
        const { search } = useSearch(page)
        const urls = searchRequests(page)
        await page.goto('/dashboard/search?q=crash')
        await expect(search.alert).toContainText('Search failed')
        const before = urls.length

        await search.alert.getByRole('button', { name: 'Try again' }).click()

        await expect(search.alert).toContainText('Search failed')
        expect(urls.length).toBe(before + 3)
    })

    test('says that the query cannot be read when the server answers 400, with the search tips open', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=%2B%2B%2B')

        await expect(search.alert).toHaveText("The query can't be read")
        await expect(search.tips).toBeVisible()
    })

    test('says Searching... and keeps the last results, dimmed, while the next search runs', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')
        await expect(search.rows.first()).toBeVisible()
        const before = await search.rows.count()
        await page.route('**/api/search/query?*', async route => {
            await new Promise(resolve => setTimeout(resolve, 1500))
            await route.continue()
        })

        await search.input.fill('quarterly')
        await search.input.press('Enter')

        await expect(search.left.getByRole('status').filter({ hasText: 'Searching...' })).toBeVisible()
        await expect(search.rows).toHaveCount(before)
        await expect(search.group('Recorded')).toHaveCSS('opacity', '0.55')
        await expect(search.rows).toHaveCount(1)
        await expect(search.group('Recorded')).toHaveCSS('opacity', '1')
    })

    test('says Searching... for the first search', async ({ page }) => {
        const { search } = useSearch(page)
        await page.route('**/api/search/query?*', async route => {
            await new Promise(resolve => setTimeout(resolve, 1500))
            await route.continue()
        })
        await page.goto('/dashboard/search?q=pet')

        await expect(search.left.getByRole('status').filter({ hasText: 'Searching...' })).toBeVisible()
        await expect(search.rows.first()).toBeVisible()
    })

    test('keeps the results, dimmed, while the connection is lost', async ({ page, dashboard }) => {
        await page.clock.install()
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')
        await expect(search.rows.first()).toBeVisible()
        await pauseClock(page)
        const before = await search.rows.count()

        await page.route('**/api/info', route => route.abort('connectionrefused'))
        await page.clock.runFor(5000)

        await expect(dashboard.connectionLostBanner).toBeVisible()
        await expect(search.rows).toHaveCount(before)
        await expect(search.group('Recorded')).toHaveCSS('opacity', '0.55')
    })
})

test.describe('Dashboard search: groups and chips', () => {
    test('lists Recorded, Defined and Files, 6 results of each, with the number of every chip', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=chat')

        await expect(search.chips.getByRole('button')).toHaveText(['All 28', 'Recorded 19', 'Defined 7', 'Files 2'])
        await expect(search.group('Recorded').locator('a.search-item')).toHaveCount(6)
        await expect(search.group('Defined').locator('a.search-item')).toHaveCount(6)
        await expect(search.group('Files').locator('a.search-item')).toHaveCount(2)
        await expect(search.group('Files').getByRole('button', { name: /Show all/ })).toHaveCount(0)
    })

    test('Show all selects the chip of the group, which lists its results in one list', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=chat')

        await search.group('Recorded').getByRole('button', { name: 'Show all 19' }).click()

        await expect(page).toHaveURL(/q=chat&group=recorded$/)
        await expect(search.chip('Recorded')).toHaveAttribute('aria-pressed', 'true')
        await expect(search.rows).toHaveCount(19)
        await expect(search.left.getByRole('heading', { level: 3 })).toHaveCount(0)
    })

    test('a chip without results is disabled', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')

        await expect(search.chip('Files')).toBeDisabled()
        await expect(search.chip('Defined')).toBeEnabled()
    })

    test('a chip lists 20 results and Load more adds the next page', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=api&group=recorded')
        await expect(search.rows).toHaveCount(20)
        await expect(search.left.getByText('20 of 48')).toBeVisible()

        await search.left.getByRole('button', { name: 'Load more' }).click()
        await expect(search.rows).toHaveCount(40)

        await search.left.getByRole('button', { name: 'Load more' }).click()
        await expect(search.rows).toHaveCount(48)
        await expect(search.left.getByRole('button', { name: 'Load more' })).toHaveCount(0)
    })

    test('the select Protocol filters by protocol and the chips follow', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=mokapi')
        await expect(search.protocol.locator('option')).toHaveText(['Protocol', 'HTTP (3)', 'Kafka (13)', 'MQTT (1)', 'LDAP (16)', 'Mail (8)'])

        await search.protocol.selectOption('kafka')

        await expect(page).toHaveURL(/protocol=kafka/)
        await expect(search.chips.getByRole('button')).toHaveText(['All 13', 'Recorded 10', 'Defined 3', 'Files 0'])
        await expect(search.chip('Files')).toBeDisabled()
        await expect(search.protocol.locator('option')).toHaveText(['Protocol', 'HTTP (3)', 'Kafka (13)', 'MQTT (1)', 'LDAP (16)', 'Mail (8)'])

        // the first option removes the restriction
        await search.protocol.selectOption('')

        await expect(page).not.toHaveURL(/protocol=/)
        await expect(search.chip('Files')).toBeEnabled()
        await expect(search.protocol).toHaveValue('')
    })

    test('the select Protocol lines up with the chips: below them at the same left edge, beside them with the same gap', async ({ page }) => {
        const { search } = useSearch(page)
        const box = async (locator: Locator) => (await locator.boundingBox())!
        await page.goto('/dashboard/search?q=mokapi')
        await expect(search.protocol).toBeVisible()

        // the left side is about 376 px wide at 1400 px: the select is in a row of its own
        const chips = search.chips.getByRole('button')
        const first = await box(chips.first())
        const select = await box(search.protocol)
        expect(select.y).toBeGreaterThan(first.y + first.height)
        expect(select.x).toBeCloseTo(first.x, 1)

        // the whole width of the window is the list: one row, centered on the chips and as far from the last one as the chips from each other
        await page.setViewportSize({ width: 700, height: 900 })
        const [one, two, last] = [await box(chips.nth(0)), await box(chips.nth(1)), await box(chips.last())]
        const beside = await box(search.protocol)
        expect(beside.y + beside.height / 2).toBeCloseTo(last.y + last.height / 2, 0)
        expect(beside.x - (last.x + last.width)).toBeCloseTo(two.x - (one.x + one.width), 1)
    })

    test('a filter without a match says which one and Clear filter leaves it', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=quarterly&protocol=http&group=recorded')

        await expect(search.left.getByRole('heading', { name: 'No HTTP result in Recorded' })).toBeVisible()

        await search.left.getByRole('button', { name: 'Clear filter' }).click()

        await expect(page).toHaveURL(/q=quarterly$/)
        await expect(search.rows).toHaveCount(1)
    })

    test('a failed request shows its status and its reason, a documented response is no status', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=findByStatus')

        const failed = search.rows.filter({ hasText: 'Script error: An example script error message' })
        await expect(failed).toHaveCount(1)
        await expect(failed.locator('.search-item-reason')).toHaveClass(/error/)
        await expect(failed.locator('.search-item-status')).toHaveText('201')
        await expect(search.group('Defined').locator('.search-item-status')).toHaveCount(0)
        await expect(search.group('Defined').locator('a.search-item')).toHaveCount(2)
    })

    test('a result shows the matched text in bold, never as markup', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=quarterly')

        await expect(search.rows.first().locator('mark')).toHaveText('Quarterly')
        await expect(search.rows.first().locator('mark')).toHaveCSS('font-weight', '700')
    })
})

test.describe('Dashboard search: the address', () => {
    test('a reload restores the text, the filters and the selected result', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=chat&group=recorded')
        await search.rows.nth(3).click()
        const address = page.url()
        expect(address).toContain('selected=')

        await page.reload()

        await expect(search.input).toHaveValue('chat')
        await expect(search.chip('Recorded')).toHaveAttribute('aria-pressed', 'true')
        await expect(search.selectedRow).toHaveCount(1)
        await expect(search.right.getByRole('region', { name: /details$/ })).toBeVisible()
        expect(page.url()).toBe(address)
    })

    test('a selection replaces the history step, Back returns to the previous search', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')
        await search.input.fill('quarterly')
        await search.input.press('Enter')
        await expect(search.rows).toHaveCount(1)
        const steps = await page.evaluate(() => history.length)

        await search.rows.first().click()
        await expect(page).toHaveURL(/selected=/)
        expect(await page.evaluate(() => history.length)).toBe(steps)

        await page.goBack()

        await expect(search.input).toHaveValue('pet')
        await expect(search.selectedRow).toHaveCount(0)
        await expect(search.rows.first()).toBeVisible()
    })

    test('a new text leaves the selected result, a chip keeps it', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=chat')
        await search.group('Recorded').locator('a.search-item').first().click()
        await expect(page).toHaveURL(/selected=/)

        await search.chip('Recorded').click()
        await expect(page).toHaveURL(/group=recorded.*selected=|selected=.*group=recorded/)

        await search.input.fill('quarterly')
        await search.input.press('Enter')
        await expect(page).not.toHaveURL(/selected=/)
    })
})

test.describe('Dashboard search: the results of every protocol', () => {
    test('an MQTT and a WebSocket result have a row and a view, the old view had none for them', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=chat&group=defined')
        await expect(page.getByText('Search Result Item not defined')).toHaveCount(0)

        await search.row('Channel /chat', 'WebSocket').click()

        await expect(search.title).toHaveText('/chat')
        await expect(search.openAsTab).toHaveAttribute('href', /\/dashboard\/websocket\/service\/WebSocket%20Chat%20API\/channels\/%2Fchat$/)
    })

    test('a request of a WebSocket service is a result and shows the panel of its log', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=alice&group=recorded')
        await expect(search.rows.first()).toContainText('WebSocket')

        await search.rows.first().click()

        await expect(search.right.getByRole('region', { name: 'Message details' })).toBeVisible()
        await expect(search.openAsTab).toHaveAttribute('href', /\/dashboard\/websocket\/messages\//)
    })

    test('a mailbox, an LDAP entry with its password masked and a service have their views', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=alice&group=defined')
        await expect(search.rows).toHaveCount(2)

        await search.row('cn=alice,cn=users,dc=mokapi,dc=io').click()
        await expect(search.title).toHaveText('cn=alice,cn=users,dc=mokapi,dc=io')
        await expect(search.right.getByRole('table', { name: 'Attributes' })).toContainText('********')
        await expect(search.right.getByRole('table', { name: 'Attributes' })).not.toContainText('s3cret')
        await expect(search.openAsTab).toHaveAttribute('href', /\/dashboard\/ldap\/service\/LDAP%20Testserver$/)

        await search.row('alice@mokapi.io').click()
        await expect(search.title).toHaveText('alice@mokapi.io')
        await expect(search.openAsTab).toHaveAttribute('href', /\/dashboard\/mail\/service\/Mail%20Testserver\/maiboxes\/alice@mokapi\.io$/)
    })

    test('a file shows its source and opens the configuration file', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=books&group=files')

        await search.row('books.json').click()

        await expect(search.right.getByText('file://books.json').first()).toBeVisible()
        await expect(search.openAsTab).toHaveAttribute('href', /\/dashboard\/config\/c0f19000-0000-4000-8000-000000000001$/)
    })

    test('a log entry shows the whole text, its level and its time, and has no page to open', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=ReferenceError')
        await expect(search.rows).toHaveCount(1)
        await expect(search.rows.first()).toContainText('Log')

        await search.rows.first().click()

        const entry = search.right.getByRole('region', { name: 'Log entry' })
        await expect(entry).toContainText('ERROR')
        await expect(entry).toContainText('script examples/mokapi/pets.js failed: ReferenceError: foo is not defined')
        await expect(search.openAsTab).toHaveCount(0)
        await expect(search.previous).toBeVisible()
    })

    test('the second line of the list has the matched text of a service and a path', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=findByStatus&group=defined')

        await expect(search.rows.nth(0).locator('.badge')).toHaveText('HTTP')
        await expect(search.rows.nth(1).locator('.badge')).toHaveText('GET')
        await expect(search.rows.nth(1)).toContainText('Swagger Petstore')
    })
})

test.describe('Dashboard search: the selected result', () => {
    test('a request shows what the detail panel of the request log shows', async ({ page }) => {
        const { search } = useSearch(page)
        const [request] = (await recorded(page, 'findByStatus')).filter(r => r.failure)
        await page.goto(`/dashboard/http/log?request=${request!.id}`)
        const panel = page.getByRole('region', { name: 'Request details' })
        await expect(panel.getByRole('tab', { name: 'Response' })).toBeVisible()
        const inLog = await search.content(panel)
        const tabsInLog = await panel.getByRole('tab').allTextContents()

        await page.goto('/dashboard/search?q=findByStatus&group=recorded')
        await search.rows.filter({ hasText: 'Script error' }).click()

        const beside = search.right.getByRole('region', { name: 'Request details' })
        await expect(beside.getByRole('tab', { name: 'Response' })).toBeVisible()
        expect(await beside.getByRole('tab').allTextContents()).toEqual(tabsInLog)
        expect(await search.content(beside)).toBe(inLog)
        // the page of the request is behind Open as tab, so the panel has no Full details here
        await expect(beside.getByRole('link', { name: 'Full details' })).toHaveCount(0)
        await expect(search.openAsTab).toHaveAttribute('href', new RegExp(`/dashboard/http/requests/${request!.id}$`))
    })

    test('a path shows what the path view shows, with the method selected', async ({ page }) => {
        const { search } = useSearch(page)
        // the generated example of the response differs from load to load, so the parts that are the same are compared
        const parts = async (view: Locator) => ({
            path: await view.getByTestId('path').innerText(),
            methods: await view.getByRole('group', { name: 'Method' }).innerText(),
            numbers: await view.getByTestId('method-numbers').innerText(),
            summary: await view.getByTestId('summary').innerText(),
            parameters: await view.getByRole('region', { name: 'Parameters' }).innerText(),
            sections: await view.getByRole('region').evaluateAll(sections => sections.map(s => s.getAttribute('aria-label'))),
        })
        await page.goto('/dashboard/http/services/Swagger%20Petstore/paths/pet/%7BpetId%7D/get')
        const view = page.getByTestId('http-path')
        await expect(view.getByTestId('path')).toHaveText('/pet/{petId}')
        await expect(view.getByTestId('http-operation')).toBeVisible()
        const inView = await parts(view)

        await page.goto('/dashboard/search?q=petId&group=defined')
        await search.row('/pet/{petId}', 'GET').click()

        const beside = search.right.getByTestId('http-path')
        await expect(beside.getByTestId('http-operation')).toBeVisible()
        expect(await parts(beside)).toEqual(inView)
        await expect(beside.getByRole('button', { name: 'GET' })).toHaveAttribute('aria-pressed', 'true')
        await expect(search.openAsTab).toHaveAttribute('href', /\/dashboard\/http\/services\/Swagger%20Petstore\/paths\/pet\/%7BpetId%7D\/get$/)
    })

    test('the method buttons of a path switch the method inside of the search and change the selection', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=petId&group=defined')
        await search.row('/pet/{petId}', 'GET').click()
        const before = page.url()

        await search.right.getByTestId('http-path').getByRole('button', { name: /^DELETE/ }).click()

        await expect(page).toHaveURL(/\/dashboard\/search\?q=petId&group=defined&selected=http:Swagger%2520Petstore:DELETE/)
        expect(page.url()).not.toBe(before)
        await expect(search.selectedRow).toHaveCount(1)
        await expect(search.selectedRow.locator('.badge')).toHaveText('DELETE')
        await expect(search.right.getByTestId('http-path').getByRole('button', { name: /^DELETE/ })).toHaveAttribute('aria-pressed', 'true')
    })

    test('a path that is not in the list has no neighbours', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=zzz&selected=http%3ASwagger%2520Petstore%3AGET%3A%252Fpet%252F%257BpetId%257D')

        await expect(search.right.getByTestId('http-path')).toBeVisible()
        await expect(search.previous).toHaveAttribute('aria-disabled', 'true')
        await expect(search.next).toHaveAttribute('aria-disabled', 'true')
    })

    test('a service shows its overview and opens the service', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=kafka&group=defined')

        await search.row('Kafka World').click()

        await expect(search.title).toHaveText('Kafka World')
        await expect(search.openAsTab).toHaveAttribute('href', /\/dashboard\/kafka\/service\/Kafka%20World$/)
    })

    test('a Kafka topic shows the topic and its messages, and a click on a message opens its page, Back returns', async ({ page }) => {
        const { search, tabs } = useSearch(page)
        await page.goto('/dashboard/search?q=kafka&group=defined')
        await search.row('Topic mokapi.shop.products').click()
        await expect(search.title).toHaveText('mokapi.shop.products')
        await expect(search.right.getByRole('tab', { name: /^Messages/ })).toBeVisible()
        const messages = search.right.locator('tbody tr')
        await expect(messages).toHaveCount(8)
        const searchUrl = page.url()

        await messages.first().locator('a.log-entry').click()

        await expect(page.locator('.dashboard-panel-slot .log-detail-panel')).toHaveCount(0)
        await expect(page).toHaveURL(/\/dashboard\/kafka\/messages\//)
        await expect(tabs).toHaveCount(1)

        await page.goBack()

        await expect(page).toHaveURL(searchUrl)
        await expect(search.selectedRow).toHaveCount(1)
        await expect(search.title).toHaveText('mokapi.shop.products')
    })

    test('a sub tab of a topic is written into the address and goes with that result', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=kafka&group=defined')
        await search.row('Topic mokapi.shop.products').click()

        await search.right.getByRole('tab', { name: 'Partitions' }).click()

        await expect(page).toHaveURL(/q=kafka&group=defined&selected=[^#]+#tab-partitions$/)
        await search.row('Topic mokapi.shop.avro').click()
        await expect(page).not.toHaveURL(/#/)
        await expect(search.right.getByRole('tab', { name: /^Messages/ })).toHaveAttribute('aria-selected', 'true')
    })
})

test.describe('Dashboard search: the keys', () => {
    test('Previous, Next and the arrow keys go to the neighbour of the selected result', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')
        await search.rows.first().click()
        await expect(search.selectedRow).toHaveCount(1)
        await expect(search.previous).toHaveAttribute('aria-disabled', 'true')

        await search.next.click()
        await expect(search.rows.nth(1)).toHaveAttribute('aria-current', 'true')
        await expect(search.previous).not.toHaveAttribute('aria-disabled', 'true')

        await page.keyboard.press('ArrowDown')
        await expect(search.rows.nth(2)).toHaveAttribute('aria-current', 'true')
        await page.keyboard.press('ArrowUp')
        await expect(search.rows.nth(1)).toHaveAttribute('aria-current', 'true')

        await search.previous.click()
        await expect(search.rows.first()).toHaveAttribute('aria-current', 'true')
    })

    test('Next goes over the groups and is disabled at the last result', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=quarterly')
        await search.rows.first().click()

        await expect(search.next).toHaveAttribute('aria-disabled', 'true')
        await expect(search.previous).toHaveAttribute('aria-disabled', 'true')

        await page.goto('/dashboard/search?q=pet')
        await search.group('Recorded').locator('a.search-item').last().click()
        await search.next.click()
        await expect(search.group('Defined').locator('a.search-item').first()).toHaveAttribute('aria-current', 'true')
    })

    test('the arrow keys move the focus along the list, which the focus follows while one is selected', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')
        await expect(search.rows.first()).toBeVisible()
        await search.input.focus()

        await page.keyboard.press('ArrowDown')
        await expect(search.rows.first()).toBeFocused()
        await page.keyboard.press('ArrowDown')
        await expect(search.rows.nth(1)).toBeFocused()
        await expect(search.selectedRow).toHaveCount(0)
        await page.keyboard.press('ArrowUp')
        await page.keyboard.press('ArrowUp')
        await expect(search.input).toBeFocused()

        await page.keyboard.press('ArrowDown')
        await page.keyboard.press('Enter')
        await expect(search.rows.first()).toHaveAttribute('aria-current', 'true')
        await page.keyboard.press('ArrowDown')
        await expect(search.rows.nth(1)).toHaveAttribute('aria-current', 'true')
        await expect(search.rows.nth(1)).toBeFocused()
    })

    test('Escape in the list closes the selected result', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')
        await search.rows.nth(1).click()
        await expect(search.selectedRow).toHaveCount(1)

        await page.keyboard.press('Escape')

        await expect(page).not.toHaveURL(/selected=/)
        await expect(search.selectedRow).toHaveCount(0)
        await expect(search.right.getByRole('heading', { name: 'Select a result' })).toBeVisible()
    })

    test('the arrow keys of the input lead into the list and do not select', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')
        await search.rows.nth(1).click()
        await search.input.focus()

        await search.input.press('ArrowDown')

        // the selected result is where the list is entered
        await expect(search.rows.nth(1)).toBeFocused()
        await expect(search.rows.nth(1)).toHaveAttribute('aria-current', 'true')
        await expect(search.selectedRow).toHaveCount(1)
    })
})

test.describe('Dashboard search: Open as tab', () => {
    test('opens the page of the result in a new dashboard tab, and the Search tab stays as it was', async ({ page }) => {
        const { search, tabs, tab } = useSearch(page)
        const urls = searchRequests(page)
        await page.goto('/dashboard/search?q=api&group=recorded')
        await expect(search.rows).toHaveCount(20)
        await search.left.getByRole('button', { name: 'Load more' }).click()
        await expect(search.rows).toHaveCount(40)
        await search.scroller.evaluate(el => { el.scrollTop = 900 })
        const scrolled = await search.scrollTop()
        expect(scrolled).toBeGreaterThan(500)
        await search.rows.nth(Math.floor(scrolled / 46) + 3).click()
        await expect(search.selectedRow).toHaveCount(1)
        const selected = page.url()
        const asked = urls.length

        await search.openAsTab.click()

        await expect(tabs).toHaveCount(2)
        await expect(page).not.toHaveURL(/\/dashboard\/search/)
        await tab('Search').click()

        await expect(page).toHaveURL(selected)
        await expect(search.input).toHaveValue('api')
        await expect(search.chip('Recorded')).toHaveAttribute('aria-pressed', 'true')
        await expect(search.selectedRow).toHaveCount(1)
        await expect(search.rows).toHaveCount(40)
        expect(await search.scrollTop()).toBe(scrolled)
        // the results are those of the tab, nothing was asked again
        expect(urls.length).toBe(asked)
    })

    test('opens a new tab also if the page is open already', async ({ page }) => {
        const { search, tabs } = useSearch(page)
        await page.goto('/dashboard/search?q=kafka&group=defined')
        await search.row('Kafka World').click()

        await search.openAsTab.click()
        await expect(tabs).toHaveCount(2)
        await expect(page).toHaveURL(/\/dashboard\/kafka\/service\/Kafka%20World$/)
        await page.goBack()
        await expect(search.input).toHaveValue('kafka')
        await expect(search.selectedRow).toHaveCount(1)
        await search.openAsTab.click()

        await expect(tabs).toHaveCount(3)
    })

    test('a Ctrl click on a result opens its search in a new tab, the first one stays', async ({ page }) => {
        const { search, tabs } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')
        await expect(search.rows.first()).toBeVisible()

        await search.rows.nth(2).click({ modifiers: ['ControlOrMeta'] })

        await expect(tabs).toHaveCount(2)
        await expect(page).toHaveURL(/\/dashboard\/search\?q=pet&selected=/)
        await expect(search.selectedRow).toHaveCount(1)
    })
})

test.describe('Dashboard search: links inside of the views', () => {
    test('a request in the log of a path opens its page, and Back returns to the same result', async ({ page }) => {
        const { search, tabs } = useSearch(page)
        await page.goto('/dashboard/search?q=books&group=defined')
        await search.row(/^\/books$/, 'GET').click()
        const log = new HttpRequestLogModel(page, 'Requests for GET')
        await expect(log.rows).toHaveCount(6)
        const searchUrl = page.url()

        await log.cell(log.rows.first(), 'Time').click()

        await expect(page).toHaveURL(/\/dashboard\/http\/requests\/dd0000/)
        await expect(tabs).toHaveCount(1)

        await page.goBack()

        await expect(page).toHaveURL(searchUrl)
        await expect(search.input).toHaveValue('books')
        await expect(search.selectedRow.locator('.badge')).toHaveText('GET')
        await expect(search.right.getByTestId('http-path')).toBeVisible()
    })

    test('a click in the log of a path opens no panel, no third column and no selection of its own', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=books&group=defined')
        await search.row(/^\/books$/, 'GET').click()
        const log = new HttpRequestLogModel(page, 'Requests for GET')
        await expect(log.rows).toHaveCount(6)

        await expect(page.locator('.dashboard-panel-slot')).toBeEmpty()
        await page.keyboard.press('ArrowDown')

        // the arrow keys belong to the search: the next result is selected, not a request of the log
        await expect(search.rows.nth(3)).toHaveAttribute('aria-current', 'true')
        await expect(log.selectedRow).toHaveCount(0)
        expect(page.url()).not.toContain('request=')
        await expect(page.locator('.dashboard-panel-slot')).toBeEmpty()
    })

    test('a line of a file is written into the address, the text and the selection stay', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=books&group=files')
        await search.row('books.json').click()
        const address = page.url()
        await expect(search.right.locator('.ace_gutter-cell').first()).toBeVisible()

        await search.right.locator('.ace_gutter-cell').first().click()

        await expect(page).toHaveURL(`${address}#L1`)
        await expect(search.input).toHaveValue('books')
        await expect(search.selectedRow).toHaveCount(1)
    })

    test('a hash of the view on the right goes with that result, the next one starts without it', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=books&group=files')
        await search.row('books.json').click()
        await search.right.locator('.ace_gutter-cell').first().click()
        await expect(page).toHaveURL(/#L1$/)

        await search.input.fill('chat')
        await search.input.press('Enter')

        await expect(page).not.toHaveURL(/#/)
    })
})

test.describe('Dashboard search: a selected event that is no longer kept', () => {
    test('says HTTP request not found with the note on the event store and has no Open as tab', async ({ page }) => {
        const { search } = useSearch(page)
        const request = (await recorded(page, 'findByStatus')).find(r => r.failure)
        await page.route(`**/api/events/${request!.id}`, route => route.fulfill({ status: 404, json: { message: 'not found' } }))

        await page.goto(`/dashboard/search?q=zzz&selected=${encodeURIComponent(`event:http:${request!.id}`)}`)

        await expect(search.right.getByRole('heading', { name: 'HTTP request not found' })).toBeVisible()
        await expect(search.right.getByText('Mokapi keeps only the latest events and loses them when it restarts.')).toBeVisible()
        await expect(search.right.getByRole('link', { name: 'Event store size' })).toBeVisible()
        await expect(search.openAsTab).toHaveCount(0)
        await expect(search.previous).toBeVisible()
    })

    test('a listed result whose event is gone says so in its panel and has no Open as tab', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet&group=recorded')
        const request = search.rows.filter({ has: page.locator('.badge', { hasText: 'GET' }) }).first()
        await expect(request).toBeVisible()
        await page.route(/\/api\/events\/(?!.*\?)[\w-]+$/, route => route.fulfill({ status: 404, json: { message: 'not found' } }))

        await request.click()

        await expect(search.right.getByRole('heading', { name: 'HTTP request not found' })).toBeVisible()
        await expect(search.openAsTab).toHaveCount(0)
    })

    test('says that the event could not be loaded and loads it again with Try again', async ({ page }) => {
        const { search } = useSearch(page)
        const request = (await recorded(page, 'findByStatus')).find(r => r.failure)
        let failing = true
        await page.route(`**/api/events/${request!.id}`, route => failing ? route.fulfill({ status: 500, json: { message: 'boom' } }) : route.continue())
        await page.goto(`/dashboard/search?q=zzz&selected=${encodeURIComponent(`event:http:${request!.id}`)}`)
        await expect(search.right.getByRole('heading', { name: 'HTTP request could not be loaded' })).toBeVisible()

        failing = false
        await search.right.getByRole('button', { name: 'Try again' }).click()

        await expect(search.right.getByRole('region', { name: 'Request details' })).toBeVisible()
        await expect(search.openAsTab).toBeVisible()
    })
})

test.describe('Dashboard search: little room', () => {
    test('shows both sides from 760 px', async ({ page }) => {
        const { search } = useSearch(page)
        await page.setViewportSize(withRoom(760))
        await page.goto('/dashboard/search?q=pet')
        await search.rows.first().click()

        await expect(search.left).toBeVisible()
        await expect(search.right).toBeVisible()
        await expect(search.back).toHaveCount(0)
    })

    test('shows the list first below 760 px, the result in the full width after a click, with the button Results', async ({ page }) => {
        const { search } = useSearch(page)
        await page.setViewportSize(withRoom(759))
        await page.goto('/dashboard/search?q=pet')
        await expect(search.rows.first()).toBeVisible()
        await expect(search.right).toHaveCount(0)

        await search.rows.first().click()

        await expect(search.right).toBeVisible()
        await expect(search.left).toBeHidden()
        await expect(search.back).toBeVisible()
        await expect(search.next).toBeVisible()

        await search.back.click()

        await expect(search.left).toBeVisible()
        await expect(search.right).toHaveCount(0)
        await expect(page).not.toHaveURL(/selected=/)
    })

    test('the list is where it was when the result is closed, with the result in view and the focus on it', async ({ page }) => {
        const { search } = useSearch(page)
        await page.setViewportSize(withRoom(700))
        await page.goto('/dashboard/search?q=api&group=recorded')
        await expect(search.rows).toHaveCount(20)
        await search.scroller.evaluate(el => { el.scrollTop = 300 })
        const scrolled = await search.scrollTop()
        const row = search.rows.nth(Math.floor(scrolled / 46) + 2)
        const title = await row.locator('.search-item-title').innerText()
        await row.click()
        await expect(search.left).toBeHidden()

        await search.back.click()

        await expect(search.left).toBeVisible()
        expect(await search.scrollTop()).toBe(scrolled)
        await expect(search.selectedRow).toHaveCount(0)
        await expect(page.locator(':focus')).toContainText(title)
    })

    test('has no horizontal scrolling at 390 px', async ({ page }) => {
        const { search } = useSearch(page)
        await page.setViewportSize({ width: 390, height: 800 })
        await page.goto('/dashboard/search?q=findByStatus')
        await expect(search.rows.first()).toBeVisible()
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)

        await search.rows.first().click()
        await expect(search.right).toBeVisible()
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
    })
})

test.describe('Dashboard search: the color of a status', () => {
    // 4xx is amber, 5xx red, everything else keeps the muted text color. The mock has no such failure, so the answer is changed.
    const themes = [
        { theme: 'dark', warning: 'rgb(245, 165, 36)', error: 'rgb(255, 122, 140)' },
        { theme: 'light', warning: 'rgb(122, 74, 0)', error: 'rgb(179, 18, 46)' },
    ]

    for (const { theme, warning, error } of themes) {
        for (const [status, color] of [['404 Not Found', warning], ['500 Internal Server Error', error]]) {
            test(`a failed request with ${status} is colored in the ${theme} theme`, async ({ page }) => {
                const { search } = useSearch(page)
                await page.addInitScript(value => localStorage.setItem('theme', value), theme)
                const answer = await (await page.request.get('/api/search/query?q=findByStatus&group=recorded&limit=100')).json()
                answer.results.find((r: { event: { failure?: unknown } }) => r.event.failure).event.failure.status = status
                await page.route('**/api/search/query?*', route =>
                    new URL(route.request().url()).searchParams.get('group') === 'recorded' ? route.fulfill({ json: answer }) : route.fallback())

                await page.goto('/dashboard/search?q=findByStatus')

                const failed = search.rows.filter({ has: page.locator('.search-item-reason') })
                await expect(failed).toHaveCount(1)
                await expect(failed.locator('.search-item-status')).toHaveCSS('color', color!)
                await expect(failed.locator('.search-item-reason')).toHaveCSS('color', color!)
            })
        }

        test(`a status without a failure has the muted text color in the ${theme} theme`, async ({ page }) => {
            const { search } = useSearch(page)
            await page.addInitScript(value => localStorage.setItem('theme', value), theme)
            await page.goto('/dashboard/search?q=findByStatus&group=recorded')

            const ok = search.rows.filter({ has: page.locator('.search-item-status') }).filter({ hasNot: page.locator('.search-item-reason') }).first()
            const muted = await page.evaluate(() => {
                const probe = document.body.appendChild(document.createElement('span'))
                probe.style.color = 'var(--layout-text-muted)'
                const color = getComputedStyle(probe).color
                probe.remove()
                return color
            })
            await expect(ok.locator('.search-item-status')).toHaveCSS('color', muted)
        })
    }
})

test.describe('Dashboard search: themes', () => {
    for (const theme of ['dark', 'light']) {
        test(`the selected result is marked and the matched text stands out in the ${theme} theme`, async ({ page }) => {
            const { search } = useSearch(page)
            await page.addInitScript(value => localStorage.setItem('theme', value), theme)
            await page.goto('/dashboard/search?q=quarterly')
            await search.rows.first().click()

            const row = search.selectedRow
            await expect(row).toHaveCount(1)
            const background = await row.evaluate(el => getComputedStyle(el).backgroundColor)
            const plain = await search.left.locator('.search-field input').evaluate(el => getComputedStyle(el).backgroundColor)
            expect(background).not.toBe('rgba(0, 0, 0, 0)')
            expect(background).not.toBe(plain)
            await expect(row.locator('mark')).toHaveCSS('font-weight', '700')
        })
    }
})

// New recorded events are announced above the list (spec dashboard-search-new-results). The mock is shared by parallel tests and
// stays static: the answers of this page get the events that "arrive", as serveArrivingRequest in http/log-detail.spec.ts does.
test.describe('Dashboard search: new results', () => {
    const heartbeatInterval = 5000

    // Recorded answers (first page) get the arrived events in front, newest first, as the real API lists them, cut at `limit`.
    // The total and the facet count of Recorded rise with them.
    async function serveArrivingEvents(page: Page) {
        const arrived: unknown[] = []
        await page.route('**/api/search/query?*', async route => {
            const response = await route.fetch()
            const url = new URL(route.request().url())
            if (arrived.length === 0 || url.searchParams.get('group') !== 'recorded' || url.searchParams.has('index')) {
                return route.fulfill({ response })
            }
            const body = await response.json()
            const results = [...arrived, ...body.results ?? []].slice(0, Number(url.searchParams.get('limit')))
            const facets = body.facets && { ...body.facets, group: body.facets.group.map((f: { value: string, count: number }) => f.value === 'recorded' ? { ...f, count: f.count + arrived.length } : f) }
            return route.fulfill({ response, json: { ...body, results, facets, total: body.total + arrived.length } })
        })
        const template = (await (await page.request.get('/api/search/query?q=pet&group=recorded&limit=1')).json()).results[0]
        return {
            // an event later than every other one, for `count` more
            arrive: (count = 1) => {
                for (let i = 0; i < count; i++) {
                    const id = `arrived-${arrived.length}`
                    const time = `2030-01-01T10:00:${String(arrived.length).padStart(2, '0')}.000000+01:00`
                    arrived.unshift({ ...template, params: { ...template.params, id }, time, event: { ...template.event, id, time } })
                }
            },
            // the id of the newest one
            newest: () => (arrived[0] as { params: { id: string } }).params.id,
        }
    }

    const checks = (page: Page) => {
        const urls: string[] = []
        // a check asks for the shown events and 21 more, a search for 6 or 20
        page.on('request', request => {
            const url = new URL(request.url())
            if (url.pathname === '/api/search/query' && Number(url.searchParams.get('limit')) > 20) {
                urls.push(request.url())
            }
        })
        return urls
    }

    async function openWithRefresh(page: Page, path: string) {
        await page.clock.install()
        await page.goto(path)
        await expect(useSearch(page).search.rows.first()).toBeVisible()
        await pauseClock(page)
    }

    test('announces a new event, keeps the list, and Show loads it at the top', async ({ page }) => {
        const { search } = useSearch(page)
        const events = await serveArrivingEvents(page)
        await openWithRefresh(page, '/dashboard/search?q=pet&refresh=1')
        await expect(search.group('Recorded').getByRole('link')).toHaveCount(5)
        await expect(search.notice).toHaveText('')
        await expect(search.show).toHaveCount(0)

        events.arrive(2)
        await page.clock.runFor(1000)

        await expect(search.notice).toHaveText('2 new results')
        await expect(search.show).toBeVisible()
        await expect(search.group('Recorded').getByRole('link')).toHaveCount(5)
        await expect(search.chip('Recorded')).toHaveText('Recorded 5')

        await clickOnPausedClock(search.show)

        // All lists 6 of the 7 recorded results
        await expect(search.group('Recorded').getByRole('button', { name: /Show all 7/ })).toBeVisible()
        await expect(search.group('Recorded').locator('a.search-item')).toHaveCount(6)
        await expect(search.group('Recorded').locator('a.search-item').first()).toHaveAttribute('href', new RegExp(events.newest()))
        await expect(search.chip('Recorded')).toHaveText('Recorded 7')
        await expect(search.notice).toHaveText('')
        await expect(search.show).toHaveCount(0)
        await expect(search.rows.first()).toBeFocused()
    })

    test('says 1 new result for one event', async ({ page }) => {
        const { search } = useSearch(page)
        const events = await serveArrivingEvents(page)
        await openWithRefresh(page, '/dashboard/search?q=pet&refresh=1')

        events.arrive()
        await page.clock.runFor(1000)

        await expect(search.notice).toHaveText('1 new result')
    })

    test('says 20+ new results for more than 20', async ({ page }) => {
        const { search } = useSearch(page)
        const events = await serveArrivingEvents(page)
        await openWithRefresh(page, '/dashboard/search?q=pet&refresh=1')

        events.arrive(25)
        await page.clock.runFor(1000)

        await expect(search.notice).toHaveText('20+ new results')
    })

    test('Search again loads new events without auto refresh and keeps the selected result', async ({ page }) => {
        const { search } = useSearch(page)
        const events = await serveArrivingEvents(page)
        await page.goto('/dashboard/search?q=pet')
        await search.rows.nth(2).click()
        await expect(search.selectedRow).toHaveCount(1)
        const selected = await page.evaluate(() => new URL(location.href).searchParams.get('selected'))
        const urls = checks(page)
        events.arrive()

        await search.searchAgain.click()

        await expect(search.group('Recorded').getByRole('link').first()).toHaveAttribute('href', new RegExp(events.newest()))
        await expect(search.selectedRow).toHaveCount(1)
        expect(await page.evaluate(() => new URL(location.href).searchParams.get('selected'))).toBe(selected)
        await expect(search.searchAgain).toBeFocused()
        expect(urls).toEqual([])
    })

    test('keeps ?refresh with a new text and a chip, and goes on checking', async ({ page }) => {
        const { search } = useSearch(page)
        const events = await serveArrivingEvents(page)
        await openWithRefresh(page, '/dashboard/search?q=pet&refresh=1')

        await search.input.fill('findByStatus')
        await search.input.press('Enter')
        await expect(page).toHaveURL(/q=findByStatus/)
        await expect(page).toHaveURL(/refresh=1/)
        await search.chip('Recorded').click()
        await expect(page).toHaveURL(/group=recorded/)
        await expect(page).toHaveURL(/refresh=1/)
        // the last results stay, dimmed, while a search runs, and a check waits for it
        await expect(page.locator('.search-list.is-dimmed')).toHaveCount(0)
        await expect(search.rows).toHaveCount(3)

        events.arrive()
        await page.clock.runFor(1000)

        await expect(search.notice).toHaveText('1 new result')
    })

    test('has no notice and asks nothing without auto refresh', async ({ page }) => {
        const { search } = useSearch(page)
        const events = await serveArrivingEvents(page)
        const urls = checks(page)
        await page.clock.install()
        await page.goto('/dashboard/search?q=pet')
        await expect(search.rows.first()).toBeVisible()
        await pauseClock(page)

        events.arrive()
        await page.clock.runFor(10_000)

        await expect(search.notice).toHaveText('')
        expect(urls).toEqual([])
    })

    test('the notice stays in view in a scrolled list, and the list does not change', async ({ page }) => {
        const { search } = useSearch(page)
        const events = await serveArrivingEvents(page)
        await page.setViewportSize({ width: 1400, height: 600 })
        await openWithRefresh(page, '/dashboard/search?q=chat&group=recorded&refresh=1')
        await expect(search.rows).toHaveCount(19)
        await search.scroller.evaluate(el => { el.scrollTop = 400 })
        const scrolled = await search.scrollTop()
        expect(scrolled).toBeGreaterThan(0)
        const titles = await search.rows.locator('.search-item-title').allInnerTexts()

        events.arrive()
        await page.clock.runFor(1000)

        await expect(search.notice).toHaveText('1 new result')
        await expect(search.show).toBeInViewport()
        await expect(search.rows).toHaveCount(19)
        expect(await search.rows.locator('.search-item-title').allInnerTexts()).toEqual(titles)
        expect(await search.scrollTop()).toBe(scrolled)
    })

    test('a tab that is shown again checks at once', async ({ page }) => {
        const { search, activityBar, tab } = useSearch(page)
        const events = await serveArrivingEvents(page)
        await openWithRefresh(page, '/dashboard/search?q=pet&refresh=60')
        await activityBar.getByRole('link', { name: 'Configs' }).click(newTab)
        await expect(search.left).toHaveCount(0)
        events.arrive()
        const urls = checks(page)

        await tab('Search').click()

        await expect(search.notice).toHaveText('1 new result')
        expect(urls).toHaveLength(1)
    })

    test('checks once after a reconnect', async ({ page, dashboard }) => {
        const { search } = useSearch(page)
        const events = await serveArrivingEvents(page)
        await openWithRefresh(page, '/dashboard/search?q=pet&refresh=60')
        await page.route('**/api/info', route => route.abort('connectionrefused'))
        await page.clock.runFor(heartbeatInterval)
        await expect(dashboard.connectionLostBanner).toBeVisible()
        events.arrive()
        const urls = checks(page)

        await page.unroute('**/api/info')
        await page.clock.runFor(heartbeatInterval)

        await expect(search.notice).toHaveText('1 new result')
        expect(urls).toHaveLength(1)
    })

    test('a search while the connection is lost shows its results after the reconnect', async ({ page, dashboard }) => {
        const { search } = useSearch(page)
        await page.clock.install()
        await page.goto('/dashboard/search')
        await expect(search.input).toBeVisible()
        await pauseClock(page)
        await page.route('**/api/info', route => route.abort('connectionrefused'))
        await page.route('**/api/search/query?*', route => route.abort('connectionrefused'))
        await page.clock.runFor(heartbeatInterval)
        await expect(dashboard.connectionLostBanner).toBeVisible()

        await search.input.fill('pet')
        await search.input.press('Enter')
        await expect(search.rows).toHaveCount(0)

        await page.unroute('**/api/info')
        await page.unroute('**/api/search/query?*')
        await page.clock.runFor(heartbeatInterval)

        await expect(dashboard.connectionLostBanner).toHaveCount(0)
        await expect(search.rows.first()).toBeVisible()
        await expect(search.alert).toHaveCount(0)
    })

    test('below 760 px the notice is there after the button Results', async ({ page }) => {
        const { search } = useSearch(page)
        const events = await serveArrivingEvents(page)
        await page.setViewportSize(withRoom(700))
        await openWithRefresh(page, '/dashboard/search?q=pet&refresh=1')
        await clickOnPausedClock(search.rows.first())
        await expect(search.left).toBeHidden()

        events.arrive()
        await page.clock.runFor(1000)
        await clickOnPausedClock(search.back)

        await expect(search.left).toBeVisible()
        await expect(search.notice).toHaveText('1 new result')
        await expect(search.show).toBeVisible()
    })
})
