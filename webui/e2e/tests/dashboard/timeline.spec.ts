import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'
import { TimelineModel } from '../models/timeline'
import { formatDateTime } from '../helpers/format'

// The chains of the mock events (e2e/mocks/), the events are listed by protocol, the Timeline orders them:
//   POST /books (dd000011)  4 events
//     +4 ms    Kafka  mokapi.shop.avro                     (depth 1)
//       +14 ms MQTT   sensors/456/data                     (depth 2, caused by the Kafka message)
//     +2.0 s   MQTT   home/livingroom/temperature          (depth 1)
//   job run every (7001)    3 events
//     +1 ms    MQTT   home/livingroom/temperature, script mqtt-sensor.js
//     +2 ms    MQTT   sensors/123/data
//   MQTT sensors/456/data (...2a05) has a cause that is not kept
// Every other event is a root without effects.
const books = { id: 'dd000011-0000-4000-8000-000000000011', time: '2023-02-14T10:11:00.000000+01:00' }
const kafkaEffect = 'cff487df-1fe0-4e1b-b0f6-e599bc61283c'
const jobRun = '7001'
const orphan = '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a05'

const newTab = { modifiers: ['ControlOrMeta' as const] }

test.use({ layout: 'new' })

// All roots on one page, so a test finds its rows.
async function useBigPage(page: Page, size = 1000) {
    await page.addInitScript((value) => localStorage.setItem('page_size', String(value)), size)
}

function useTimeline(page: Page) {
    return { ...layoutLocators(page), timeline: new TimelineModel(page) }
}

test.describe('Timeline: page', () => {
    test('the Activity Bar entry Timeline opens the Timeline in its own tab', async ({ page }) => {
        const { activityBar, tab, timeline } = useTimeline(page)
        await page.goto('/dashboard')

        await activityBar.getByRole('link', { name: 'Timeline' }).click()

        await expect(page).toHaveURL(/\/dashboard\/timeline$/)
        await expect(timeline.region).toBeVisible()
        await expect(tab('Timeline')).toHaveCount(1)
    })

    test('has the columns Time, Protocol, Event, Status, Source and Chain', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto('/dashboard/timeline')

        await expect(timeline.table.getByRole('columnheader')).toHaveText(['Time', 'Protocol', 'Event', 'Status', 'Source', 'Chain'])
    })

    test('lists the roots newest first', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        // the job runs of the mock are the newest events, the books request the oldest of its chain
        await expect(timeline.cells(timeline.roots.first()).nth(1)).toHaveText('Job')
        const times = await timeline.roots.evaluateAll(rows => rows.map(row => row.querySelector('td')!.textContent!))
        expect(times).toEqual([...times].sort().reverse())
    })
})

test.describe('Timeline: chains', () => {
    test('a root shows time, protocol, title, status, service and the number of events of its chain', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        const root = timeline.row(`/requests/${books.id}`)

        await expect(timeline.cells(root)).toHaveText([
            `${formatDateTime(books.time)}.000`, 'HTTP', 'POST /books', '201', 'Books API', '4 events',
        ])
    })

    test('the effects are below their root with their offset to the root', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        const effects = timeline.effects(timeline.row(`/requests/${books.id}`), 3)

        await expect(effects).toHaveCount(3)
        await expect(effects.locator('td:first-child')).toHaveText(['+4 ms', '+14 ms', '+2.0 s'])
        await expect(effects.locator('td:nth-child(2)')).toHaveText(['Kafka', 'MQTT', 'MQTT'])
        await expect(effects.first()).toContainText('mokapi.shop.avro')
    })

    test('an effect of an effect is indented one level more', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        const effects = timeline.effects(timeline.row(`/requests/${books.id}`), 3)

        await expect(effects).toHaveCount(3)
        const depths = await effects.evaluateAll(rows => rows.map(row => row.getAttribute('data-depth')))
        expect(depths).toEqual(['1', '2', '1'])
        const indent = await effects.evaluateAll(rows => rows.map(row => row.querySelector('td:nth-child(3) a')!.getBoundingClientRect().x))
        expect(indent[1]).toBeGreaterThan(indent[0])
        expect(indent[2]).toBe(indent[0])
    })

    test('an effect shows the script it came from', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        const effects = timeline.effects(timeline.row(`/jobs/${jobRun}`), 2)

        await expect(effects.locator('td:first-child')).toHaveText(['+1 ms', '+2 ms'])
        await expect(effects.first().locator('td:nth-child(5)')).toHaveText('mqtt-sensor.js')
    })

    test('a job run is a root with the number of its events', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await expect(timeline.cells(timeline.row(`/jobs/${jobRun}`))).toHaveText([/./, 'Job', 'every (every 1m)', 'Success', '', '3 events'])
    })

    test('an event whose cause is no longer kept is a root with a note', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        const row = timeline.row(`/messages/${orphan}`)

        await expect(row).toHaveAttribute('data-depth', '0')
        await expect(row).toContainText('caused by an event that is no longer kept')
        await expect(timeline.rows.getByText('caused by an event that is no longer kept')).toHaveCount(1)
    })
})

