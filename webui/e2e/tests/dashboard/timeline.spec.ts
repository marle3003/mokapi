import type { Page, Route } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'
import { TimelineModel } from '../models/timeline'
import { pauseClock } from '../helpers/clock'

// The chains of the mock events (e2e/mocks/), the events are listed by protocol, the Timeline orders them:
//   POST /books (dd000011)  4 events
//     +4 ms    Kafka  mokapi.shop.avro                     (depth 1)
//       +14 ms MQTT   sensors/456/data                     (depth 2, caused by the Kafka message)
//     +2.0 s   MQTT   home/livingroom/temperature          (depth 1)
//   job run every (7001)    3 events
//     +1 ms    MQTT   home/livingroom/temperature, script mqtt-sensor.js
//     +2 ms    MQTT   sensors/123/data
//   MQTT sensors/456/data (...2a05) has a cause that is not kept
// Every other event is a root without effects. No chain has a failed effect: a `failure` comes from `page.route`,
// for the list and for the single event, because new mock events would change the counts of other specs.
const books = 'dd000011-0000-4000-8000-000000000011'
const kafkaEffect = 'cff487df-1fe0-4e1b-b0f6-e599bc61283c'
const mqttEffect = '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a09'
// the effect of the job run with a script
const scriptedEffect = '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a06'
const jobRun = '7001'
const orphan = '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a05'
// a root that failed in the mock: a Kafka message that was rejected, a job run with an error
const rejected = 'a0000000-0000-4000-8000-000000000009'
const failedJob = '7002'
// a job run without effects and without a failure
const plainJob = '7003'
// a request that answered 500 and 404 on purpose: no failure
const deliberate500 = 'dd000005-0000-4000-8000-000000000005'
const deliberate404 = 'dd000008-0000-4000-8000-000000000008'
const websocketConnection = '9ab700fa-55b6-4c32-9c53-8cd3926dacc4'
// the oldest chains of the mock (job runs of 2025 and older)
const oldestHttp = '0e000010-0000-4000-8000-000000000001'

const requestOf = (id: string) => `/requests/${id}`
const messageOf = (id: string) => `/messages/${id}`
const jobOf = (id: string) => `/jobs/${id}`

const newTab = { modifiers: ['ControlOrMeta' as const] }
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

const failedMessage: Failure = { status: 'Rejected', reason: 'validation error: orderId is missing' }

test.describe('Timeline: page', () => {
    test('the Activity Bar entry Timeline opens the Timeline in its own tab', async ({ page }) => {
        const { activityBar, tab, timeline } = useTimeline(page)
        await page.goto('/dashboard')

        await activityBar.getByRole('link', { name: 'Timeline' }).click()

        await expect(page).toHaveURL(/\/dashboard\/timeline$/)
        await expect(timeline.left).toBeVisible()
        await expect(tab('Timeline')).toHaveCount(1)
    })

    test('has the columns Time, Chain and Status and says what the right side shows without a selection', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.setViewportSize({ width: 1400, height: 900 })
        await page.goto('/dashboard/timeline')

        await expect(timeline.table.getByRole('columnheader')).toHaveText(['Time', 'Chain', 'Status'])
        await expect(timeline.right.getByRole('heading', { name: 'Select an entry' })).toBeVisible()
        await expect(timeline.right).toContainText('what started it, what your scripts did next, and what failed')
    })

    test('lists the chains newest first, one entry per chain', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await expect(timeline.entry(jobOf(jobRun))).toBeVisible()
        // the effects of a chain are no entries of their own
        await expect(timeline.entry(messageOf(kafkaEffect))).toHaveCount(0)
        // the job runs of the mock are the newest events, the books request the oldest of its chain
        await expect(timeline.entries.first().locator('.badge')).toHaveText('Job')
        const [shown, total] = (await timeline.paging.innerText()).match(/Showing (\d+) of (\d+) chains/)!.slice(1)
        expect(shown).toBe(total)
    })
})

