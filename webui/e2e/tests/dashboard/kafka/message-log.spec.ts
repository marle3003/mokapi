import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { EntryListModel, ServiceSidesModel } from '../../models/entry-list'
import { KafkaMessageLogModel } from '../../models/kafka'
import { pauseClock } from '../../helpers/clock'
import { boxOf, dashboardView, expectNoHorizontalScrolling, patchList, setLogWidth } from '../../helpers/log-layout'

// The twelve message events of the Kafka mock (e2e/mocks/kafka.ts), in this order: the four
// original ones, then the eight added for the log. The first six of the new ones are on
// mokapi.shop.products (partitions 0, 0, 1, 2, 2, 2), the last two on the template topic
// orders.{region}.{eventType}. Clients alternate between consumer-1 (odd) and consumer-2 (even).
const newId = (n: number) => `a0000000-0000-4000-8000-${String(n).padStart(12, '0')}`
const products0827 = '5d549ffe-97cd-477d-8db6-27ed4963c08d'
// the only message of the mock that failed
const rejected = newId(9)

const serviceLog = '/dashboard/kafka/log/Kafka%20World'
const allClustersLog = '/dashboard/kafka/log'

function useMessageLog(page: Page) {
    return { ...layoutLocators(page), log: new KafkaMessageLogModel(page) }
}

// More than one page: 10 rows per page, the log has 13 messages.
async function usePageSize10(page: Page) {
    await page.addInitScript(() => localStorage.setItem('page_size', '10'))
}

// A value of localStorage only on the first load of the tab, so a reload shows what the dashboard saved.
async function seedStorage(page: Page, key: string, value: unknown) {
    await page.addInitScript(([k, v]) => {
        if (!sessionStorage.getItem(`seeded-${k}`)) {
            sessionStorage.setItem(`seeded-${k}`, 'true')
            localStorage.setItem(k, v)
        }
    }, [key, JSON.stringify(value)])
}

test.describe('Kafka message log: routes', () => {
    test('the log of one cluster opens in a tab named after the cluster', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto(serviceLog)

        await expect(tabs).toHaveText(['Kafka World messages'])
        await expect(log.rows).toHaveCount(13)
        await expect(log.row(products0827)).toHaveCount(1)
    })

    test('the log of all clusters shows the messages of every cluster', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await usePageSize10(page)
        await page.goto(allClustersLog)

        await expect(tabs).toHaveText(['Messages'])
        await expect(log.rows).toHaveCount(10)
        await expect(log.row(products0827)).toHaveCount(1)
    })
})

test.describe('Kafka message log: breadcrumb', () => {
    test('the log of all services shows Kafka and Messages as breadcrumb', async ({ page }) => {
        const { breadcrumb } = useMessageLog(page)
        await page.goto(allClustersLog)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Kafka', 'Messages'])
        await expect(breadcrumb.getByRole('link', { name: 'Kafka' })).toHaveAttribute('href', '/dashboard/kafka')
        await expect(breadcrumb.getByRole('link', { name: 'Messages' })).toHaveCount(0)
    })
})

