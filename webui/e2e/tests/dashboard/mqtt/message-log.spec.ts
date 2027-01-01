import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { ServiceSidesModel } from '../../models/entry-list'
import { MqttMessageLogModel } from '../../models/mqtt'
import { pauseClock } from '../../helpers/clock'
import { formatDateTime } from '../../helpers/format'
import { patchList } from '../../helpers/log-layout'

// The twelve message events of the MQTT mock (e2e/mocks/mqtt.ts), in this order: the two original
// ones (the home topic with mqtt-client-1, the instance sensors/123/data with mqtt-client-2), then the
// ten added for the log, newId(1) to newId(10):
//   1 home c2 retained, 2 sensors/456 c1, 3 sensors/123 c1, 4 home c1 with Event Handlers,
//   5 sensors/456 c2, 6 home from a script (mokapi-script), 7 sensors/123 c2, 8 home c1,
//   9 sensors/456 c1, 10 home c2.
// home/livingroom/temperature has 6 messages, the template sensors/{sensorId}/data 6 (3 per instance).
const newId = (n: number) => `3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a${n.toString(16).padStart(2, '0')}`
const homeFirst = '9f8bd24d-1480-4d2d-a1b4-f022aeddeaf8'
const instance123First = '0d39cc83-2eda-4b36-9645-107186ae401d'

const cluster = 'MQTT Temperature Sensor API'
const clusterPath = encodeURIComponent(cluster)
const serviceLog = `/dashboard/mqtt/log/${clusterPath}`
const allClustersLog = '/dashboard/mqtt/log'
const topicPath = (name: string) => `/dashboard/mqtt/service/${clusterPath}/topics/${encodeURIComponent(name)}`

function useMessageLog(page: Page) {
    return { ...layoutLocators(page), log: new MqttMessageLogModel(page) }
}

// More than one page: 10 rows per page, the log has 13 messages.
async function usePageSize10(page: Page) {
    await page.addInitScript(() => localStorage.setItem('page_size', '10'))
}

test.describe('MQTT message log: routes', () => {
    test('the log of one cluster opens in a tab named after the cluster', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto(serviceLog)

        await expect(tabs).toHaveText([`${cluster} messages`])
        await expect(log.rows).toHaveCount(13)
        await expect(log.row(homeFirst)).toHaveCount(1)
    })

    test('the log of all clusters shows the messages of every cluster', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await usePageSize10(page)
        await page.goto(allClustersLog)

        await expect(tabs).toHaveText(['Messages'])
        await expect(log.rows).toHaveCount(10)
        await expect(log.row(homeFirst)).toHaveCount(1)
    })
})

test.describe('MQTT message log: breadcrumb', () => {
    test('the log of all services shows MQTT and Messages as breadcrumb', async ({ page }) => {
        const { breadcrumb } = useMessageLog(page)
        await page.goto(allClustersLog)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['MQTT', 'Messages'])
        await expect(breadcrumb.getByRole('link', { name: 'MQTT' })).toHaveAttribute('href', '/dashboard/mqtt')
        await expect(breadcrumb.getByRole('link', { name: 'Messages' })).toHaveCount(0)
    })
})

test.describe('MQTT message log: Messages sub tab', () => {
    test('shows the log of the cluster and a link to open it as a tab', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(`/dashboard/mqtt/service/${clusterPath}`)
        await expect(page.getByRole('region', { name: 'Service header' }).getByTestId('service-name')).toHaveText(cluster)

        await page.getByRole('tab', { name: 'Messages', exact: true }).click()

        await expect(page).toHaveURL(/#tab-messages$/)
        await expect(log.rows).toHaveCount(13)
        await expect(page.getByRole('link', { name: 'Open as tab' })).toHaveAttribute('href', new RegExp(`/dashboard/mqtt/log/${clusterPath}$`))
    })
})