test.describe('Timeline: entries', () => {
    test('a chain shows time without milliseconds, protocol, title and status of its root, and the effects by protocol', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        const entry = timeline.entry(requestOf(books))

        await expect(entry.locator('td').first()).toHaveText(/^\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
        await expect(entry.locator('.badge')).toHaveText('HTTP')
        await expect(entry.getByRole('link', { name: 'POST /books' })).toBeVisible()
        await expect(entry.locator('td.log-status')).toHaveText('201')
        await expect(timeline.secondLine(entry)).toHaveText('→ Kafka, MQTT 2')
    })

    test('a chain without effects shows its service, a job without effects nothing', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await expect(timeline.secondLine(timeline.entry(requestOf(deliberate404)))).toHaveText('Books API')
        await expect(timeline.secondLine(timeline.entry(jobOf(plainJob)))).not.toHaveText(/./)
    })

    test('an event whose cause is no longer kept is a chain of its own with a note', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await expect(timeline.secondLine(timeline.entry(messageOf(orphan)))).toHaveText('caused by an event that is no longer kept')
        await expect(timeline.entries.getByText('caused by an event that is no longer kept')).toHaveCount(1)
    })

    test('a failed root shows its reason, in the error color', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        const entry = timeline.entry(messageOf(rejected))

        await expect(timeline.secondLine(entry)).toHaveText('unknown topic mokapi.shop.payments')
        await expect(timeline.secondLine(entry)).toHaveClass(/error/)
        await expect(entry.locator('td.log-status')).toHaveText('Rejected')
        await expect(entry.locator('td.log-status')).toHaveClass(/error/)
    })

    test('a failed effect shows its protocol before the reason and leaves the status of the root uncolored', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await failEvents(page, { [kafkaEffect]: failedMessage })
        await page.goto('/dashboard/timeline')

        const entry = timeline.entry(requestOf(books))

        await expect(timeline.secondLine(entry)).toHaveText('Kafka: validation error: orderId is missing')
        await expect(timeline.secondLine(entry)).toHaveClass(/error/)
        await expect(entry.locator('td.log-status')).toHaveText('201')
        await expect(entry.locator('td.log-status')).not.toHaveClass(/error|warning/)
    })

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

    test('a failure without a reason shows its status in the second line of an effect, and the colored status of a root', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await failEvents(page, { [mqttEffect]: { status: 'Busy', reason: '' }, [deliberate404]: { status: '404 Not Found', reason: '' } })
        await page.goto('/dashboard/timeline')

        await expect(timeline.secondLine(timeline.entry(requestOf(books)))).toHaveText('MQTT: Busy')
        const root = timeline.entry(requestOf(deliberate404))
        await expect(root.locator('td.log-status')).toHaveClass(/warning/)
        await expect(timeline.secondLine(root)).toHaveText('Books API')
    })

    test('a status that a script returned on purpose has no color', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        const status = timeline.entry(requestOf(deliberate500)).locator('td.log-status')

        await expect(status).toHaveText('500')
        await expect(status).not.toHaveClass(/error|warning/)
    })
})

