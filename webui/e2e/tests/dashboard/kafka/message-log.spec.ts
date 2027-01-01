import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'
import { KafkaMessageLogModel } from '../../models/kafka'
import { pauseClock } from '../../helpers/clock'
import { boxOf, dashboardView, expectNoHorizontalScrolling, patchList, setLogWidth } from '../../helpers/log-layout'

// The fourteen message events of the Kafka mock (e2e/mocks/kafka.ts), in this order: the four
// original ones, then the eight added for the log. The first six of the new ones are on
// mokapi.shop.products (partitions 0, 0, 1, 2, 2, 2), the last two on the template topic
// orders.{region}.{eventType}. Clients alternate between consumer-1 (odd) and consumer-2 (even). newId(10) and newId(11) are
// messages of producer-1 that mokapi.shop.userSignedUp rejected by its schema, for the value and for the key.
const newId = (n: number) => `a0000000-0000-4000-8000-${String(n).padStart(12, '0')}`
const products0827 = '5d549ffe-97cd-477d-8db6-27ed4963c08d'
// a message of the mock that failed without a validation error: its topic is unknown
const rejected = newId(9)
const invalidValue = newId(10)

const serviceLog = '/dashboard/kafka/log/Kafka%20World'
const allClustersLog = '/dashboard/kafka/log'

function useMessageLog(page: Page) {
    return { ...layoutLocators(page), log: new KafkaMessageLogModel(page) }
}

// More than one page: 10 rows per page, the log has 15 messages.
async function usePageSize10(page: Page) {
    await page.addInitScript(() => localStorage.setItem('page_size', '10'))
}

test.describe('Kafka message log: routes', () => {
    test('the log of one cluster opens in a tab named after the cluster', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto(serviceLog)

        await expect(tabs).toHaveText(['Kafka World messages'])
        await expect(log.rows).toHaveCount(15)
        await expect(log.row(products0827)).toHaveCount(1)
    })

    test('the log of all clusters shows the messages of every cluster', async ({ page }) => {
        const { tabs, breadcrumb, log } = useMessageLog(page)
        await usePageSize10(page)
        await page.goto(allClustersLog)

        await test.step('the tab is named Messages and the messages of every cluster are listed', async () => {
            await expect(tabs).toHaveText(['Messages'])
            await expect(log.rows).toHaveCount(10)
            await expect(log.row(products0827)).toHaveCount(1)
        })

        await test.step('the breadcrumb is Kafka and Messages, Kafka is a link', async () => {
            await expect(breadcrumb.getByRole('listitem')).toHaveText(['Kafka', 'Messages'])
            await expect(breadcrumb.getByRole('link', { name: 'Kafka' })).toHaveAttribute('href', '/dashboard/kafka')
            await expect(breadcrumb.getByRole('link', { name: 'Messages' })).toHaveCount(0)
        })
    })
})

test.describe('Kafka message log: Messages sub tab', () => {
    test('shows the log of the cluster and a link to open it as a tab', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto('/dashboard/kafka/service/Kafka%20World')
        await expect(page.getByRole('region', { name: 'Service header' }).getByTestId('service-name')).toHaveText('Kafka World')

        await test.step('the tab Topics shows its list and not the log', async () => {
            await expect(page.getByRole('tab', { name: 'Topics' })).toHaveAttribute('class', /active/)
            await expect(new EntryListModel(page, 'topics').region).toBeVisible()
            await expect(log.log).toHaveCount(0)
        })

        await page.getByRole('tab', { name: 'Messages', exact: true }).click()

        await test.step('the tab Messages shows the log with a link to open it as a tab', async () => {
            await expect(page).toHaveURL(/#tab-messages$/)
            await expect(log.rows).toHaveCount(15)
            await expect(page.getByRole('link', { name: 'Open as tab' })).toHaveAttribute('href', /\/dashboard\/kafka\/log\/Kafka%20World$/)
        })

        await test.step('Open as tab replaces the tab with a plain click', async () => {
            await page.getByRole('link', { name: 'Open as tab' }).click()

            await expect(tabs).toHaveText(['Kafka World messages'])
            await expect(page).toHaveURL(/\/dashboard\/kafka\/log\/Kafka%20World$/)
        })
    })
})