test.describe('Kafka message log: Messages sub tab', () => {
    test('shows the log of the cluster and a link to open it as a tab', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto('/dashboard/kafka/service/Kafka%20World')
        await expect(page.getByRole('region', { name: 'Service header' }).getByTestId('service-name')).toHaveText('Kafka World')

        await page.getByRole('tab', { name: 'Messages', exact: true }).click()

        await expect(page).toHaveURL(/#tab-messages$/)
        await expect(log.rows).toHaveCount(13)
        const link = page.getByRole('link', { name: 'Open as tab' })
        await expect(link).toHaveAttribute('href', /\/dashboard\/kafka\/log\/Kafka%20World$/)
    })

    test('Open as tab replaces the tab with a plain click', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto('/dashboard/kafka/service/Kafka%20World#tab-messages')
        await expect(log.rows).toHaveCount(13)

        await page.getByRole('link', { name: 'Open as tab' }).click()

        await expect(tabs).toHaveText(['Kafka World messages'])
        await expect(page).toHaveURL(/\/dashboard\/kafka\/log\/Kafka%20World$/)
    })

    test('Topics does not show the log anymore', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto('/dashboard/kafka/service/Kafka%20World')
        await expect(page.getByRole('tab', { name: 'Topics' })).toHaveAttribute('class', /active/)
        await expect(new EntryListModel(page, 'topics').region).toBeVisible()

        await expect(log.log).toHaveCount(0)
    })

    test('selecting a message and then switching the sub tab drops the selection', async ({ page }) => {
        const { log } = useMessageLog(page)
        // the log is on the left of the service: the time of a row is in its column from a window of 1400 px
        await page.setViewportSize({ width: 1400, height: 900 })
        await page.goto('/dashboard/kafka/service/Kafka%20World#tab-messages')
        await log.time(log.row(newId(1))).click()
        await expect(page).toHaveURL(new RegExp(`message=${newId(1)}`))

        await page.getByRole('tab', { name: 'Topics' }).click()

        await expect(page).not.toHaveURL(/message=/)
    })

    test('switching the sub tab keeps the refresh interval', async ({ page }) => {
        await page.goto('/dashboard/kafka/service/Kafka%20World?refresh=5#tab-messages')

        await page.getByRole('tab', { name: 'Groups' }).click()

        await expect(page).toHaveURL(/refresh=5/)
        await expect(page).toHaveURL(/#tab-groups$/)
    })

    test('the tags of the Topics tab filter only the topics', async ({ page }) => {
        const { log } = useMessageLog(page)
        await seedStorage(page, 'kafka-Kafka World-tags', ['users'])
        await page.goto('/dashboard/kafka/service/Kafka%20World')
        await expect(new EntryListModel(page, 'topics').links).toHaveCount(1)

        await page.getByRole('tab', { name: 'Messages', exact: true }).click()

        await expect(log.rows).toHaveCount(13)
    })
})

