import type { Locator, Page, Route } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { EntryListModel, ServiceSidesModel } from '../models/entry-list'
import { HttpRequestLogModel } from '../models/http'
import { JobsPageModel } from '../models/job-overview'
import { layoutLocators } from '../models/layout'
import { MailLogModel } from '../models/mail'
import { ProtocolMetricsModel } from '../models/protocol-metrics'
import { TimelineModel } from '../models/timeline'
import { clickOnPausedClock, pauseClock } from '../helpers/clock'

const heartbeatInterval = 5000

// The clock stays paused after the page has loaded, so only runFor() lets the heartbeat tick.
test.beforeEach(async ({ page }) => {
    await page.clock.install()
})

async function openAndPauseClock(page: Page, path = '/dashboard') {
    await page.goto(path)
    await expect(page.getByRole('region', { name: 'Dashboard', exact: true })).toBeVisible()
    await pauseClock(page)
}

async function openHttpRequests(page: Page) {
    await openAndPauseClock(page, '/dashboard/http')
    await expect(requestRows(page)).toHaveCount(httpRequestCount)
}

// Rows and links that render after the clock was paused need clickOnPausedClock, see helpers/clock.ts
const selectFirstRequest = (page: Page) => {
    const log = new HttpRequestLogModel(page)
    return clickOnPausedClock(log.cell(log.rows.first(), 'Time'))
}
// 12 Books API, 8 Petstore and 4 streamed responses of the Chat API
const httpRequestCount = 24
const requestRows = (page: Page) => page.getByRole('table', { name: 'Recent Requests' }).locator('tbody tr')
const loadingSpinner = (page: Page) => page.locator('main').getByRole('status').filter({ hasText: 'Loading...' })
const recentRequestsSpinner = (page: Page) => page.getByRole('region', { name: 'Recent Requests' }).getByRole('status').filter({ hasText: 'Loading requests...' })
const connectionRefused = (route: Route) => route.abort('connectionrefused')
const notFound = (route: Route) => route.fulfill({ status: 404, json: { message: 'not found' } })

async function disconnect(page: Page) {
    await page.route('**/api/info', connectionRefused)
    await page.clock.runFor(heartbeatInterval)
}

async function reconnect(page: Page) {
    await page.unroute('**/api/info')
    await page.clock.runFor(heartbeatInterval)
}

async function boxOf(locator: Locator) {
    const box = await locator.boundingBox()
    expect(box).not.toBeNull()
    return box!
}
const bottomOf = (box: { y: number, height: number }) => box.y + box.height

// The banner sits directly below the site header, spans the window and nothing lies above its lower edge.
async function expectBannerOnTop(page: Page, banner: Locator, ...below: Locator[]) {
    await expect(banner).toBeVisible()
    const bannerBox = await boxOf(banner)
    const header = await boxOf(page.getByRole('banner').first())
    expect(bannerBox.y).toBeGreaterThanOrEqual(bottomOf(header) - 1)
    expect(bannerBox.x).toBe(0)
    expect(bannerBox.width).toBeGreaterThanOrEqual(page.viewportSize()!.width - 20)
    for (const element of below) {
        expect((await boxOf(element)).y).toBeGreaterThanOrEqual(bottomOf(bannerBox) - 1)
    }
}

const expectDimmed = (...elements: Locator[]) => Promise.all(elements.map(e => expect(e).toHaveCSS('opacity', '0.5')))
// opacity compounds: the product over the element and all its ancestors is what the user sees
const effectiveOpacity = (element: Locator) => element.evaluate(e => {
    let opacity = 1
    for (let node: Element | null = e; node; node = node.parentElement) {
        opacity *= Number(getComputedStyle(node).opacity)
    }
    return opacity
})
// retries: a fade-in of an ancestor (e.g. a Bootstrap tab pane) runs on real time, not on the paused clock
const expectEffectiveOpacity = (element: Locator, opacity: number) => expect.poll(() => effectiveOpacity(element)).toBe(opacity)
const expectNotDimmed = (...elements: Locator[]) => Promise.all(elements.map(e => expect(e).toHaveCSS('opacity', '1')))

