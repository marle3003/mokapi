import type { Page, Route } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'
import { TimelineModel } from '../models/timeline'
import { clickOnPausedClock, pauseClock } from '../helpers/clock'

// The chains of the mock events (e2e/mocks/), the events are listed by protocol, the Timeline orders them:
//   POST /books (dd000011)  4 events
//     +4 ms    Kafka  mokapi.shop.avro                     (depth 1)
//       +14 ms MQTT   sensors/456/data                     (depth 2, caused by the Kafka message)
//     +2.0 s   MQTT   home/livingroom/temperature          (depth 1)
//   job run every (7001)    3 events
//     +1 ms    MQTT   home/livingroom/temperature, script mqtt-sensor.js
//     +2 ms    MQTT   sensors/123/data
// Every other event is a root without effects. No chain has a failed effect: a `failure` comes from `page.route`,
// for the list and for the single event, because new mock events would change the counts of other specs.
const books = 'dd000011-0000-4000-8000-000000000011'
const kafkaEffect = 'cff487df-1fe0-4e1b-b0f6-e599bc61283c'
const mqttEffect = '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a09'
const jobRun = '7001'
// a job run that failed in the mock
const failedJob = '7002'
// a request that answered 404 on purpose: no failure
const deliberate404 = 'dd000008-0000-4000-8000-000000000008'

const requestOf = (id: string) => `/requests/${id}`
const messageOf = (id: string) => `/messages/${id}`
const jobOf = (id: string) => `/jobs/${id}`

const withRoom = (room: number) => ({ width: room + 56 + 280, height: 800 })

// All chains on one page, so a test finds its entries.
async function useBigPage(page: Page, size = 1000) {
    await page.addInitScript((value) => localStorage.setItem('page_size', String(value)), size)
}

function useTimeline(page: Page) {
    return { ...layoutLocators(page), timeline: new TimelineModel(page) }
}

type Failure = { status: string, reason: string }

// Events that the mock lists without a failure fail: in the list of events and as the single event. One call per test,
// the route registered last answers alone.
async function failEvents(page: Page, failures: Record<string, Failure>) {
    const withFailure = (event: { id: string }) => failures[event.id] ? { ...event, failure: failures[event.id] } : event
    await page.route('**/api/events?*', async route => {
        const response = await route.fetch()
        const body = await response.json()
        await route.fulfill({ response, json: { ...body, items: body.items.map(withFailure) } })
    })
    await page.route(/\/api\/events\/[^?]+$/, async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: withFailure(await response.json()) })
    })
}

test.describe('Timeline: page', () => {
    test('the Activity Bar entry Timeline opens the Timeline in its own tab', async ({ page }) => {
        const { activityBar, tab, timeline } = useTimeline(page)
        await page.goto('/dashboard')

        await activityBar.getByRole('link', { name: 'Timeline' }).click()

        await expect(page).toHaveURL(/\/dashboard\/timeline$/)
        await expect(timeline.left).toBeVisible()
        await expect(tab('Timeline')).toHaveCount(1)
    })
})

test.describe('Timeline: entries', () => {
    test('a failure that is a mistake of the client is orange, everything else red', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await failEvents(page, { [deliberate404]: { status: '404 Not Found', reason: 'no matching endpoint found' } })
        await page.goto('/dashboard/timeline')

        const orange = timeline.secondLine(timeline.entry(requestOf(deliberate404)))
        await expect(orange).toHaveClass(/warning/)
        await expect(timeline.secondLine(timeline.entry(jobOf(failedJob)))).toHaveClass(/error/)
        const color = (locator: typeof orange) => locator.evaluate(element => getComputedStyle(element).color)
        expect(await color(orange)).not.toBe(await color(timeline.secondLine(timeline.entry(jobOf(failedJob)))))
    })
})

test.describe('Timeline: selection', () => {
    test('a click on a chain without a failure selects its root and shows the whole chain on the right', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.entry(requestOf(books)).getByRole('link').click()

        await expect(page).toHaveURL(new RegExp(`/dashboard/timeline\\?event=${books}$`))
        await expect(timeline.selectedEntry).toHaveCount(1)
        await expect(timeline.right.getByRole('heading', { name: 'POST /books', level: 2 })).toBeVisible()
        await expect(timeline.steps).toHaveCount(4)
        await expect(timeline.currentStep).toHaveText('POST /books')
        await expect(timeline.panel('Request details')).toBeVisible()
    })

    test('the chain has the offset of each event, one level of indent per cause and the script of an effect', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${books}`)

        await expect(timeline.steps.locator('.chain-offset')).toHaveText(['start', '+4 ms', '+14 ms', '+2.0 s'])
        await expect(timeline.steps.locator('.badge')).toHaveText(['HTTP', 'Kafka', 'MQTT', 'MQTT'])
        const x = await timeline.steps.locator('.badge').evaluateAll(badges => badges.map(badge => badge.getBoundingClientRect().x))
        expect(x[2]).toBeGreaterThan(x[1])
        expect(x[3]).toBe(x[1])

        await page.goto(`/dashboard/timeline?event=${jobRun}`)
        await expect(timeline.secondLine(timeline.steps.nth(1))).toHaveText('mqtt-sensor.js')
        await expect(timeline.secondLine(timeline.steps.nth(2))).toHaveCount(0)
    })

    test('Full details opens the full view of the selected event', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${kafkaEffect}`)

        await timeline.panel('Message details').getByRole('link', { name: 'Full details' }).click()

        await expect(page).toHaveURL(new RegExp(`/dashboard/kafka/messages/${kafkaEffect}$`))
    })

    test('a selection replaces the step in the history', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        // not /dashboard: loaded again by goBack(), the start URL shows the last active tab, which is the Timeline
        await page.goto('/dashboard/configs')
        await page.goto('/dashboard/timeline')
        await timeline.entry(requestOf(books)).getByRole('link').click()
        await expect(page).toHaveURL(/\?event=/)

        await page.goBack()

        await expect(page).toHaveURL(/\/dashboard\/configs$/)
    })
})