// The log of a topic opens the log of the cluster on the left, filtered by the topic, and the message on the right (spec
// dashboard-list-detail-layout, part 2). The generic behavior of the frame is tested in `http/log-detail.spec.ts`: here the chip of a
// topic, of a template and of an instance, and the sub tab of the topic on the way there and back.
test.describe('Kafka message log: from a topic', () => {
    test.use({ viewport: { width: 1400, height: 900 } })

    const topicUrl = (name: string) => `/dashboard/kafka/service/Kafka%20World/topics/${encodeURIComponent(name)}`
    const topics: [string, string, number][] = [
        ['topic', 'mokapi.shop.products', 8],
        ['template of topics', 'orders.{region}.{eventType}', 3],
        ['instance of a template', 'orders.us.created', 3],
    ]

    for (const [name, topic, count] of topics) {
        test(`a click on a row of the ${name} opens the log on the left, filtered by it, and the message on the right`, async ({ page }) => {
            const { log } = useMessageLog(page)
            const sides = new ServiceSidesModel(page, 'Kafka World')
            await page.goto(topicUrl(topic))
            await expect(log.rows).toHaveCount(count)
            const id = await log.rows.first().getAttribute('data-event-id')

            await log.time(log.rows.first()).click()

            await expect(page).toHaveURL(new RegExp(`/topics/.+\\?message=${id}$`))
            await expect(sides.left.getByRole('tab', { name: 'Messages', exact: true })).toHaveAttribute('aria-selected', 'true')
            await expect(log.entryChip).toHaveText(`Topic: ${topic}`)
            await expect(log.rows).toHaveCount(count)
            await expect(log.selectedRow).toHaveAttribute('data-event-id', id!)
            await expect(sides.right.locator('.log-detail-panel')).toBeVisible()
            await expect(page.locator('.detail-scroll')).toBeHidden()
            await expect(log.panel.element.getByRole('button', { name: topic })).toBeVisible()
        })
    }

    test('keeps the sub tab of the topic on the way there and back', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(`${topicUrl('mokapi.shop.products')}#tab-messages`)
        await expect(log.rows).toHaveCount(8)

        await log.time(log.rows.first()).click()
        await expect(page).toHaveURL(/\?message=[^#]+#tab-messages$/)
        await page.keyboard.press('Escape')

        await expect(page).toHaveURL(/\/topics\/mokapi\.shop\.products#tab-messages$/)
        await expect(page.getByRole('region', { name: 'mokapi.shop.products' }).getByRole('tab', { name: 'Messages', selected: true })).toBeVisible()
        await expect(log.rows).toHaveCount(8)
    })

    test.describe('low window', () => {
        // the topic in a window that is low, so that its log is below the fold and the right side scrolls
        test.use({ viewport: { width: 1400, height: 520 } })

        test('Escape, Back and the button back show the topic with its scroll position and the focus on the row', async ({ page }) => {
            const { log } = useMessageLog(page)
            const scroll = page.locator('.detail-scroll')
            const last = log.rows.last()
            const back = [
                () => page.keyboard.press('Escape'),
                () => page.goBack(),
                () => log.panel.element.getByRole('button', { name: 'mokapi.shop.products' }).click(),
            ]
            for (const leave of back) {
                await page.goto(topicUrl('mokapi.shop.products'))
                await expect(log.rows).toHaveCount(8)
                await last.scrollIntoViewIfNeeded()
                const scrolled = await scroll.evaluate(el => el.scrollTop)
                expect(scrolled).toBeGreaterThan(0)
                const id = await last.getAttribute('data-event-id')
                await log.time(last).click()
                await expect(log.panel.element).toBeVisible()

                await leave()

                await expect(page).toHaveURL(topicUrl('mokapi.shop.products'))
                await expect(log.panel.element).toHaveCount(0)
                await expect.poll(() => scroll.evaluate(el => el.scrollTop)).toBe(scrolled)
                await expect(log.row(id!).getByRole('link')).toBeFocused()
            }
        })
    })

    test('x shows the log of the whole cluster, the message stays', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(`${topicUrl('mokapi.shop.products')}#tab-messages`)
        await log.time(log.rows.first()).click()
        const id = await log.selectedRow.getAttribute('data-event-id')
        await expect(log.rows).toHaveCount(8)

        await log.removeEntry.click()

        await expect(page).toHaveURL(new RegExp(`/service/Kafka%20World\\?message=${id}#tab-messages$`))
        await expect(log.entryChip).toHaveCount(0)
        await expect(log.rows).toHaveCount(13)
        await expect(log.selectedRow).toHaveAttribute('data-event-id', id!)
        await expect(log.panel.element).toBeVisible()
    })

    test('has Open as tab on the left, and the log of the topic on the right has none', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(topicUrl('mokapi.shop.products'))
        await expect(page.getByRole('link', { name: 'Open as tab' })).toHaveCount(0)

        await log.time(log.rows.first()).click()

        await expect(log.openAsTab).toHaveAttribute('href', /\/dashboard\/kafka\/log\/Kafka%20World$/)
    })
})