test.describe('Connection lost', () => {

    test('the operations of a path stay visible and say nothing about a failed load while disconnected', async ({ page, dashboard }) => {
        await openAndPauseClock(page, '/dashboard/http/services/Swagger%20Petstore/paths/pet/%7BpetId%7D?refresh=1')
        const summary = page.getByTestId('http-operation').getByTestId('summary')
        await expect(summary).toHaveText('Returns a single pet')

        await page.route(/\/api\/services\/http\/Swagger%20Petstore\/operations\?/, connectionRefused)
        await page.clock.runFor(1000)

        await expect(dashboard.connectionLostBanner).toBeVisible()
        await expect(summary).toHaveText('Returns a single pet')
        await expect(page.getByRole('alert').filter({ hasText: 'could not be loaded' })).toHaveCount(0)
    })

    test('data stays visible while disconnected', async ({ page, dashboard }) => {
        await openAndPauseClock(page, '/dashboard/http?refresh=1')
        await expect(requestRows(page)).toHaveCount(httpRequestCount)

        await page.route('**/api/events?*', connectionRefused)
        await page.clock.runFor(1000)

        await expect(dashboard.connectionLostBanner).toBeVisible()
        await expect(requestRows(page)).toHaveCount(httpRequestCount)
    })

    test('banner shows one line with an icon in a live region, without a close button and without a toast', async ({ page, dashboard }) => {
        await openAndPauseClock(page)
        await expect(dashboard.connectionLostBanner).toHaveCount(0)

        await disconnect(page)

        const banner = dashboard.connectionLostBanner
        await expect(banner).toHaveText('Connection lost. Please restart your Mokapi. Retrying...')
        await expect(banner).toHaveAttribute('aria-live', 'polite')
        await expect(banner.locator('.bi-exclamation-triangle-fill')).toBeVisible()
        await expect(banner.getByRole('button')).toHaveCount(0)
        await expect(page.locator('.toast')).toHaveCount(0)
        const { height } = await boxOf(banner)
        expect(height).toBeLessThan(50)
    })

    test('server errors are no lost connection', async ({ page, dashboard }) => {
        await openAndPauseClock(page)

        await page.route('**/api/info', route => route.fulfill({ status: 503, json: { message: 'unavailable' } }))
        await page.clock.runFor(heartbeatInterval)

        await expect(dashboard.connectionLostBanner).toHaveCount(0)
        await expect(page.locator('main')).not.toHaveClass(/connection-lost/)
    })

    test('page shows the loading spinner on navigation while disconnected', async ({ page, dashboard }) => {
        await openHttpRequests(page)

        await page.route('**/api/events/*', connectionRefused)
        await selectFirstRequest(page)
        await clickOnPausedClock(new HttpRequestLogModel(page).panel.fullDetails)

        await expect(dashboard.connectionLostBanner).toBeVisible()
        await expect(loadingSpinner(page)).toBeVisible()
        await expect(page.getByText('HTTP request not found')).toHaveCount(0)
    })

    test('reconnect hides the banner and reloads the page data', async ({ page, dashboard }) => {
        const staleEvents = (route: Route) => route.fetch().then(async response => {
            const page = await response.json()
            return route.fulfill({ response, json: { ...page, items: page.items.slice(0, 1), total: 1 } })
        })
        await page.route('**/api/events?*', staleEvents)
        await openAndPauseClock(page, '/dashboard/http')
        await expect(requestRows(page)).toHaveCount(1)

        await disconnect(page)
        await expect(dashboard.connectionLostBanner).toBeVisible()

        await page.unroute('**/api/events?*', staleEvents)
        await reconnect(page)

        await expect(dashboard.connectionLostBanner).toHaveCount(0)
        await expect(requestRows(page)).toHaveCount(httpRequestCount)
    })

    test('event that no longer exists after reconnect shows not found', async ({ page, dashboard }) => {
        await openHttpRequests(page)
        await selectFirstRequest(page)
        await clickOnPausedClock(new HttpRequestLogModel(page).panel.fullDetails)
        await expect(page.getByRole('heading', { name: 'Request', exact: true })).toBeVisible()

        await disconnect(page)
        await expect(dashboard.connectionLostBanner).toBeVisible()

        await page.route('**/api/events/*', notFound)
        await reconnect(page)

        await expect(dashboard.connectionLostBanner).toHaveCount(0)
        await expect(page.getByText('HTTP request not found')).toBeVisible()
    })

    test('list page without data shows the loading spinner instead of an empty table', async ({ page, dashboard }) => {
        await page.route('**/api/events?*', connectionRefused)
        // the service list shows its own spinner while loading, hold it back to test that state every time
        await page.route(/\/api\/services\?type=http$/, () => { /* never answer */ })
        await openAndPauseClock(page, '/dashboard/http')

        await expect(dashboard.connectionLostBanner).toBeVisible()
        await expect(recentRequestsSpinner(page)).toBeVisible()
        await expect(requestRows(page)).toHaveCount(0)
    })
})

