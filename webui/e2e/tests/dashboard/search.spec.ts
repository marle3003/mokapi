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
//   books          12 recorded, 11 defined, 1 file      petId          the path /pet/{petId} and its operations
// How the logic of the left side and the kinds of results on the right behave is tested in Vitest (SearchList.test.ts,
// SearchDetail.test.ts), here is the flow in a browser. The other texts of the mock (nothing, a failure, a log entry, a mailbox)
// are used there.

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

    test('/ opens a Search tab with the focus in the input, a second / does not open another one', async ({ page }) => {
        const { search, sidebar, tabs, activeTab } = useSearch(page)
        await page.goto('/dashboard')
        await expect(sidebar).toBeVisible()

        await test.step('/ opens a Search tab', async () => {
            await page.keyboard.press('/')

            await expect(page).toHaveURL(/\/dashboard\/search$/)
            await expect(tabs).toHaveText(['Overview', 'Search'])
            await expect(activeTab).toHaveText('Search')
            await expect(search.input).toBeFocused()
            await expect(search.input).toHaveValue('')
            await expect(sidebar).toBeVisible()
        })

        await test.step('a second / focuses the input and opens no other tab', async () => {
            await search.tipsToggle.focus()
            await expect(search.input).not.toBeFocused()
            await page.keyboard.press('/')

            await expect(search.input).toBeFocused()
            await expect(tabs).toHaveCount(2)
        })

        await test.step('in the input / is typed, it is not taken as shortcut', async () => {
            await search.input.press('/')

            await expect(search.input).toHaveValue('/')
            await expect(tabs).toHaveCount(2)
        })
    })
})