test.describe('Timeline: filters', () => {
    test('Only chains hides the roots without effects', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.onlyChains.check()

        await expect(timeline.roots).toHaveCount(2)
        await expect(timeline.row(`/requests/${books.id}`)).toBeVisible()
        await expect(timeline.row(`/jobs/${jobRun}`)).toBeVisible()
        await expect(timeline.rows).toHaveCount(2 + 3 + 2)
    })

    test('the Protocols menu lists the protocols', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto('/dashboard/timeline')

        await timeline.protocols.click()

        await expect(timeline.protocolMenu().getByRole('checkbox')).toHaveCount(7)
        await expect(timeline.protocolMenu()).toHaveText(/HTTP\s*Kafka\s*MQTT\s*WebSocket\s*LDAP\s*Mail\s*Jobs/)
    })

    test('Protocols filters the roots, their effects stay', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.protocols.click()
        await timeline.protocolMenu().getByLabel('Jobs').check()

        await expect(timeline.protocols).toHaveText('Protocols (1)')
        await expect(timeline.roots.locator('td:nth-child(2)')).toHaveText(['Job', 'Job', 'Job', 'Job', 'Job', 'Job', 'Job', 'Job', 'Job', 'Job', 'Job', 'Job', 'Job', 'Job'])
        await expect(timeline.effects(timeline.row(`/jobs/${jobRun}`), 2).locator('td:nth-child(2)')).toHaveText(['MQTT', 'MQTT'])
    })

    test('a filter goes back to the first page', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page, 10)
        await page.goto('/dashboard/timeline')
        await timeline.region.getByLabel('Next').click()
        await expect(timeline.region.locator('.page-item.active')).toHaveText('2')

        await timeline.onlyChains.check()

        await expect(timeline.roots).toHaveCount(2)
    })
})

test.describe('Timeline: paging', () => {
    test('pages over the roots, the effects belong to the page of their root', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page, 10)
        await page.goto('/dashboard/timeline')

        await expect(timeline.roots).toHaveCount(10)
        await expect(timeline.paging).toContainText(/Showing 10 of \d+ root events/)
        const first = await timeline.roots.first().getByRole('link').getAttribute('href')

        await timeline.region.getByLabel('Next').click()

        await expect(timeline.roots).toHaveCount(10)
        await expect(timeline.roots.first().getByRole('link')).not.toHaveAttribute('href', first!)
    })
})

test.describe('Timeline: detail panel', () => {
    test('a click on a root opens the panel of its protocol and selects the row', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.cells(timeline.row(`/requests/${books.id}`)).first().click()

        await expect(timeline.panel('Request details')).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`\\?event=${books.id}$`))
        await expect(timeline.selectedRow).toHaveCount(1)
        await expect(timeline.panel('Request details').getByRole('link', { name: 'Full details' })).toBeVisible()
    })

    test('a click on a Kafka effect opens the Kafka message panel', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.cells(timeline.row(`/messages/${kafkaEffect}`)).first().click()

        await expect(timeline.panel('Message details')).toBeVisible()
        await expect(timeline.panel('Message details')).toContainText('mokapi.shop.avro')
    })

    test('the panel of a failed event starts with status and reason', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        // no event of the mock that the Timeline lists here failed
        await page.route(`**/api/events/${kafkaEffect}`, async route => {
            const event = await (await route.fetch()).json()
            await route.fulfill({ json: { ...event, failure: { status: 'Script error', reason: 'x is not defined' } } })
        })
        await page.goto('/dashboard/timeline')

        await timeline.cells(timeline.row(`/messages/${kafkaEffect}`)).first().click()

        // directly below the buttons of the panel
        const why = timeline.panel('Message details').locator('.log-detail-actions + .problem-why')
        await expect(why).toContainText('Script error')
        await expect(why).toContainText('x is not defined')
    })

    test('a click on a job run opens the job panel', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.cells(timeline.row(`/jobs/${jobRun}`)).first().click()

        await expect(timeline.panel('Job details')).toBeVisible()
    })

    test('the address with the selected event opens its panel', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto(`/dashboard/timeline?event=${jobRun}`)

        await expect(timeline.panel('Job details')).toBeVisible()
        await expect(timeline.selectedRow).toHaveCount(1)
    })

    test('Escape closes the panel', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto(`/dashboard/timeline?event=${jobRun}`)
        await expect(timeline.panel('Job details')).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(timeline.panel('Job details')).toHaveCount(0)
        await expect(page).toHaveURL(/\/dashboard\/timeline$/)
    })

    test('Ctrl/Cmd+click on the title opens the full view in a new tab', async ({ page }) => {
        const { timeline, tabs } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline')

        await timeline.row(`/requests/${books.id}`).getByRole('link', { name: 'POST /books' }).click(newTab)

        await expect(tabs).toHaveCount(2)
        await expect(page).toHaveURL(new RegExp(`/dashboard/http/requests/${books.id}$`))
    })
})

test.describe('Timeline: Pause', () => {
    test('is offered while the page reloads and stops the reload', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto('/dashboard/timeline?refresh=1')
        await expect(timeline.pause).toBeVisible()

        await timeline.pause.click()

        await expect(timeline.paused).toBeVisible()
        await expect(timeline.resume).toBeVisible()
        const loads: string[] = []
        page.on('request', request => { if (request.url().includes('/api/events')) { loads.push(request.url()) } })
        await page.waitForTimeout(2500)
        expect(loads).toEqual([])

        await timeline.resume.click()

        await expect(timeline.pause).toBeVisible()
    })

    // selecting a row must not mount the view again, which would end the pause
    test('keeps filter and pause when a row is selected', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await useBigPage(page)
        await page.goto('/dashboard/timeline?refresh=1')
        await timeline.onlyChains.check()
        await timeline.pause.click()
        await expect(timeline.paused).toBeVisible()

        await timeline.cells(timeline.row(`/requests/${books.id}`)).first().click()

        await expect(timeline.panel('Request details')).toBeVisible()
        await expect(timeline.paused).toBeVisible()
        await expect(timeline.onlyChains).toBeChecked()
    })

    test('is not offered without a reload interval', async ({ page }) => {
        const { timeline } = useTimeline(page)
        await page.goto('/dashboard/timeline')

        await expect(timeline.table).toBeVisible()
        await expect(timeline.pause).toHaveCount(0)
    })
})