test.describe('Timeline: selection', () => {
    test('a click on a chain without a failure selects its root and shows the whole chain on the right', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.entry(requestOf(books)).getByRole('link').click()

        await expect(page).toHaveURL(new RegExp(`\\?event=${books}$`))
        await expect(timeline.selectedEntry).toHaveCount(1)
        await expect(timeline.right.getByRole('heading', { name: 'POST /books', level: 2 })).toBeVisible()
        await expect(timeline.steps).toHaveCount(4)
        await expect(timeline.currentStep).toHaveText('POST /books')
        await expect(timeline.panel('Request details')).toBeVisible()
    })

    test('a click on a chain with a failed effect selects that effect, the marked entry is the root', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await failEvents(page, { [kafkaEffect]: failedMessage })
        await page.goto('/dashboard/timeline')

        await timeline.entry(requestOf(books)).getByRole('link').click()

        await expect(page).toHaveURL(new RegExp(`\\?event=${kafkaEffect}$`))
        await expect(timeline.currentStep).toHaveText('mokapi.shop.avro')
        await expect(timeline.selectedEntry.locator(`a[href$="${requestOf(books)}"]`)).toHaveCount(1)
        await expect(timeline.panel('Message details')).toContainText('mokapi.shop.avro')
    })

    test('a click on the chain that is already open selects its first failed event again', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await failEvents(page, { [kafkaEffect]: failedMessage })
        await page.goto(`/dashboard/timeline?event=${books}`)
        await expect(timeline.currentStep).toHaveText('POST /books')

        await timeline.entry(requestOf(books)).getByRole('link').click()

        await expect(page).toHaveURL(new RegExp(`\\?event=${kafkaEffect}$`))
    })

    test('a click on another event of the chain shows its details and keeps the chain', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${books}`)

        await timeline.step(messageOf(kafkaEffect)).locator('.chain-offset').click()

        await expect(page).toHaveURL(new RegExp(`\\?event=${kafkaEffect}$`))
        await expect(timeline.steps).toHaveCount(4)
        await expect(timeline.currentStep).toHaveText('mokapi.shop.avro')
        await expect(timeline.panel('Message details')).toContainText('mokapi.shop.avro')
        await expect(timeline.selectedEntry.locator(`a[href$="${requestOf(books)}"]`)).toHaveCount(1)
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

    test('a failed event of the chain has a square and its reason, a 4xx is orange', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await failEvents(page, { [kafkaEffect]: failedMessage, [mqttEffect]: { status: '404 Not Found', reason: 'no such room' } })
        await page.goto(`/dashboard/timeline?event=${books}`)

        const kafka = timeline.step(messageOf(kafkaEffect))
        const mqtt = timeline.steps.nth(2)
        await expect(timeline.secondLine(kafka)).toHaveText('validation error: orderId is missing')
        await expect(kafka.locator('.chain-dot')).toHaveClass(/error/)
        await expect(mqtt.locator('.chain-dot')).toHaveClass(/warning/)
        await expect(timeline.secondLine(mqtt)).toHaveClass(/warning/)
        await expect(timeline.steps.first().locator('.chain-dot')).not.toHaveClass(/error|warning/)
    })

    test('a failed event keeps its script below the reason', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await failEvents(page, { [scriptedEffect]: failedMessage })
        await page.goto(`/dashboard/timeline?event=${jobRun}`)

        await expect(timeline.secondLine(timeline.steps.nth(1))).toHaveText([failedMessage.reason, 'mqtt-sensor.js'])
    })

    test('a click on another event of the chain stays on the page the user turned to', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page, 10)
        await page.goto(`/dashboard/timeline?event=${books}`)
        await expect(timeline.steps).toHaveCount(4)
        const chainsPage = Number(await timeline.left.locator('.page-item.active').innerText())
        const other = String(chainsPage - 1)
        await timeline.left.getByLabel('Previous').click()
        await expect(timeline.left.locator('.page-item.active')).toHaveText(other)

        await timeline.step(messageOf(kafkaEffect)).locator('.chain-offset').click()

        await expect(page).toHaveURL(new RegExp(`\\?event=${kafkaEffect}$`))
        await expect(timeline.left.locator('.page-item.active')).toHaveText(other)
    })

    test('Full details opens the full view of the selected event', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${kafkaEffect}`)

        await timeline.panel('Message details').getByRole('link', { name: 'Full details' }).click()

        await expect(page).toHaveURL(new RegExp(`/dashboard/kafka/messages/${kafkaEffect}$`))
    })

    test('the details have no second pair of Newer and Older, no Close and no second title', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto(`/dashboard/timeline?event=${jobRun}`)
        await expect(timeline.panel('Job details')).toBeVisible()

        await expect(timeline.right.getByRole('button', { name: 'Newer' })).toHaveCount(1)
        await expect(timeline.right.getByRole('button', { name: 'Older' })).toHaveCount(1)
        await expect(timeline.panel('Job details').getByRole('button')).toHaveCount(0)
    })

    test('the title of an event is a link to its full view, Ctrl/Cmd and middle click open it in a new tab', async ({ page }) => {
        const { timeline, tabs } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.entry(requestOf(books)).getByRole('link', { name: 'POST /books' }).click(newTab)

        await expect(tabs).toHaveCount(2)
        await expect(page).toHaveURL(new RegExp(`/dashboard/http/requests/${books}$`))
    })

    test('a click on the title of an entry selects the chain instead of leaving the Timeline', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.entry(requestOf(books)).getByRole('link', { name: 'POST /books' }).click()

        await expect(page).toHaveURL(new RegExp(`/dashboard/timeline\\?event=${books}$`))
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
    test('a root in the address opens its chain', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${jobRun}`)

        await expect(timeline.panel('Job details')).toBeVisible()
        await expect(timeline.steps).toHaveCount(3)
        await expect(timeline.selectedEntry.locator(`a[href$="${jobOf(jobRun)}"]`)).toHaveCount(1)
    })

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

    test('a chain on page 2 opens its page', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page, 10)
        await page.goto(`/dashboard/timeline?event=${mqttEffect}`)

        await expect(timeline.selectedEntry.locator(`a[href$="${requestOf(books)}"]`)).toHaveCount(1)
        await expect(timeline.left.locator('.page-item.active')).not.toHaveText('1')
        await expect(timeline.currentStep).toHaveText('sensors/456/data')
    })

    test('an event that is not among the loaded ones says so on the right, the list stays', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline?event=gone')

        await expect(timeline.right.getByRole('heading', { name: 'Event not found' })).toBeVisible()
        await expect(timeline.right).toContainText('Mokapi keeps only the latest events')
        await expect(timeline.entry(requestOf(books))).toBeVisible()
        await expect(timeline.selectedEntry).toHaveCount(0)
    })

    test('a chain that drops out of the loaded events says that the event is not found', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.clock.install()
        let dropped = false
        await page.route('**/api/events?*', async route => {
            const response = await route.fetch()
            const body = await response.json()
            await route.fulfill({ response, json: dropped ? { ...body, items: body.items.filter((e: { id: string }) => e.id !== oldestHttp) } : body })
        })
        await page.goto(`/dashboard/timeline?event=${oldestHttp}&refresh=1`)
        await expect(timeline.steps).toHaveCount(1)
        await pauseClock(page)

        dropped = true
        await page.clock.runFor(1000)

        await expect(timeline.right.getByRole('heading', { name: 'Event not found' })).toBeVisible()
    })

    test('while the events load, a link to an event shows the loading text and not a missing event', async ({ page }) => {
        const { timeline } = useTimeline(page)
        let release = () => {}
        const held = new Promise<void>(resolve => { release = resolve })
        await page.route('**/api/events?*', async route => { await held; await route.fallback() })
        await page.goto(`/dashboard/timeline?event=${books}`)

        await expect(timeline.left.getByText('Loading chains...')).toBeVisible()
        await expect(page.getByText('Event not found')).toHaveCount(0)

        release()
        await expect(timeline.steps.first()).toBeVisible()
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

    test('Newer and Older keep the focus while the chains change', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${books}`)
        await expect(timeline.steps).toHaveCount(4)

        await timeline.older.focus()
        await page.keyboard.press('Enter')

        await expect(timeline.steps).not.toHaveCount(4)
        await expect(timeline.older).toBeFocused()
    })

    test('Newer is disabled at the first chain and Older at the last', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')
        await timeline.entries.first().getByRole('link').click()
        await expect(timeline.newer).toHaveAttribute('aria-disabled', 'true')
        await expect(timeline.older).not.toHaveAttribute('aria-disabled', 'true')

        await timeline.entry(requestOf(oldestHttp)).getByRole('link').click()

        await expect(timeline.older).toHaveAttribute('aria-disabled', 'true')
        await expect(timeline.newer).not.toHaveAttribute('aria-disabled', 'true')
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

    test('Escape closes the chain', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto(`/dashboard/timeline?event=${jobRun}`)
        await expect(timeline.panel('Job details')).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(timeline.panel('Job details')).toHaveCount(0)
        await expect(page).toHaveURL(/\/dashboard\/timeline$/)
        await expect(timeline.right.getByRole('heading', { name: 'Select an entry' })).toBeVisible()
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
    })

    test('Escape closes the Protocols menu from a checkbox in it, and without a selected chain', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto('/dashboard/timeline')
        await timeline.protocols.click()
        await timeline.protocolMenu().getByLabel('Kafka').focus()
        await expect(timeline.protocolMenu()).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(timeline.protocolMenu()).toBeHidden()
    })
})