test.describe('Dashboard search: states', () => {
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
    test('Show all selects the chip of the group, which lists its results in one list', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=chat')

        await search.group('Recorded').getByRole('button', { name: 'Show all 19' }).click()

        await expect(page).toHaveURL(/q=chat&group=recorded$/)
        await expect(search.chip('Recorded')).toHaveAttribute('aria-pressed', 'true')
        await expect(search.rows).toHaveCount(19)
        await expect(search.left.getByRole('heading', { level: 3 })).toHaveCount(0)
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

    test('the method buttons of a path switch the method inside of the search and change the selection', async ({ page }) => {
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

        await test.step('a path shows what the path view shows, with the method selected', async () => {
            await search.row('/pet/{petId}', 'GET').click()

            const beside = search.right.getByTestId('http-path')
            await expect(beside.getByTestId('http-operation')).toBeVisible()
            expect(await parts(beside)).toEqual(inView)
            await expect(beside.getByRole('button', { name: 'GET' })).toHaveAttribute('aria-pressed', 'true')
            await expect(search.openAsTab).toHaveAttribute('href', /\/dashboard\/http\/services\/Swagger%20Petstore\/paths\/pet\/%7BpetId%7D\/get$/)
        })

        await test.step('the method buttons switch the method and change the selection', async () => {
            const before = page.url()

            await search.right.getByTestId('http-path').getByRole('button', { name: /^DELETE/ }).click()

            await expect(page).toHaveURL(/\/dashboard\/search\?q=petId&group=defined&selected=http:Swagger%2520Petstore:DELETE/)
            expect(page.url()).not.toBe(before)
            await expect(search.selectedRow).toHaveCount(1)
            await expect(search.selectedRow.locator('.badge')).toHaveText('DELETE')
            await expect(search.right.getByTestId('http-path').getByRole('button', { name: /^DELETE/ })).toHaveAttribute('aria-pressed', 'true')
        })
    })
})

test.describe('Dashboard search: the keys', () => {
    test('the arrow keys move the focus along the list, which the focus follows while one is selected', async ({ page }) => {
        const { search } = useSearch(page)
        await page.goto('/dashboard/search?q=pet')
        await expect(search.rows.first()).toBeVisible()
        await search.input.focus()

        await test.step('the arrow keys move the focus along the list and select nothing', async () => {
            await page.keyboard.press('ArrowDown')
            await expect(search.rows.first()).toBeFocused()
            await page.keyboard.press('ArrowDown')
            await expect(search.rows.nth(1)).toBeFocused()
            await expect(search.selectedRow).toHaveCount(0)
            await page.keyboard.press('ArrowUp')
            await page.keyboard.press('ArrowUp')
            await expect(search.input).toBeFocused()
        })

        await test.step('Enter selects a result, and the focus follows the arrow keys', async () => {
            await page.keyboard.press('ArrowDown')
            await page.keyboard.press('Enter')
            await expect(search.rows.first()).toHaveAttribute('aria-current', 'true')
            await page.keyboard.press('ArrowDown')
            await expect(search.rows.nth(1)).toHaveAttribute('aria-current', 'true')
            await expect(search.rows.nth(1)).toBeFocused()
        })

        await test.step('Escape closes the selected result', async () => {
            await page.keyboard.press('Escape')

            await expect(page).not.toHaveURL(/selected=/)
            await expect(search.selectedRow).toHaveCount(0)
            await expect(search.right.getByRole('heading', { name: 'Select a result' })).toBeVisible()
        })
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
})

test.describe('Dashboard search: little room', () => {
    test('the list is where it was when the result is closed, with the result in view and the focus on it', async ({ page }) => {
        const { search } = useSearch(page)
        await page.setViewportSize(withRoom(759))
        await page.goto('/dashboard/search?q=api&group=recorded')
        await expect(search.rows).toHaveCount(20)
        await expect(search.right).toHaveCount(0)
        await search.scroller.evaluate(el => { el.scrollTop = 300 })
        const scrolled = await search.scrollTop()
        const row = search.rows.nth(Math.floor(scrolled / 46) + 2)
        const title = await row.locator('.search-item-title').innerText()

        await test.step('a result is shown in the full width, with the button Results', async () => {
            await row.click()

            await expect(search.right).toBeVisible()
            await expect(search.left).toBeHidden()
            await expect(search.back).toBeVisible()
            await expect(search.next).toBeVisible()
        })

        await test.step('Results shows the list as it was, with the result in view and the focus on it', async () => {
            await search.back.click()

            await expect(search.left).toBeVisible()
            await expect(search.right).toHaveCount(0)
            await expect(page).not.toHaveURL(/selected=/)
            expect(await search.scrollTop()).toBe(scrolled)
            await expect(search.selectedRow).toHaveCount(0)
            await expect(page.locator(':focus')).toContainText(title)
        })
    })
})

test.describe('Dashboard search: the color of a status', () => {
    // 4xx is amber, 5xx red, everything else keeps the muted text color. The mock has no such failure, so the answer is changed:
    // the failed request gets a 404, a copy of it right behind gets a 500.
    const themes = [
        { theme: 'dark', warning: 'rgb(245, 165, 36)', error: 'rgb(255, 122, 140)' },
        { theme: 'light', warning: 'rgb(122, 74, 0)', error: 'rgb(179, 18, 46)' },
    ]

    for (const { theme, warning, error } of themes) {
        test(`the status of a request is colored by its failure in the ${theme} theme`, async ({ page }) => {
            const { search } = useSearch(page)
            await page.addInitScript(value => localStorage.setItem('theme', value), theme)
            const answer = await (await page.request.get('/api/search/query?q=findByStatus&group=recorded&limit=100')).json()
            type Result = { params: { id: string }, event: { id: string, failure?: { status: string } } }
            const index = answer.results.findIndex((r: Result) => r.event.failure)
            const failed: Result = answer.results[index]
            failed.event.failure!.status = '404 Not Found'
            const copy: Result = { ...failed, params: { ...failed.params, id: 'failed-500' }, event: { ...failed.event, id: 'failed-500', failure: { ...failed.event.failure, status: '500 Internal Server Error' } } }
            answer.results.splice(index + 1, 0, copy)
            await page.route('**/api/search/query?*', route =>
                new URL(route.request().url()).searchParams.get('group') === 'recorded' ? route.fulfill({ json: answer }) : route.fallback())

            await page.goto('/dashboard/search?q=findByStatus')

            const withFailure = search.rows.filter({ has: page.locator('.search-item-reason') })
            await expect(withFailure).toHaveCount(2)

            await test.step('a 404 is amber', async () => {
                await expect(withFailure.nth(0).locator('.search-item-status')).toHaveCSS('color', warning)
                await expect(withFailure.nth(0).locator('.search-item-reason')).toHaveCSS('color', warning)
            })

            await test.step('a 500 is red', async () => {
                await expect(withFailure.nth(1).locator('.search-item-status')).toHaveCSS('color', error)
                await expect(withFailure.nth(1).locator('.search-item-reason')).toHaveCSS('color', error)
            })

            await test.step('a status without a failure has the muted text color', async () => {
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
            await expect(row.locator('mark')).toHaveText('Quarterly')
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
})