test.describe('Connection lost: activity bar, sidebar and tabs', () => {
    test('banner sits above activity bar, sidebar and tabs', async ({ page, dashboard }) => {
        const { activityBar, sidebar, tabBar } = layoutLocators(page)
        await openAndPauseClock(page)

        await disconnect(page)

        await expectBannerOnTop(page, dashboard.connectionLostBanner, activityBar, sidebar, tabBar)
    })

    test('banner shows with a closed sidebar', async ({ page, dashboard }) => {
        const { activityBar, sidebar, tabBar } = layoutLocators(page)
        await openAndPauseClock(page)
        await activityBar.getByRole('button', { name: 'Services' }).click()
        await expect(sidebar).toBeHidden()

        await disconnect(page)

        await expectBannerOnTop(page, dashboard.connectionLostBanner, activityBar, tabBar)
    })

    test('banner shows above the overlay sidebar in a narrow window', async ({ page, dashboard }) => {
        await page.setViewportSize({ width: 600, height: 800 })
        const { activityBar, sidebar } = layoutLocators(page)
        await openAndPauseClock(page)
        await activityBar.getByRole('button', { name: 'Services' }).click()
        await expect(sidebar).toBeVisible()

        await disconnect(page)

        await expectBannerOnTop(page, dashboard.connectionLostBanner, activityBar, sidebar)
        await expect(dashboard.connectionLostBanner).toHaveText('Connection lost. Please restart your Mokapi. Retrying...')
    })

    test('layout shrinks by the banner height: no page scrollbar and the activity bar stays in the window', async ({ page, dashboard }) => {
        const { activityBar } = layoutLocators(page)
        await openAndPauseClock(page)

        await disconnect(page)

        await expect(dashboard.connectionLostBanner).toBeVisible()
        const hasPageScrollbar = await page.evaluate(() => document.documentElement.scrollHeight > document.documentElement.clientHeight)
        expect(hasPageScrollbar).toBe(false)
        expect(bottomOf(await boxOf(activityBar))).toBeLessThanOrEqual(page.viewportSize()!.height)
    })

    test('sidebar and tabs still navigate', async ({ page, dashboard }) => {
        const { activityBar, sidebar, tabBar } = layoutLocators(page)
        await openAndPauseClock(page)
        await disconnect(page)

        await expectNotDimmed(activityBar, sidebar, tabBar)
        await clickOnPausedClock(sidebar.getByRole('link', { name: /Books API/ }))

        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Books%20API/)
        await expect(dashboard.connectionLostBanner).toBeVisible()
    })
})