test.describe('Timeline: filters', () => {
    test('Only failed shows the chains with a failed event and counts chains', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await failEvents(page, { [kafkaEffect]: failedMessage })
        await page.goto('/dashboard/timeline')
        const count = Number(await timeline.onlyFailed.locator('b').innerText())
        expect(count).toBeGreaterThan(0)

        await timeline.onlyFailed.click()

        await expect(timeline.entries).toHaveCount(count)
        await expect(timeline.entry(requestOf(books))).toBeVisible()
        await expect(timeline.entry(messageOf(rejected))).toBeVisible()
        await expect(timeline.entry(requestOf(deliberate404))).toHaveCount(0)
    })

    test('the number of Only failed respects the other filters', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await failEvents(page, { [kafkaEffect]: failedMessage })
        await page.goto('/dashboard/timeline')
        const all = Number(await timeline.onlyFailed.locator('b').innerText())

        await timeline.withEffects.click()

        // the books chain with its failed effect, the other failures have no effects
        await expect(timeline.onlyFailed.locator('b')).toHaveText('1')
        expect(all).toBeGreaterThan(1)
    })

    test('With effects hides the chains of a single event', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.withEffects.click()

        await expect(timeline.withEffects).toHaveAttribute('aria-pressed', 'true')
        await expect(timeline.entries).toHaveCount(2)
        await expect(timeline.entry(requestOf(books))).toBeVisible()
        await expect(timeline.entry(jobOf(jobRun))).toBeVisible()
    })

    test('the Protocols menu lists the protocols', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto('/dashboard/timeline')

        await timeline.protocols.click()

        await expect(timeline.protocolMenu().getByRole('checkbox')).toHaveCount(7)
        await expect(timeline.protocolMenu()).toHaveText(/HTTP\s*Kafka\s*MQTT\s*WebSocket\s*LDAP\s*Mail\s*Jobs/)
    })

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

    test('the filters can be combined', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await failEvents(page, { [kafkaEffect]: failedMessage })
        await page.goto('/dashboard/timeline')

        await timeline.onlyFailed.click()
        await timeline.withEffects.click()
        await timeline.protocols.click()
        await timeline.protocolMenu().getByLabel('MQTT').check()

        await expect(timeline.entries).toHaveCount(1)
        await expect(timeline.entry(requestOf(books))).toBeVisible()
    })

    test('a filter goes back to the first page', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page, 10)
        await page.goto('/dashboard/timeline')
        await timeline.left.getByLabel('Next').click()
        await expect(timeline.left.locator('.page-item.active')).toHaveText('2')

        await timeline.withEffects.click()

        await expect(timeline.entries).toHaveCount(2)
        await expect(timeline.left.locator('.page-item.active')).toHaveCount(0)
    })

    test('a filter that hides the selected chain leaves it on the right, with no entry marked and Newer and Older disabled', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${deliberate404}`)
        await expect(timeline.steps).toHaveCount(1)
        await expect(timeline.selectedEntry).toHaveCount(1)

        await timeline.withEffects.click()

        await expect(timeline.steps).toHaveCount(1)
        await expect(timeline.panel('Request details')).toBeVisible()
        await expect(timeline.selectedEntry).toHaveCount(0)
        await expect(timeline.newer).toHaveAttribute('aria-disabled', 'true')
        await expect(timeline.older).toHaveAttribute('aria-disabled', 'true')

        await page.keyboard.press('ArrowDown')

        await expect(page).toHaveURL(new RegExp(`\\?event=(?!${deliberate404})`))
        await expect(timeline.selectedEntry).toHaveCount(1)
    })

    test('a filter without a match says so, with Clear filter', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')
        await timeline.protocols.click()
        await timeline.protocolMenu().getByLabel('Mail').check()
        await timeline.withEffects.click()
        await timeline.onlyFailed.click()

        await expect(timeline.left.getByRole('heading', { name: 'No chain matches the filter' })).toBeVisible()
        await timeline.left.getByRole('button', { name: 'Clear filter' }).click()

        await expect(timeline.onlyFailed).toHaveAttribute('aria-pressed', 'false')
        await expect(timeline.withEffects).toHaveAttribute('aria-pressed', 'false')
        await expect(timeline.protocols).toHaveText('Protocols')
        await expect(timeline.entries.first()).toBeVisible()
    })

    test('a filter without a match leaves both sides', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${jobRun}`)
        await expect(timeline.steps).toHaveCount(3)

        await timeline.protocols.click()
        await timeline.protocolMenu().getByLabel('Mail').check()
        await timeline.withEffects.click()

        await expect(timeline.left.getByRole('heading', { name: 'No chain matches the filter' })).toBeVisible()
        await expect(timeline.steps).toHaveCount(3)
    })

    test('Only failed alone without a failure says Nothing failed, with Show all chains', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        // no event failed
        await page.route('**/api/events?*', async route => {
            const response = await route.fetch()
            const body = await response.json()
            await route.fulfill({ response, json: { ...body, items: body.items.map((event: object) => ({ ...event, failure: undefined })) } })
        })
        await page.goto('/dashboard/timeline')
        await expect(timeline.entries.first()).toBeVisible()

        await timeline.onlyFailed.click()

        await expect(timeline.left.getByRole('heading', { name: 'Nothing failed' })).toBeVisible()
        await timeline.left.getByRole('button', { name: 'Show all chains' }).click()
        await expect(timeline.entries.first()).toBeVisible()
        await expect(timeline.onlyFailed).toHaveAttribute('aria-pressed', 'false')
    })
})