// The log of a topic opens the log of the cluster on the left, filtered by the topic, and the message on the right (spec
// dashboard-list-detail-layout, part 2). The generic behavior of the frame is tested in `http/log-detail.spec.ts`, the chip of a
// template and of an instance, the sub tab of the topic and the x on the chip in `KafkaService.test.ts`.
test.describe('Kafka message log: from a topic', () => {
    test.use({ viewport: { width: 1400, height: 900 } })

    const topicUrl = '/dashboard/kafka/service/Kafka%20World/topics/mokapi.shop.products'

    test('a click on a row of the topic opens the log on the left, filtered by it, and the message on the right', async ({ page }) => {
        const { log } = useMessageLog(page)
        const sides = new ServiceSidesModel(page, 'Kafka World')
        await page.goto(topicUrl)
        await expect(log.rows).toHaveCount(8)
        const id = await log.rows.first().getAttribute('data-event-id')

        await log.time(log.rows.first()).click()

        await test.step('the log of the topic is on the left, the message on the right', async () => {
            await expect(page).toHaveURL(new RegExp(`/topics/.+\\?message=${id}$`))
            await expect(sides.left.getByRole('tab', { name: 'Messages', exact: true })).toHaveAttribute('aria-selected', 'true')
            await expect(log.entryChip).toHaveText('Topic: mokapi.shop.products')
            await expect(log.rows).toHaveCount(8)
            await expect(log.selectedRow).toHaveAttribute('data-event-id', id!)
            await expect(sides.right.locator('.log-detail-panel')).toBeVisible()
            await expect(page.locator('.detail-scroll')).toBeHidden()
            await expect(log.panel.element.getByRole('button', { name: 'mokapi.shop.products' })).toBeVisible()
        })

        await test.step('Back shows the topic with its log again', async () => {
            await page.goBack()

            await expect(page).toHaveURL(topicUrl)
            await expect(log.panel.element).toHaveCount(0)
            await expect(log.rows).toHaveCount(8)
        })
    })
})

test.describe('Kafka message log: embedded logs keep the panel', () => {
    // wide enough for the panel beside a log that is inside a card of its view
    test.use({ viewport: { width: 1400, height: 900 } })

    // the log of the Kafka page is not in the frame of a service: the panel is beside it. The log of a client is in
    // `kafka/request-log.spec.ts`, "selecting a message removes the selected request"
    test('Kafka page shows the log with the detail panel', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto('/dashboard/kafka')
        await expect(log.rows).toHaveCount(15)

        await log.time(log.rows.first()).click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(/message=/)
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.entryChip).toHaveCount(0)
    })
})

test.describe('Kafka message log: detail panel', () => {
    test('a click on a row opens the panel with the summary and highlights the row', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await expect(log.panel.element).toHaveCount(0)

        await log.time(log.row(newId(1))).click()

        await test.step('the panel shows the message, the row is highlighted', async () => {
            const panel = log.panel.element
            await expect(panel).toBeVisible()
            await expect(log.selectedRow).toHaveCount(1)
            await expect(log.selectedRow.locator(`a[href$="/messages/${newId(1)}"]`)).toHaveCount(1)
            await expect(page).toHaveURL(new RegExp(`/dashboard/kafka/log/Kafka%20World\\?message=${newId(1)}`))
            await expect(panel.getByLabel('Kafka Key', { exact: true })).toHaveText('GGOEWXXX0829')
        })

        await test.step('a click on the topic of another row selects it instead of leaving the log', async () => {
            await log.row(newId(2)).getByRole('link').click()

            await expect(log.panel.element).toBeVisible()
            await expect(page).toHaveURL(new RegExp(`/dashboard/kafka/log/Kafka%20World\\?message=${newId(2)}`))
        })
    })

    test('Full details replaces the log tab with a plain click', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(newId(1))).click()

        await log.panel.fullDetails.click()

        await expect(tabs).toHaveText(['Kafka Message'])
        await expect(page).toHaveURL(new RegExp(`/dashboard/kafka/messages/${newId(1)}$`))
    })
})

test.describe('Kafka message log: validation errors', () => {
    test('a message rejected by its schema shows the violation in its row, the panel and the full view', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await expect(log.reason(log.row(invalidValue))).toHaveText('Rejected: /userId: integer 0 is less than minimum value of 1 (+1 more)')

        await log.time(log.row(invalidValue)).click()

        await test.step('the panel opens on Errors, the box says how many there are', async () => {
            await expect(log.panel.element.locator('.problem-why')).toContainText('2 validation errors')
            await expect(log.panel.tabs).toHaveText(['Value', 'Headers', 'Details', /^\s*Errors\s*2\s*$/])
            await expect(log.panel.element.getByRole('tab', { name: 'Errors' })).toHaveAttribute('aria-selected', 'true')
            const table = log.panel.content.getByRole('table', { name: 'Validation errors' })
            await expect(table.getByRole('row')).toHaveCount(3)
            await expect(table.getByRole('row').nth(1)).toContainText('/userId')
            await expect(table.getByRole('row').nth(1)).toContainText('minimum')
        })

        await log.panel.fullDetails.click()

        await test.step('the full view shows the same table', async () => {
            const errors = page.getByRole('region', { name: '2 validation errors' })
            await expect(errors.getByRole('table', { name: 'Validation errors' }).getByRole('row')).toHaveCount(3)
            await expect(errors).toContainText("string 'alice' does not match format 'email'")
        })
    })
})