test.describe('Connection lost: before the layout is rendered', () => {
    test('banner shows without a layout while the page is still loading', async ({ page, dashboard }) => {
        await page.route('**/api/info', connectionRefused)
        await page.goto('/dashboard')
        await page.clock.runFor(heartbeatInterval)

        await expect(dashboard.connectionLostBanner).toBeVisible()
        await expect(loadingSpinner(page)).toBeVisible()
        await expect(dashboard.tabBar).toHaveCount(0)
        await expect(dashboard.activityBar).toHaveCount(0)
    })

    test('error message of the page is not dimmed', async ({ page, dashboard }) => {
        await page.route('**/api/info', route => route.fulfill({ status: 500, json: { message: 'broken' } }))
        await page.goto('/dashboard')
        const message = page.locator('main .message-container .card-text')
        await expect(message).toBeVisible()

        await disconnect(page)

        await expect(dashboard.connectionLostBanner).toBeVisible()
        await expectNotDimmed(message)
    })
})

test.describe('Connection lost: stale data is dimmed', () => {
    test('tables and metric values are dimmed, headings and controls are not', async ({ page, dashboard }) => {
        await openHttpRequests(page)
        await expectNotDimmed(requestRows(page).first())

        await disconnect(page)

        await expectDimmed(page.getByRole('table', { name: 'Recent Requests' }))
        await expectNotDimmed(
            page.getByRole('heading', { name: 'Recent Requests' }),
            page.getByRole('button', { name: 'Add filter' }),
            page.getByRole('combobox').filter({ has: page.getByRole('option', { name: '10', exact: true }) }),
            dashboard.tabBar,
        )
    })

    test('metric values are dimmed, their titles are not', async ({ page }) => {
        const { count, second } = new ProtocolMetricsModel(page, 'http')
        await openAndPauseClock(page, '/dashboard/http')
        await disconnect(page)

        await expectDimmed(count.value, second.value)
        await expectNotDimmed(count.title, second.title)
    })

    // The data of a list may be stale (its names and numbers), what the user controls with it is not
    test('the entries of a list are dimmed, the tabs, the filter, the switch and the group titles are not', async ({ page }) => {
        await openAndPauseClock(page, '/dashboard/http/services/Swagger%20Petstore')
        const list = new EntryListModel(page)
        await clickOnPausedClock(page.getByRole('button', { name: 'By tag' }))
        await expect(list.links.first()).toBeVisible()

        await disconnect(page)

        await expectDimmed(...await list.links.all())
        await expectNotDimmed(
            list.filter,
            page.getByRole('group', { name: 'Group rows' }),
            page.getByRole('button', { name: 'Tags' }),
            page.getByRole('tab').first(),
            list.region.getByRole('heading', { level: 3 }).first(),
        )
    })

    test('the overview of a service is dimmed, its title and its labels are not', async ({ page }) => {
        await openAndPauseClock(page, '/dashboard/http/services/Swagger%20Petstore')
        const overview = new ServiceSidesModel(page, 'Swagger Petstore').right
        const failures = overview.getByRole('list', { name: 'Failed last' })
        await expect(failures.getByRole('listitem').first()).toBeVisible()

        await disconnect(page)

        await expectDimmed(overview.getByLabel('Description'), overview.getByTestId('service-version'), failures)
        await expectNotDimmed(overview.getByRole('heading', { name: 'Failed last' }), overview.getByText('Version', { exact: true }))
    })

    test('the breadcrumb is not dimmed', async ({ page }) => {
        await openAndPauseClock(page, '/dashboard/http/requests/a5348a42-b69d-409f-8698-044d2ba845a3')
        await disconnect(page)

        await expectNotDimmed(page.getByRole('navigation', { name: 'Breadcrumb' }))
    })

    test('the files and the facts of the Configs view are dimmed, the title, the filter and the labels are not', async ({ page }) => {
        await openAndPauseClock(page, '/dashboard/config/b6fea8ac-56c7-4e73-a9c0-6887640bdca8')
        const detail = page.getByRole('region', { name: 'Config', exact: true })
        const provider = detail.locator('dd').first()
        await expect(provider).toBeVisible()

        await disconnect(page)

        await expectDimmed(provider, page.getByRole('treeitem').first())
        await expectNotDimmed(detail.getByText('Provider', { exact: true }), detail.getByRole('heading', { level: 2 }), page.getByRole('searchbox', { name: 'Filter configs' }))
    })

    test('the name and the values in the header of a detail view are dimmed, their labels and the badge are not', async ({ page }) => {
        await openAndPauseClock(page, '/dashboard/kafka/service/Kafka%20World/groups/foo')
        const info = page.getByRole('region', { name: 'Info' })
        const state = info.getByLabel('State')
        await expect(state).toHaveText('Stable')

        await disconnect(page)

        await expectDimmed(state, info.getByLabel('Group Name'))
        await expectNotDimmed(info.getByText('State', { exact: true }), info.getByLabel('Type of API'))
    })

    test('values in a tab of a service are dimmed, their labels are not', async ({ page }) => {
        await openAndPauseClock(page, '/dashboard/mail/service/Mail%20Testserver#tab-settings')
        const label = page.getByText('Max Recipients', { exact: true })
        const value = page.getByLabel('Max Recipients')
        await expect(value).toBeVisible()

        await disconnect(page)

        await expectNotDimmed(label)
        await expectDimmed(value)
    })

    test('a source view after a label is dimmed once and keeps its controls', async ({ page }) => {
        await openAndPauseClock(page, '/dashboard/http/services/Swagger%20Petstore/paths/pet/findByStatus/get')
        await page.getByRole('row', { name: /^Expires-After / }).click()
        const dialog = page.getByRole('dialog')
        const source = dialog.getByRole('region', { name: 'Source' })
        await expect(dialog.locator('.label', { hasText: 'Schema' })).toBeVisible()
        await expect(source.getByRole('region', { name: 'Content' })).not.toHaveText('')

        await disconnect(page)

        // the paused clock holds the modal fade-in back until the heartbeat tick above;
        // the Headers tab pane around the dialog may still be fading in
        await expect(dialog).toHaveCSS('opacity', '1')
        await expect(source.locator('.source')).toHaveCSS('opacity', '0.5')
        await expectEffectiveOpacity(source.locator('.source'), 0.5)
        await expectEffectiveOpacity(source.getByRole('button', { name: 'Copy raw content' }), 1)
        await expectEffectiveOpacity(source.getByRole('button', { name: 'Download raw content' }), 1)
    })

    test('mail body is dimmed, the theme switch is not', async ({ page }) => {
        await openAndPauseClock(page, '/dashboard/mail/mail/mails/20230223-084925.763-4196@mokapi.io')
        const body = page.getByRole('region', { name: 'Mail Body' })
        await expect(body.getByRole('heading', { name: 'Hello' })).toBeVisible()

        await disconnect(page)

        await expectDimmed(body.locator('.col'))
        await expectNotDimmed(body.locator('.tools'))
    })

    test('the mail in the detail panel of the log stays readable', async ({ page }) => {
        // wide enough for the log beside the panel, below that the panel covers the log
        await page.setViewportSize({ width: 1920, height: 900 })
        await openAndPauseClock(page, '/dashboard/mail/service/Mail%20Testserver#tab-mails')
        const log = new MailLogModel(page)
        const table = log.table
        await clickOnPausedClock(log.time(log.rows.first()))
        const body = page.getByRole('region', { name: 'Mail details' }).getByRole('region', { name: 'Mail Body' })
        await expect(body.getByRole('heading', { name: 'Hello' })).toBeVisible()

        await disconnect(page)

        await expectDimmed(table)
        await expectEffectiveOpacity(body.locator('.col'), 1)
    })

    // the request is one recorded event that doesn't change, so the panel stays readable also in the right side of a service
    test('the log on the left of a service is dimmed, the request on the right and the controls are not', async ({ page }) => {
        await openAndPauseClock(page, '/dashboard/http/services/Books%20API?request=dd000008-0000-4000-8000-000000000008&refresh=1#tab-requests')
        const log = new HttpRequestLogModel(page)
        await expect(log.rows).toHaveCount(12)
        await expect(log.panel.tab('Response')).toBeVisible()
        await clickOnPausedClock(log.panel.tab('Headers'))
        const headers = log.panel.content.getByRole('table').first()
        await expect(headers).toBeVisible()
        await expectNotDimmed(log.table)

        await disconnect(page)

        await expectDimmed(log.table)
        await expectNotDimmed(log.addFilter, log.pause, log.panel.tab('Headers'), headers, log.panel.element.locator('dd').first())
        await expectEffectiveOpacity(log.panel.content, 1)
        await expect(log.rows).toHaveCount(12)
    })

    test('a dimmed row still opens its detail', async ({ page }) => {
        await openHttpRequests(page)
        await disconnect(page)

        await selectFirstRequest(page)

        await expect(new HttpRequestLogModel(page).panel.element).toBeVisible()
    })

    test('reconnect removes the banner and the dimming', async ({ page, dashboard }) => {
        await openHttpRequests(page)
        const table = page.getByRole('table', { name: 'Recent Requests' })
        await disconnect(page)
        await expectDimmed(table)

        await reconnect(page)

        await expect(dashboard.connectionLostBanner).toHaveCount(0)
        await expect(page.locator('main')).not.toHaveClass(/connection-lost/)
        await expectNotDimmed(table)
    })

    test('main carries the connection-lost class only while disconnected', async ({ page }) => {
        await openAndPauseClock(page)
        await expect(page.locator('main')).not.toHaveClass(/connection-lost/)

        await disconnect(page)

        await expect(page.locator('main')).toHaveClass(/connection-lost/)
    })
})