test.describe('Kafka message log: embedded logs keep the panel', () => {
    // wide enough for the panel beside a log that is inside a card of its view
    test.use({ viewport: { width: 1400, height: 900 } })

    // the logs of a client and of the Kafka page are not in the frame of a service: the panel is beside them
    const views: [string, string, number][] = [
        ['client view', '/dashboard/kafka/service/Kafka%20World/clients/consumer-1', 4],
        ['Kafka page', '/dashboard/kafka', 13],
    ]
    for (const [name, path, count] of views) {
        test(`${name} shows the log with the detail panel`, async ({ page }) => {
            const { log } = useMessageLog(page)
            await page.goto(path)
            await expect(log.rows).toHaveCount(count)

            await log.time(log.rows.first()).click()

            await expect(log.panel.element).toBeVisible()
            await expect(page).toHaveURL(/message=/)
            await expect(log.selectedRow).toHaveCount(1)
            await expect(log.entryChip).toHaveCount(0)
        })
    }

    test('the log of a client without messages is hidden', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto('/dashboard/kafka/service/Kafka%20World/clients/consumer')
        await expect(page.getByRole('region', { name: 'Info' })).toBeVisible()

        await expect(log.log).toHaveCount(0)
    })

    test('the log of a client stays when a filter has no result', async ({ page }) => {
        const { log } = useMessageLog(page)
        await seedStorage(page, 'kafka-messages-filter-Kafka World-client-consumer-1', { partition: '9' })
        await page.goto('/dashboard/kafka/service/Kafka%20World/clients/consumer-1')

        await expect(log.log).toBeVisible()
        await expect(log.chips).toHaveText(['Partition: 9'])
        await expect(log.rows).toHaveCount(0)
    })
})

test.describe('Kafka message log: detail panel', () => {
    test('a click on a row opens the panel with the summary and highlights the row', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await expect(log.panel.element).toHaveCount(0)

        await log.time(log.row(newId(1))).click()

        const panel = log.panel.element
        await expect(panel).toBeVisible()
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.selectedRow.locator(`a[href$="/messages/${newId(1)}"]`)).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`/dashboard/kafka/log/Kafka%20World\\?message=${newId(1)}`))
        await expect(panel.getByLabel('Kafka Key', { exact: true })).toHaveText('GGOEWXXX0829')
    })

    test('the panel of a rejected message starts with status and reason', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await log.time(log.row(rejected)).click()

        const why = log.panel.element.locator('.problem-why')
        await expect(why).toContainText('Rejected')
        await expect(why).toContainText('unknown topic mokapi.shop.payments')
        await expect(log.panel.content).toContainText('"orderId":"b1b2c3d4"')
        const summary = log.panel.element.getByLabel('Kafka Key', { exact: true })
        expect((await boxOf(why)).y).toBeLessThan((await boxOf(summary)).y)
    })

    test('a click on the topic of a row selects it instead of leaving the log', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await log.row(newId(2)).getByRole('link').click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`/dashboard/kafka/log/Kafka%20World\\?message=${newId(2)}`))
    })

    test('Full details replaces the log tab with a plain click', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(newId(1))).click()

        await log.panel.fullDetails.click()

        await expect(tabs).toHaveText(['Kafka Message'])
        await expect(page).toHaveURL(new RegExp(`/dashboard/kafka/messages/${newId(1)}$`))
    })

    test('a link with ?message= opens the panel', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(`${serviceLog}?message=${newId(1)}`)

        await expect(log.panel.element).toBeVisible()
        await expect(log.panel.content).toContainText('GGOEWXXX0829')
    })
})