// The log of a topic opens the log of the cluster on the left, filtered by the topic, and the message on the right (spec
// dashboard-list-detail-layout, part 2). The generic behavior of the frame is tested in `http/log-detail.spec.ts`.
test.describe('MQTT message log: from a topic', () => {
    test.use({ viewport: { width: 1400, height: 900 } })

    const topics: [string, string, number][] = [
        ['topic', 'home/livingroom/temperature', 6],
        ['template of topics', 'sensors/{sensorId}/data', 7],
        ['instance of a template', 'sensors/123/data', 3],
    ]

    for (const [name, topic, count] of topics) {
        test(`a click on a row of the ${name} opens the log on the left, filtered by it, and the message on the right`, async ({ page }) => {
            const { log } = useMessageLog(page)
            const sides = new ServiceSidesModel(page, cluster)
            await page.goto(topicPath(topic))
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

    test('keeps the sub tab of the topic on the way there and back, Escape shows the topic', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(`${topicPath('sensors/123/data')}#tab-messages`)
        await expect(log.rows).toHaveCount(3)

        await log.time(log.rows.first()).click()
        await expect(page).toHaveURL(/\?message=[^#]+#tab-messages$/)
        await page.keyboard.press('Escape')

        await expect(page).toHaveURL(/\/topics\/sensors%2F123%2Fdata#tab-messages$/)
        await expect(log.rows).toHaveCount(3)
        await expect(log.panel.element).toHaveCount(0)
    })

    test('x shows the log of the whole cluster, the message stays', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(topicPath('home/livingroom/temperature'))
        await log.time(log.rows.first()).click()
        const id = await log.selectedRow.getAttribute('data-event-id')

        await log.removeEntry.click()

        await expect(page).toHaveURL(new RegExp(`/service/${clusterPath}\\?message=${id}#tab-messages$`))
        await expect(log.entryChip).toHaveCount(0)
        await expect(log.rows).toHaveCount(13)
        await expect(log.panel.element).toBeVisible()
    })
})

test.describe('MQTT message log: embedded logs keep the panel', () => {
    // wide enough for the panel beside a log that is inside a card of its view
    test.use({ viewport: { width: 1400, height: 900 } })

    // the logs of a client and of the MQTT page are not in the frame of a service: the panel is beside them
    const views: [string, string, number][] = [
        ['client view', `/dashboard/mqtt/service/${clusterPath}/clients/mqtt-client-1`, 7],
        ['MQTT page', '/dashboard/mqtt', 13],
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
})

test.describe('MQTT message log: detail panel', () => {
    test('a click on a row opens the panel with the summary and highlights the row', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await expect(log.panel.element).toHaveCount(0)

        await log.time(log.row(newId(2))).click()

        const panel = log.panel.element
        await expect(panel).toBeVisible()
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.selectedRow.locator(`a[href$="/messages/${newId(2)}"]`)).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`/dashboard/mqtt/log/${clusterPath}\\?message=${newId(2)}`))
        await expect(panel.getByLabel('Topic', { exact: true })).toHaveText('sensors/456/data')
        await expect(panel.getByLabel('Topic', { exact: true })).toHaveAttribute('href', new RegExp(`/dashboard/mqtt/service/${clusterPath}/topics/sensors%2F%7BsensorId%7D%2Fdata$`))
        await expect(panel.getByLabel('Time', { exact: true })).toHaveText(formatDateTime('2026-02-15T08:01:00+01:00'))
        await expect(panel.getByLabel('Retain', { exact: true })).toHaveCount(0)
    })

    test('a click on the topic of a row selects it instead of leaving the log', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await log.row(newId(2)).getByRole('link').click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`/dashboard/mqtt/log/${clusterPath}\\?message=${newId(2)}`))
    })

    test('Full details replaces the log tab with a plain click', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(newId(1))).click()

        await log.panel.fullDetails.click()

        await expect(tabs).toHaveText(['MQTT Message'])
        await expect(page).toHaveURL(new RegExp(`/dashboard/mqtt/messages/${newId(1)}$`))
    })

})

test.describe('MQTT message log: filter chips', () => {
    test('a filter added through Add filter becomes a chip and filters the log', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Client')
        await popover.getByRole('textbox', { name: 'Client' }).fill('mqtt-client-1')
        await page.keyboard.press('Escape')

        await expect(popover).toHaveCount(0)
        await expect(log.chips).toHaveText(['Client: mqtt-client-1'])
        await expect(log.rows).toHaveCount(7)
        await expect(log.row(homeFirst)).toHaveCount(1)
    })

    test('the topic filter matches the topic of the messages', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Topic')
        await popover.getByRole('combobox', { name: 'Topic' }).fill('home/livingroom/temperature')
        await page.keyboard.press('Escape')

        await expect(log.chips).toHaveText(['Topic: home/livingroom/temperature'])
        await expect(log.rows).toHaveCount(6)
    })

    test('the topic filter with the name of a template matches all its instances', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Topic')
        await popover.getByRole('combobox', { name: 'Topic' }).fill('sensors/{sensorId}/data')
        await page.keyboard.press('Escape')

        await expect(log.rows).toHaveCount(7)
        await expect(log.row(instance123First)).toHaveCount(1)
        await expect(log.row(newId(2))).toHaveCount(1)
    })

    test('the client filter finds the messages of a script', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Client')
        await popover.getByRole('textbox', { name: 'Client' }).fill('mokapi-script')
        await page.keyboard.press('Escape')

        await expect(log.rows).toHaveCount(1)
        await expect(log.row(newId(6))).toHaveCount(1)
    })

    const offered: [string, string, string[]][] = [
        ['the log of all clusters', allClustersLog, ['Cluster', 'Topic', 'Client']],
        ['the log of a cluster', serviceLog, ['Topic', 'Client']],
        ['a topic', topicPath('home/livingroom/temperature'), ['Client']],
        ['a template topic', topicPath('sensors/{sensorId}/data'), ['Client']],
        ['a client', `/dashboard/mqtt/service/${clusterPath}/clients/mqtt-client-1`, ['Topic']],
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
})