test.describe('Kafka message log: filter chips', () => {
    test('a filter added through Add filter becomes a chip and filters the log', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await test.step('the chip filters the log', async () => {
            const popover = await log.openAddFilter('Partition')
            await popover.getByRole('spinbutton', { name: 'Partition' }).fill('1')
            await page.keyboard.press('Escape')

            await expect(popover).toHaveCount(0)
            await expect(log.chips).toHaveText(['Partition: 1'])
            await expect(log.rows).toHaveCount(1)
            await expect(log.row(newId(3))).toHaveCount(1)
        })

        await test.step('the filter survives a reload', async () => {
            await page.reload()

            await expect(log.chips).toHaveText(['Partition: 1'])
            await expect(log.rows).toHaveCount(1)
        })
    })
})

// A message of the Kafka World cluster, served on top of the log once `arrive()` was called.
const arrivingMessage = {
    id: newId(99),
    traits: { namespace: 'kafka', name: 'Kafka World', type: 'message', topic: 'mokapi.shop.products', partition: '0', clientId: 'consumer-1' },
    time: '2025-03-01T10:30:00+01:00',
    data: {
        topic: 'mokapi.shop.products',
        offset: 4,
        key: { value: 'GGOEWXXX0899' },
        message: { value: JSON.stringify({ id: 'GGOEWXXX0899' }) },
        partition: 0,
        messageId: 'shopOrder',
        clientId: 'consumer-1'
    }
}

async function serveArrivingMessage(page: Page) {
    let arrived = false
    let loads = 0
    await page.route('**/api/events?*', async route => {
        loads++
        const response = await route.fetch()
        if (!arrived) {
            return route.fulfill({ response })
        }
        const body = await response.json()
        return route.fulfill({ response, json: { ...body, items: [arrivingMessage, ...body.items], total: body.total + 1 } })
    })
    return {
        arrive: () => { arrived = true },
        loads: () => loads,
    }
}

test.describe('Kafka message log: Pause', () => {
    // The log reloads every second (?refresh=1). The clock stays paused after the page has loaded,
    // so only runFor() lets a reload happen.
    async function openRefreshingLog(page: Page) {
        const { log } = useMessageLog(page)
        const events = await serveArrivingMessage(page)
        await page.clock.install()
        await page.goto(`${serviceLog}?refresh=1`)
        await expect(log.rows).toHaveCount(15)
        await pauseClock(page)
        return { log, events }
    }

    test('Pause stops reloading and shows Paused', async ({ page }) => {
        const { log, events } = await openRefreshingLog(page)
        await expect(log.paused).toHaveCount(0)

        await log.pause.click()

        await expect(log.paused).toBeVisible()
        await expect(log.resume).toBeVisible()
        await expect(log.pause).toHaveCount(0)
        const before = events.loads()
        events.arrive()
        await page.clock.runFor(3000)
        expect(events.loads()).toBe(before)
        await expect(log.rows).toHaveCount(15)
    })
})

const longText = 'verylongsegment'.repeat(20)

// The first message gets a long topic, key and value, the second one a long reason.
async function patchLongTexts(page: Page) {
    await patchList(page, items => {
        const long = items.find(x => x.id === newId(1))
        if (long) {
            const data = long.data as KafkaMessageData
            data.topic = longText
            data.key = { value: longText }
            data.message = { value: longText }
        }
        const failed = items.find(x => x.id === newId(2))
        if (failed) {
            failed.failure = { status: 'Script error', reason: `ReferenceError: ${longText} is not defined\nat audit` }
        }
    })
}