test.describe('Timeline: paging', () => {
    test('pages over the chains, the effects belong to their chain', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page, 10)
        await page.goto('/dashboard/timeline')

        await expect(timeline.entries).toHaveCount(10)
        await expect(timeline.paging).toContainText(/Showing 10 of \d+ chains/)
        const first = await timeline.entries.first().getByRole('link').getAttribute('href')

        await timeline.left.getByLabel('Next').click()

        await expect(timeline.entries).toHaveCount(10)
        await expect(timeline.entries.first().getByRole('link')).not.toHaveAttribute('href', first!)
    })
})

test.describe('Timeline: states', () => {
    test('says No events yet and what fills the Timeline, in the full width', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.route('**/api/events?*', route => route.fulfill({ json: { items: [], page: 1, size: 1000, total: 0 } }))
        await page.goto('/dashboard/timeline')

        await expect(timeline.left.getByRole('heading', { name: 'No events yet' })).toBeVisible()
        await expect(timeline.left).toContainText('Requests, messages, mails and job runs appear here')
        await expect(timeline.right).toHaveCount(0)
    })

    test('says that the Timeline could not be loaded, with the reason and Try again', async ({ page }) => {
        const { timeline } = useTimeline(page)
        let failing = true
        await page.route('**/api/events?*', route => failing
            ? route.fulfill({ status: 502, contentType: 'text/plain', body: 'upstream connect error' })
            : route.fallback())
        await page.goto('/dashboard/timeline')

        const alert = timeline.left.getByRole('alert')
        await expect(alert.getByRole('heading', { name: 'Timeline could not be loaded' })).toBeVisible()
        await expect(alert).toContainText('upstream connect error')
        await expect(page.getByRole('heading', { name: 'No events yet' })).toHaveCount(0)
        await expect(timeline.right).toHaveCount(0)

        failing = false
        await alert.getByRole('button', { name: 'Try again' }).click()

        await expect(timeline.entries.first()).toBeVisible()
        await expect(alert).toHaveCount(0)
    })

    test('keeps the chains when a reload fails and says why above them', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.clock.install()
        let failing = false
        await page.route('**/api/events?*', route => failing
            ? route.fulfill({ status: 500, contentType: 'text/plain', body: 'database is locked' })
            : route.fallback())
        await page.goto(`/dashboard/timeline?event=${books}&refresh=1`)
        await expect(timeline.steps).toHaveCount(4)
        await pauseClock(page)

        failing = true
        await page.clock.runFor(1000)

        const alert = timeline.left.getByRole('alert')
        await expect(alert).toContainText('Timeline could not be loaded')
        await expect(alert).toContainText('database is locked')
        await expect(timeline.entry(requestOf(books))).toBeVisible()
        await expect(timeline.steps).toHaveCount(4)
    })

    test('says that the service of a WebSocket connection could not be loaded, with Try again, the chain stays', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        let failing = true
        await page.route('**/api/services/websocket/*', route => failing
            ? route.fulfill({ status: 500, contentType: 'text/plain', body: 'service is gone' })
            : route.fallback())
        await page.goto(`/dashboard/timeline?event=${websocketConnection}`)

        await expect(timeline.steps).toHaveCount(1)
        const alert = timeline.right.getByRole('alert')
        await expect(alert).toContainText('Service "WebSocket Chat API" could not be loaded')
        await expect(alert).toContainText('service is gone')

        failing = false
        await alert.getByRole('button', { name: 'Try again' }).click()

        await expect(alert).toHaveCount(0)
        await expect(timeline.panel('Request details')).toBeVisible()
        await expect(timeline.steps).toHaveCount(1)
    })

    test('says that the service of a WebSocket connection is not found, without Try again', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.route('**/api/services/websocket/*', route => route.fulfill({ status: 404, json: { message: 'not found' } }))
        await page.goto(`/dashboard/timeline?event=${websocketConnection}`)

        await expect(timeline.right.getByRole('heading', { name: 'Service "WebSocket Chat API" not found' })).toBeVisible()
        await expect(timeline.right.getByRole('button', { name: 'Try again' })).toHaveCount(0)
        await expect(timeline.steps).toHaveCount(1)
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
        const events = await serveArrivingChain(page)
        await page.clock.install()
        await page.goto(`/dashboard/timeline?event=${books}&refresh=1`)
        await expect(timeline.selectedEntry).toHaveCount(1)
        const activePage = await timeline.left.locator('.page-item.active').innerText()
        await timeline.withEffects.focus()
        await pauseClock(page)
        const scroller = page.locator('.sides-left .log-layout')
        await scroller.evaluate(el => { el.scrollTop = 20 })

        events.arrive()
        await page.clock.runFor(1000)

        await expect(timeline.left.getByText('arriving/now')).toHaveCount(0)
        await expect(page).toHaveURL(new RegExp(`\\?event=${books}`))
        await expect(timeline.selectedEntry.locator(`a[href$="${requestOf(books)}"]`)).toHaveCount(1)
        await expect(timeline.steps).toHaveCount(4)
        // the page of the user stays, the new chain pushed the others down
        expect(activePage).toBe(await timeline.left.locator('.page-item.active').innerText())
    })

    test('a new chain is the first entry of page 1', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        const events = await serveArrivingChain(page)
        await page.clock.install()
        await page.goto('/dashboard/timeline?refresh=1')
        await expect(timeline.entries.first()).toBeVisible()
        await pauseClock(page)

        events.arrive()
        await page.clock.runFor(1000)

        await expect(timeline.entries.first()).toContainText('arriving/now')
    })

    test('Pause stays on when the user goes to another page', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page, 10)
        await page.goto('/dashboard/timeline?refresh=5')
        await timeline.pause.click()
        await expect(timeline.paused).toBeVisible()

        await timeline.left.getByLabel('Next').click()
        await timeline.withEffects.click()

        await expect(timeline.paused).toBeVisible()
        await expect(timeline.resume).toBeVisible()
    })

    test('Pause stops the reload and Resume starts it again', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto('/dashboard/timeline?refresh=1')
        await expect(timeline.pause).toBeVisible()

        await timeline.pause.click()

        await expect(timeline.paused).toBeVisible()
        const loads: string[] = []
        page.on('request', request => { if (request.url().includes('/api/events')) { loads.push(request.url()) } })
        await page.waitForTimeout(2500)
        expect(loads).toEqual([])

        await timeline.resume.click()

        await expect(timeline.pause).toBeVisible()
    })

    test('Resume keeps the chains and the chain on the right until the new answer is there', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page, 10)
        await page.goto(`/dashboard/timeline?event=${books}&refresh=5`)
        await expect(timeline.steps).toHaveCount(4)
        await timeline.pause.click()
        await expect(timeline.paused).toBeVisible()
        let answer = () => {}
        const held = new Promise<void>(resolve => { answer = resolve })
        await page.route('**/api/events?*', async route => { await held; await route.continue() })

        await timeline.resume.click()

        await expect(timeline.pause).toBeVisible()
        await expect(timeline.entries.first()).toBeVisible()
        await expect(timeline.steps).toHaveCount(4)
        await expect(timeline.left.getByText('Loading chains...')).toHaveCount(0)
        answer()
    })

    test('is not offered without a reload interval', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto('/dashboard/timeline')

        await expect(timeline.table).toBeVisible()
        await expect(timeline.pause).toHaveCount(0)
    })

    test('keeps filter and pause when a chain is selected', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline?refresh=1')
        await timeline.withEffects.click()
        await timeline.pause.click()
        await expect(timeline.paused).toBeVisible()

        await timeline.entry(requestOf(books)).getByRole('link').click()

        await expect(timeline.panel('Request details')).toBeVisible()
        await expect(timeline.paused).toBeVisible()
        await expect(timeline.withEffects).toHaveAttribute('aria-pressed', 'true')
    })
})

test.describe('Timeline: room', () => {
    test('shows both sides from 760 px', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.setViewportSize(withRoom(760))
        await page.goto(`/dashboard/timeline?event=${books}`)

        await expect(timeline.entries.first()).toBeVisible()
        await expect(timeline.steps).toHaveCount(4)
        await expect(timeline.back).toHaveCount(0)
    })

    test('shows the chain in the full width below 760 px, with a button back to the list', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.setViewportSize(withRoom(759))
        await page.goto('/dashboard/timeline')
        await expect(timeline.left).toBeVisible()
        await expect(timeline.right).toHaveCount(0)

        await timeline.entry(requestOf(books)).getByRole('link').click()

        await expect(timeline.left).toBeHidden()
        await expect(timeline.steps).toHaveCount(4)
        await expect(timeline.back).toBeVisible()
    })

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