test.describe('Timeline: address', () => {
    test('an effect in the address opens its chain with that event selected, also after a reload', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${mqttEffect}`)

        await expect(timeline.currentStep).toHaveText('sensors/456/data')
        await expect(timeline.steps).toHaveCount(4)
        await expect(timeline.selectedEntry.locator(`a[href$="${requestOf(books)}"]`)).toHaveCount(1)

        await page.reload()

        await expect(timeline.currentStep).toHaveText('sensors/456/data')
        await expect(timeline.selectedEntry.locator(`a[href$="${requestOf(books)}"]`)).toHaveCount(1)
    })
})

test.describe('Timeline: keyboard', () => {
    test('the arrow keys go to the next and the previous chain', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${books}`)
        await expect(timeline.currentStep).toHaveText('POST /books')

        await page.keyboard.press('ArrowDown')

        await expect(page).toHaveURL(new RegExp(`\\?event=(?!${books})`))
        await expect(timeline.steps.first().locator('.chain-name')).not.toHaveText('POST /books')

        await page.keyboard.press('ArrowUp')

        await expect(page).toHaveURL(new RegExp(`\\?event=${books}$`))
    })

    test('Newer and Older step over the end of a page', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page, 10)
        await page.goto('/dashboard/timeline')
        await timeline.entries.last().getByRole('link').click()
        await expect(timeline.older).toHaveAttribute('title', 'Older (arrow down)')
        const last = page.url()

        await timeline.older.click()

        await expect(page).not.toHaveURL(last)
        await expect(timeline.left.locator('.page-item.active')).toHaveText('2')
        await expect(timeline.selectedEntry).toHaveCount(1)
        await expect(timeline.selectedEntry).toBeInViewport()

        await timeline.newer.click()

        await expect(page).toHaveURL(last)
        await expect(timeline.left.locator('.page-item.active')).toHaveText('1')
    })

    test('the rows of the chain work with the keyboard', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${books}`)
        await expect(timeline.steps).toHaveCount(4)

        await timeline.steps.nth(1).getByRole('link').focus()
        await page.keyboard.press('Enter')

        await expect(page).toHaveURL(new RegExp(`\\?event=${kafkaEffect}$`))
        await expect(timeline.currentStep).toHaveText('mokapi.shop.avro')
        await expect(timeline.currentStep).toBeFocused()
    })

    test('Escape closes the Protocols menu first, then the chain', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto(`/dashboard/timeline?event=${jobRun}`)
        await expect(timeline.panel('Job details')).toBeVisible()
        await timeline.protocols.click()
        await expect(timeline.protocolMenu()).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(timeline.protocolMenu()).toBeHidden()
        await expect(page).toHaveURL(new RegExp(`\\?event=${jobRun}$`))

        await page.keyboard.press('Escape')

        await expect(page).toHaveURL(/\/dashboard\/timeline$/)
        await expect(timeline.panel('Job details')).toHaveCount(0)
        await expect(timeline.right.getByRole('heading', { name: 'Select an entry' })).toBeVisible()
    })
})

test.describe('Timeline: filters', () => {
    test('Protocols shows the chains in which any event belongs to the protocol, the chain stays whole', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.protocols.click()
        await timeline.protocolMenu().getByLabel('Kafka').check()

        await expect(timeline.protocols).toHaveText('Protocols (1)')
        // the books chain is an HTTP request with a Kafka effect
        await expect(timeline.entry(requestOf(books))).toBeVisible()
        await expect(timeline.entry(messageOf('a0000000-0000-4000-8000-000000000001'))).toBeVisible()
        await expect(timeline.entry(requestOf(deliberate404))).toHaveCount(0)
        await expect(timeline.entry(jobOf(jobRun))).toHaveCount(0)
        await timeline.entry(requestOf(books)).getByRole('link').click()
        await expect(timeline.steps).toHaveCount(4)
    })
})

test.describe('Timeline: live update', () => {
    // a new chain arrives at the top once `arrive` is called
    async function serveArrivingChain(page: Page) {
        let arrived = false
        await page.route('**/api/events?*', async (route: Route) => {
            const response = await route.fetch()
            const body = await response.json()
            const arriving = { id: 'f0000001-0000-4000-8000-000000000001', time: new Date(Date.now() + 60_000).toISOString(),
                traits: { namespace: 'mqtt', type: 'message', name: 'MQTT Temperature Sensor API', topic: 'arriving/now' },
                data: { topic: 'arriving/now', messageId: 'x', clientId: 'c', payload: { value: '', binary: '' }, qos: 0, retain: false, dup: false } }
            await route.fulfill({ response, json: arrived ? { ...body, items: [arriving, ...body.items] } : body })
        })
        return { arrive: () => { arrived = true } }
    }

    test('a new chain appears at the top, selection, filter, page and scroll position stay', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page, 10)
        // a window that is short enough for the list to scroll
        await page.setViewportSize({ width: 1400, height: 500 })
        const events = await serveArrivingChain(page)
        await page.clock.install()
        await page.goto('/dashboard/timeline?refresh=1')
        // a filter that leaves the books chain behind the first page, and takes the new chain
        await timeline.protocols.click()
        await timeline.protocolMenu().getByLabel('HTTP').check()
        await timeline.protocolMenu().getByLabel('MQTT').check()
        await timeline.protocols.click()
        await expect(timeline.protocols).toHaveText('Protocols (2)')
        await timeline.left.locator('.page-link', { hasText: /^3$/ }).click()
        await timeline.entry(requestOf(books)).getByRole('link').click()
        await expect(timeline.selectedEntry).toHaveCount(1)
        await expect(timeline.steps).toHaveCount(4)
        const activePage = await timeline.left.locator('.page-item.active').innerText()
        expect(activePage).toBe('3')
        await pauseClock(page)
        const scroller = page.locator('.sides-left .log-layout')
        await scroller.evaluate(el => { el.scrollTop = 20 })
        const scrolled = await scroller.evaluate(el => el.scrollTop)
        expect(scrolled).toBeGreaterThan(0)
        const total = await timeline.paging.innerText()

        events.arrive()
        await page.clock.runFor(1000)
        // the reload has arrived, everything below is what it left
        await expect(timeline.paging).not.toHaveText(total)

        await test.step('selection, filter, page and scroll position stay', async () => {
            await expect(timeline.left.getByText('arriving/now')).toHaveCount(0)
            await expect(page).toHaveURL(new RegExp(`[?&]event=${books}`))
            await expect(timeline.selectedEntry.locator(`a[href$="${requestOf(books)}"]`)).toHaveCount(1)
            await expect(timeline.steps).toHaveCount(4)
            await expect(timeline.protocols).toHaveText('Protocols (2)')
            await expect(timeline.left.locator('.page-item.active')).toHaveText(activePage)
            expect(await scroller.evaluate(el => el.scrollTop)).toBe(scrolled)
        })

        await test.step('the reload brought the new chain to the first entry of page 1', async () => {
            await clickOnPausedClock(timeline.left.locator('.page-link', { hasText: /^1$/ }))

            await expect(timeline.left.locator('.page-item.active')).toHaveText('1')
            await expect(timeline.entries.first()).toContainText('arriving/now')
        })
    })
})

test.describe('Timeline: room', () => {
    test('← Timeline leads back to the entry with the scroll position of the list', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.setViewportSize(withRoom(759))
        await page.goto('/dashboard/timeline')
        await expect(timeline.entries.first()).toBeVisible()
        const scroller = page.locator('.sides-left .log-layout')
        await scroller.evaluate(el => { el.scrollTop = 300 })
        const before = await scroller.evaluate(el => el.scrollTop)
        expect(before).toBeGreaterThan(0)
        // an entry that is in view after the scroll
        const entry = timeline.entries.nth(Math.floor(before / 60) + 3)
        const href = await entry.getByRole('link').getAttribute('href')
        await entry.getByRole('link').click()
        await expect(timeline.left).toBeHidden()

        await timeline.back.click()

        await expect(page).toHaveURL(/\/dashboard\/timeline$/)
        await expect(timeline.left).toBeVisible()
        expect(await scroller.evaluate(el => el.scrollTop)).toBe(before)
        await expect(timeline.entries.filter({ has: page.locator(`a[href="${href}"]`) }).getByRole('link')).toBeFocused()
    })

    test('the right side starts at the top for another chain', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.setViewportSize({ width: 1400, height: 500 })
        await page.goto(`/dashboard/timeline?event=${books}`)
        await expect(timeline.steps).toHaveCount(4)
        await timeline.rightScroll.evaluate(el => { el.scrollTop = 200 })
        expect(await timeline.rightScroll.evaluate(el => el.scrollTop)).toBeGreaterThan(0)

        await timeline.older.click()

        await expect.poll(() => timeline.rightScroll.evaluate(el => el.scrollTop)).toBe(0)
    })
})