// A message of the MQTT cluster, served on top of the log once `arrive()` was called.
const arrivingMessage = {
    id: newId(99),
    traits: { namespace: 'mqtt', name: cluster, type: 'message', topic: 'home/livingroom/temperature', clientId: 'mqtt-client-1' },
    time: '2026-02-15T09:30:00+01:00',
    data: {
        topic: 'home/livingroom/temperature',
        messageId: 'TemperatureMeasurement',
        message: { value: JSON.stringify({ sensorId: '12345', temperature: 25 }) },
        clientId: 'mqtt-client-1',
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

test.describe('MQTT message log: Pause', () => {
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

// A failure that is not a validation error: the second message of the log is turned into one rejected by its
// binding, in the list and as the single event the panel loads. The message of the mock that its schema
// rejected is newId(11).
const rejected = newId(1)
const reason = 'qos 2 exceeds binding qos 1 of operation publishReading'

async function patchRejected(page: Page) {
    const reject = (event: ServiceEvent) => {
        if (event.id === rejected) {
            event.failure = { status: 'Rejected', reason }
        }
    }
    await patchList(page, items => items.forEach(reject))
    await page.route(`**/api/events/${rejected}`, async route => {
        const event = await (await route.fetch()).json()
        reject(event)
        await route.fulfill({ json: event })
    })
}

test.describe('MQTT message log: validation errors', () => {
    test('a message rejected by its schema shows the violation in its row, the panel and the full view', async ({ page }) => {
        const { log } = useMessageLog(page)
        const invalid = newId(11)
        await page.goto(serviceLog)
        await expect(log.reason(log.row(invalid))).toHaveText('Rejected: /temp: invalid type, expected number but got string (+1 more)')

        await log.time(log.row(invalid)).click()

        await test.step('the panel opens on Errors, the box says how many there are', async () => {
            await expect(log.panel.element.locator('.problem-why')).toContainText('2 validation errors')
            await expect(log.panel.tabs).toHaveText(['Value', 'Details', /^\s*Errors\s*2\s*$/])
            await expect(log.panel.element.getByRole('tab', { name: 'Errors' })).toHaveAttribute('aria-selected', 'true')
            const table = log.panel.content.getByRole('table', { name: 'Validation errors' })
            await expect(table.getByRole('row')).toHaveCount(3)
            await expect(table.getByRole('row').nth(1)).toContainText('/temp')
        })

        await log.panel.fullDetails.click()

        await test.step('the full view shows the same table', async () => {
            const errors = page.getByRole('region', { name: '2 validation errors' })
            await expect(errors.getByRole('table', { name: 'Validation errors' }).getByRole('row')).toHaveCount(3)
            await expect(errors).toContainText("string 'yesterday' does not match format 'date-time'")
        })
    })
})

test.describe('MQTT message log: rows', () => {
    test('the log of all clusters names the cluster of each message, the log of one cluster does not', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(allClustersLog)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Message', 'Cluster'])
        await expect(log.cellOf(log.row(homeFirst), 'service')).toHaveText(cluster)

        await page.goto(serviceLog)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Message'])
    })

    test('a rejected message shows its reason in the row and on top of the panel', async ({ page }) => {
        const { log } = useMessageLog(page)
        await patchRejected(page)
        await page.goto(serviceLog)

        await expect(log.entry(log.row(rejected))).toHaveText('home/livingroom/temperature')
        await expect(log.reason(log.row(rejected))).toHaveText(`Rejected: ${reason}`)
        await expect(log.detail(log.row(rejected))).toHaveCount(0)
        await expect(log.detail(log.row(homeFirst))).toContainText('"sensorId":"12345"')

        await log.time(log.row(rejected)).click()

        await expect(log.panel.element.locator('.problem-why')).toContainText(reason)
        await expect(log.panel.content).toContainText('"sensorId"')
    })
})