test.describe('Connection lost: refresh progress bar', () => {
    test('is hidden while the banner shows and comes back after reconnect', async ({ page, dashboard }) => {
        await openAndPauseClock(page, '/dashboard/http?refresh=1')
        const progressBar = page.locator('.refresh-progress-bar')
        await expect(progressBar).toBeAttached()

        await disconnect(page)

        await expect(dashboard.connectionLostBanner).toBeVisible()
        await expect(progressBar).toHaveCount(0)

        await reconnect(page)

        await expect(dashboard.connectionLostBanner).toHaveCount(0)
        await expect(progressBar).toBeAttached()
    })
})

test.describe('Connection lost: Timeline', () => {
    const books = 'dd000011-0000-4000-8000-000000000011'

    test('the chains and the chain stay visible and are dimmed, the details are not, and a failed reload says nothing', async ({ page, dashboard }) => {
        const timeline = new TimelineModel(page)
        await page.addInitScript(() => localStorage.setItem('page_size', '1000'))
        await openAndPauseClock(page, `/dashboard/timeline?event=${books}&refresh=1`)
        await expect(timeline.steps).toHaveCount(4)
        const entries = await timeline.entries.count()

        await page.route('**/api/events?*', connectionRefused)
        await page.clock.runFor(1000)

        await expect(dashboard.connectionLostBanner).toBeVisible()
        await expect(timeline.entries).toHaveCount(entries)
        await expect(timeline.steps).toHaveCount(4)
        await expectDimmed(timeline.table, timeline.chain)
        await expectNotDimmed(timeline.panel('Request details'))
        await expect(page.getByRole('alert').filter({ hasText: 'could not be loaded' })).toHaveCount(0)
    })
})

test.describe('Connection lost: Jobs', () => {
    test('the jobs and the next runs stay visible and are dimmed, and a failed reload says nothing', async ({ page, dashboard }) => {
        const jobs = new JobsPageModel(page)
        await openAndPauseClock(page, '/dashboard/jobs?refresh=1')
        await expect(jobs.entries).toHaveCount(7)

        await page.route('**/api/jobs', connectionRefused)
        await page.clock.runFor(1000)

        await expect(dashboard.connectionLostBanner).toBeVisible()
        await expect(jobs.entries).toHaveCount(7)
        await expectDimmed(jobs.entries.first(), jobs.nextRuns.getByRole('list'))
        await expect(jobs.loadFailed).toHaveCount(0)
        await expect(page.getByRole('alert').filter({ hasText: 'could not be loaded' })).toHaveCount(0)
    })
})