test.describe('Kafka message log: filter chips', () => {
    test('a filter added through Add filter becomes a chip and filters the log', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Partition')
        await popover.getByRole('spinbutton', { name: 'Partition' }).fill('1')
        await page.keyboard.press('Escape')

        await expect(popover).toHaveCount(0)
        await expect(log.chips).toHaveText(['Partition: 1'])
        await expect(log.rows).toHaveCount(1)
        await expect(log.row(newId(3))).toHaveCount(1)
    })

    test('the topic filter matches the topic of the messages', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Topic')
        await popover.getByRole('combobox', { name: 'Topic' }).fill('mokapi.shop.products')
        await page.keyboard.press('Escape')

        await expect(log.chips).toHaveText(['Topic: mokapi.shop.products'])
        await expect(log.rows).toHaveCount(8)
    })

    test('the topic filter of a service fits the narrowest left side', async ({ page }) => {
        const { log } = useMessageLog(page)
        // 760 px of room is the narrowest window with both sides: the left one has about 290 px of content
        await page.setViewportSize({ width: 760 + 56 + 280, height: 800 })
        await page.goto('/dashboard/kafka/service/Kafka%20World#tab-messages')
        await expect(log.rows).toHaveCount(13)

        const popover = await log.openAddFilter('Topic')
        await popover.getByRole('combobox', { name: 'Topic' }).fill('mokapi.shop.products')

        await expect(popover).toBeVisible()
        const box = await boxOf(popover)
        const side = await boxOf(page.getByRole('region', { name: 'Kafka World', exact: true }))
        expect(box.x).toBeGreaterThanOrEqual(0)
        expect(box.x + box.width).toBeLessThanOrEqual(page.viewportSize()!.width)
        expect(box.x + box.width).toBeLessThanOrEqual(side.x + side.width + 1)
        // nothing of it, its list of suggestions included, is hidden by the right side or the scroll area of the rows
        const hit = await page.evaluate(({ x, y }) => document.elementFromPoint(x, y)?.closest('[role="dialog"]') !== null, { x: box.x + box.width - 8, y: box.y + 20 })
        expect(hit).toBe(true)
    })

    test('the client filter matches the client of the messages', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Client')
        await popover.getByRole('textbox', { name: 'Client' }).fill('consumer-1')
        await page.keyboard.press('Escape')

        await expect(log.chips).toHaveText(['Client: consumer-1'])
        await expect(log.rows).toHaveCount(4)
        await expect(log.row(newId(1))).toHaveCount(1)
    })

    test('the cluster is chosen in the popover of the log of all clusters', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(allClustersLog)

        const popover = await log.openAddFilter('Cluster')
        await popover.getByRole('combobox', { name: 'Cluster' }).selectOption('Kafka World')

        await expect(log.chip('Cluster: Kafka World').element).toBeVisible()
        await expect(log.rows).toHaveCount(13)
    })

    const offered: [string, string, string[]][] = [
        ['the log of all clusters', allClustersLog, ['Cluster', 'Topic', 'Partition', 'Client']],
        ['the log of a cluster', serviceLog, ['Topic', 'Partition', 'Client']],
        ['a topic', '/dashboard/kafka/service/Kafka%20World/topics/mokapi.shop.products', ['Partition', 'Client']],
        ['a template topic', '/dashboard/kafka/service/Kafka%20World/topics/orders.%7Bregion%7D.%7BeventType%7D', ['Partition', 'Client']],
        ['a client', '/dashboard/kafka/service/Kafka%20World/clients/consumer-1', ['Topic', 'Partition']],
    ]
    for (const [name, path, fields] of offered) {
        test(`${name} does not offer the fields the view fixes`, async ({ page }) => {
            const { log } = useMessageLog(page)
            await page.goto(path)
            await expect(log.rows.first()).toBeVisible()

            await log.addFilter.click()

            await expect(log.addFilterMenu.getByRole('menuitem')).toHaveText(fields)
        })
    }

    test('filters survive a reload', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        const popover = await log.openAddFilter('Partition')
        await popover.getByRole('spinbutton', { name: 'Partition' }).fill('1')
        await page.keyboard.press('Escape')
        await expect(log.rows).toHaveCount(1)

        await page.reload()

        await expect(log.chips).toHaveText(['Partition: 1'])
        await expect(log.rows).toHaveCount(1)
    })

    test('every place of the log has its own filter', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        const popover = await log.openAddFilter('Partition')
        await popover.getByRole('spinbutton', { name: 'Partition' }).fill('1')
        await page.keyboard.press('Escape')
        await expect(log.chips).toHaveText(['Partition: 1'])

        await page.goto('/dashboard/kafka/service/Kafka%20World/topics/mokapi.shop.products')
        await expect(log.rows).toHaveCount(8)
        await expect(log.chips).toHaveCount(0)

        await page.goto('/dashboard/kafka/service/Kafka%20World/clients/consumer-1')
        await expect(log.rows).toHaveCount(4)
        await expect(log.chips).toHaveCount(0)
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
        await expect(log.rows).toHaveCount(13)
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
        await expect(log.rows).toHaveCount(13)
    })
})