test.describe('Kafka message log: layout', () => {
    // an entry has two lines: the first one, and the value or the reason below it
    async function expectTwoLines(log: KafkaMessageLogModel) {
        const height = async (id: string) => (await boxOf(log.row(id))).height
        const usual = await height(newId(3))
        for (const id of [newId(1), newId(2), rejected]) {
            expect(Math.abs(await height(id) - usual)).toBeLessThanOrEqual(1)
        }
        const row = log.row(newId(3))
        const entry = await boxOf(log.entry(row))
        const detail = await boxOf(log.detail(row))
        expect(detail.y).toBeGreaterThanOrEqual(entry.y + entry.height - 1)
        expect(usual).toBeLessThan(3 * entry.height)
    }

    test('an entry has two lines, also with long texts and with the panel open', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.setViewportSize({ width: 1400, height: 900 })
        await patchLongTexts(page)
        await page.goto(allClustersLog)
        await expect(log.rows).toHaveCount(15)
        await expectTwoLines(log)
        await expectNoHorizontalScrolling(page)

        await log.time(log.row(newId(3))).click()
        await expect(log.panel.element).toBeVisible()

        await expectTwoLines(log)
        await expect(log.table.getByRole('columnheader', { name: 'Cluster' })).toBeHidden()
        await expectNoHorizontalScrolling(page)
        const table = await boxOf(log.table)
        const panel = await boxOf(log.panel.element)
        expect(table.x + table.width).toBeLessThanOrEqual(panel.x)
    })
    // The widths of the log below which something changes: one width on each side of a breakpoint, in one test per breakpoint.
    async function expectLogOfWidth(page: Page, log: KafkaMessageLogModel, width: number) {
        await setLogWidth(page, width)
        const row = log.row(newId(3))
        const key = log.entry(row).locator('.log-sub')

        await expect(log.table.getByRole('columnheader', { name: 'Cluster' })).toBeVisible({ visible: width >= 760 })
        await expect(log.table.getByRole('columnheader', { name: 'Time' })).toBeVisible({ visible: width >= 360 })
        await expect(row.locator('.log-time-below')).toBeVisible({ visible: width < 360 })
        await expect(key).toBeVisible({ visible: width >= 360 })
        if (width < 360) {
            const detail = await boxOf(log.detail(row))
            expect((await boxOf(row.locator('.log-time-below'))).y).toBeGreaterThanOrEqual(detail.y + detail.height - 1)
        } else {
            await expectTwoLines(log)
        }
        await expectNoHorizontalScrolling(page)
        const table = await boxOf(log.table)
        expect(table.width).toBeLessThanOrEqual(width)

        await log.entry(row).click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.table).toBeVisible({ visible: width >= 860 })
        await expect(log.panel.element.getByRole('button', { name: 'Messages' })).toBeVisible({ visible: width < 860 })
        await expectNoHorizontalScrolling(page)
    }

    for (const [width, narrower] of [[860, 859], [760, 759], [360, 359]]) {
        test(`a log of ${width} px`, async ({ page }) => {
            const { log } = useMessageLog(page)
            await page.setViewportSize({ width: 1400, height: 900 })
            await patchLongTexts(page)
            await page.goto(allClustersLog)
            await expect(log.rows).toHaveCount(15)

            await test.step(`at ${width} px`, () => expectLogOfWidth(page, log, width))

            // the panel is closed, so that nothing of the first width is left for the second one
            await page.keyboard.press('Escape')
            await expect(log.panel.element).toHaveCount(0)

            await test.step(`at ${narrower} px, one pixel less`, () => expectLogOfWidth(page, log, narrower))
        })
    }

    test('the keyboard opens a row, moves with the arrow keys and closes with Escape', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(15)
        const first = log.rows.nth(0)

        await log.entry(first).focus()
        await page.keyboard.press('Enter')

        await expect(log.panel.element).toBeVisible()
        await expect(first).toHaveAttribute('aria-selected', 'true')

        await page.keyboard.press('ArrowDown')
        await expect(log.rows.nth(1)).toHaveAttribute('aria-selected', 'true')
        await page.keyboard.press('ArrowUp')
        await expect(first).toHaveAttribute('aria-selected', 'true')

        await page.keyboard.press('Escape')
        await expect(log.panel.element).toHaveCount(0)

        await log.onlyFailed.focus()
        await page.keyboard.press('Space')
        await expect(log.rows).toHaveCount(3)
        await expect(log.entry(log.rows.first())).toHaveAccessibleDescription('Rejected: unknown topic mokapi.shop.payments')
    })

    test('a live update keeps selection, picked tab and scroll position', async ({ page }) => {
        const { log } = useMessageLog(page)
        const events = await serveArrivingMessage(page)
        await page.setViewportSize({ width: 1400, height: 420 })
        await page.clock.install()
        await page.goto(`${serviceLog}?refresh=1`)
        await expect(log.rows).toHaveCount(15)
        await log.time(log.row(newId(3))).click()
        await log.panel.tab('Headers').click()
        // only now: Vue ignores a click on an element rendered while the clock is frozen
        await pauseClock(page)
        await dashboardView(page).evaluate(el => { el.scrollTop = 150 })
        const before = (await boxOf(log.row(newId(3)))).y

        events.arrive()
        await page.clock.runFor(1000)

        await expect(log.rows).toHaveCount(16)
        await expect(log.panel.tab('Headers')).toHaveAttribute('aria-selected', 'true')
        await expect(log.row(newId(3))).toHaveAttribute('aria-selected', 'true')
        expect(Math.abs((await boxOf(log.row(newId(3)))).y - before)).toBeLessThanOrEqual(2)
    })
})