test.describe('Kafka message log: rows', () => {
    test('the log of all clusters names the cluster of each message, the log of one cluster does not', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(allClustersLog)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Message', 'Cluster'])
        await expect(log.cellOf(log.row(newId(1)), 'service')).toHaveText('Kafka World')

        await page.goto(serviceLog)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Message'])
    })

    test('a rejected message shows its reason in the row, the others their value', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await expect(log.reason(log.row(rejected))).toHaveText('Rejected: unknown topic mokapi.shop.payments')
        await expect(log.detail(log.row(rejected))).toHaveCount(0)
        await expect(log.entry(log.row(rejected))).toContainText('PAY-1001')
        await expect(log.detail(log.row(newId(1)))).toContainText('"id":"GGOEWXXX0829"')
        await expect(log.reason(log.row(newId(1)))).toHaveCount(0)
    })

    test('Only failed leaves the rejected message and shows the number', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await expect(log.onlyFailed).toHaveText('Only failed 1')

        await log.onlyFailed.click()

        await expect(log.onlyFailed).toHaveAttribute('aria-pressed', 'true')
        await expect(log.rows).toHaveCount(1)
        await expect(log.row(rejected)).toHaveCount(1)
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
        await expect(log.rows).toHaveCount(13)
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

    // the widths of the log below which something changes
    for (const width of [860, 859, 760, 759, 560, 360, 359]) {
        test(`a log of ${width} px`, async ({ page }) => {
            const { log } = useMessageLog(page)
            await page.setViewportSize({ width: 1400, height: 900 })
            await patchLongTexts(page)
            await page.goto(allClustersLog)
            await expect(log.rows).toHaveCount(13)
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
        })
    }

    test('where the panel covers the log, Messages leads back to the same position and row', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.setViewportSize({ width: 1024, height: 420 })
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(13)
        const row = log.row(newId(3))
        await row.scrollIntoViewIfNeeded()
        const scrolled = await dashboardView(page).evaluate(el => el.scrollTop)
        expect(scrolled).toBeGreaterThan(0)

        await log.time(row).click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.table).toBeHidden()
        await expect(log.onlyFailed).toBeHidden()
        expect(await dashboardView(page).evaluate(el => el.scrollTop)).toBe(0)

        await log.panel.element.getByRole('button', { name: 'Messages' }).click()

        await expect(log.panel.element).toHaveCount(0)
        await expect.poll(() => dashboardView(page).evaluate(el => el.scrollTop)).toBe(scrolled)
        await expect(log.entry(row)).toBeFocused()
    })

    test('the keyboard opens a row, moves with the arrow keys and closes with Escape', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(13)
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
        await expect(log.rows).toHaveCount(1)
        await expect(log.entry(log.rows.first())).toHaveAccessibleDescription('Rejected: unknown topic mokapi.shop.payments')
    })

    test('a live update keeps selection, picked tab and scroll position', async ({ page }) => {
        const { log } = useMessageLog(page)
        const events = await serveArrivingMessage(page)
        await page.setViewportSize({ width: 1400, height: 420 })
        await page.clock.install()
        await page.goto(`${serviceLog}?refresh=1`)
        await expect(log.rows).toHaveCount(13)
        await log.time(log.row(newId(3))).click()
        await log.panel.tab('Headers').click()
        // only now: Vue ignores a click on an element rendered while the clock is frozen
        await pauseClock(page)
        await dashboardView(page).evaluate(el => { el.scrollTop = 150 })
        const before = (await boxOf(log.row(newId(3)))).y

        events.arrive()
        await page.clock.runFor(1000)

        await expect(log.rows).toHaveCount(14)
        await expect(log.panel.tab('Headers')).toHaveAttribute('aria-selected', 'true')
        await expect(log.row(newId(3))).toHaveAttribute('aria-selected', 'true')
        expect(Math.abs((await boxOf(log.row(newId(3)))).y - before)).toBeLessThanOrEqual(2)
    })
})
