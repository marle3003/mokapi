import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { MqttMessageLogModel } from '../../models/mqtt'
import { useTable } from '../../components/table'
import { pauseClock } from '../../helpers/clock'
import { formatDateTime } from '../../helpers/format'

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

// More than one page: 10 rows per page, the log has 12 messages.
async function usePageSize10(page: Page) {
    await page.addInitScript(() => localStorage.setItem('page_size', '10'))
}

test.use({ layout: 'new' })

test.describe('MQTT message log: routes', () => {
    test('the log of one cluster opens in a tab named after the cluster', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto(serviceLog)

        await expect(tabs).toHaveText([`${cluster} messages`])
        await expect(log.rows).toHaveCount(12)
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
        await expect(page.getByRole('region', { name: 'Info' }).getByLabel('Name')).toHaveText(cluster)

        await page.getByRole('tab', { name: 'Messages', exact: true }).click()

        await expect(page).toHaveURL(/#tab-messages$/)
        await expect(log.rows).toHaveCount(12)
        await expect(page.getByRole('link', { name: 'Open as tab' })).toHaveAttribute('href', new RegExp(`/dashboard/mqtt/log/${clusterPath}$`))
    })
})

test.describe('MQTT message log: embedded logs keep the panel', () => {
    const views: [string, string, number][] = [
        ['topic view', topicPath('home/livingroom/temperature'), 6],
        ['template topic view', topicPath('sensors/{sensorId}/data'), 6],
        ['topic instance view', topicPath('sensors/123/data'), 3],
        ['client view', `/dashboard/mqtt/service/${clusterPath}/clients/mqtt-client-1`, 6],
        ['MQTT page', '/dashboard/mqtt', 12],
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
        })
    }

    test('the topic view without template shows the value as the link of the row', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(topicPath('home/livingroom/temperature'))

        await expect(log.row(homeFirst).getByRole('link')).toHaveText(/^{"sensorId":"12345","temperature":30,/)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Value', 'Time'])
    })

    test('the template topic view shows the instance of each message', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(topicPath('sensors/{sensorId}/data'))

        await expect(log.table.getByRole('columnheader')).toHaveText(['Topic', 'Value', 'Time'])
        await expect(log.row(instance123First).getByRole('link')).toHaveText('sensors/123/data')
    })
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

    test('a retained message shows the retain badge', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await log.time(log.row(newId(1))).click()

        await expect(log.panel.element.getByLabel('Retain', { exact: true })).toBeVisible()
    })

    test('a click on the topic of a row selects it instead of leaving the log', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await log.row(newId(2)).getByRole('link').click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`/dashboard/mqtt/log/${clusterPath}\\?message=${newId(2)}`))
    })

    test('the row link keeps the address of the full message view', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await expect(log.row(newId(2)).getByRole('link')).toHaveAttribute('href', `/dashboard/mqtt/messages/${newId(2)}`)
    })

    test('has the sub tabs Value and Details, no Headers', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(homeFirst)).click()

        await expect(log.panel.tabs).toHaveText(['Value', 'Details'])
        await expect(log.panel.tab('Value')).toHaveAttribute('aria-selected', 'true')
        await expect(log.panel.content).toContainText('"sensorId"')

        await log.panel.tab('Details').click()
        await expect(log.panel.tab('Details')).toHaveAttribute('aria-selected', 'true')
        await expect(log.panel.content.getByLabel('Content Type', { exact: true })).toHaveText('application/json')
    })

    test('Details shows the client and the Event Handlers of the message', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(newId(4))).click()

        await log.panel.tab('Details').click()

        const client = log.panel.content.getByLabel('Client', { exact: true })
        await expect(client).toHaveText('mqtt-client-1')
        await expect(client.getByRole('link')).toHaveAttribute('href', new RegExp(`/dashboard/mqtt/service/${clusterPath}/clients/mqtt-client-1$`))
        await expect(log.panel.content.getByText('Event Handlers')).toBeVisible()
    })

    test('Details has no Event Handlers for a message without', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(homeFirst)).click()

        await log.panel.tab('Details').click()

        await expect(log.panel.content.getByText('Event Handlers')).toHaveCount(0)
    })

    test('shows the QoS of a message in the summary', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await log.time(log.row(newId(8))).click()
        await expect(log.panel.element.getByLabel('QoS', { exact: true })).toHaveText('1')

        await log.time(log.row(newId(2))).click()
        await expect(log.panel.element.getByLabel('QoS', { exact: true })).toHaveText('0')
    })

    test('Details lists the MQTT 5 properties that are set', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(newId(8))).click()

        await log.panel.tab('Details').click()

        const properties = useTable(log.panel.content.getByRole('table', { name: 'Properties' }), ['Property', 'Value'])
        await expect(properties.getByRole('row')).toHaveCount(6)
        const expected = [
            ['contentType', 'application/json'],
            ['correlationData', 'req-7'],
            ['messageExpiryInterval', '60'],
            ['payloadFormatIndicator', '1'],
            ['responseTopic', 'home/livingroom/temperature/ack'],
        ]
        for (const [i, [name, value]] of expected.entries()) {
            await expect(properties.getRow(i + 1).getCellByName('Property')).toHaveText(name)
            await expect(properties.getRow(i + 1).getCellByName('Value')).toHaveText(value)
        }
    })

    test('Details has no Properties table for a message without', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(homeFirst)).click()

        await log.panel.tab('Details').click()

        await expect(log.panel.content.getByRole('table', { name: 'Properties' })).toHaveCount(0)
    })

    test('the client of a message from a script links to the script', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(newId(6))).click()

        await log.panel.tab('Details').click()

        const client = log.panel.content.getByLabel('Client', { exact: true })
        await expect(client).toHaveText('mokapi-script')
        await expect(client.getByRole('link')).toHaveAttribute('href', /\/dashboard\/config\//)
    })

    test('Open as tab replaces the log tab with a plain click', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(newId(1))).click()

        await log.panel.openAsTab.click()

        await expect(tabs).toHaveText(['MQTT Message'])
        await expect(page).toHaveURL(new RegExp(`/dashboard/mqtt/messages/${newId(1)}$`))
    })

    test('a message that is gone shows the not found state in the panel', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(`${serviceLog}?message=00000000-0000-4000-8000-000000000000`)

        await expect(log.panel.element.getByRole('heading', { name: 'MQTT message not found' })).toBeVisible()
        await expect(log.rows).toHaveCount(12)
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
        await expect(log.rows).toHaveCount(6)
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

        await expect(log.rows).toHaveCount(6)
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
        await expect(log.rows).toHaveCount(12)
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
        await expect(log.rows).toHaveCount(12)
    })
})

// Messages Mokapi rejected because of a binding, as the REST API lists them (an error, no delivery).
// They are served on top of the log by `serveRejectedMessages`, so that the counts of the other
// tests don't change.
const rejected = {
    id: newId(98),
    traits: { namespace: 'mqtt', name: cluster, type: 'message', topic: 'home/livingroom/temperature', clientId: 'mqtt-client-1' },
    time: '2026-02-15T09:00:00+01:00',
    data: {
        topic: 'home/livingroom/temperature',
        messageId: 'TemperatureMeasurement',
        message: { value: JSON.stringify({ sensorId: '12345', temperature: 25 }) },
        clientId: 'mqtt-client-1',
        qos: 2,
        retain: false,
        error: 'qos 2 exceeds binding qos 1 of operation publishReading',
    }
}
// rejected because the payload matches no message of the topic, the log has no messageId
const rejectedWithoutMessage = {
    ...rejected,
    id: newId(97),
    time: '2026-02-15T08:59:00+01:00',
    data: { ...rejected.data, messageId: '', message: { value: 'not json' }, qos: 0, error: 'invalid message: not json' }
}

async function serveRejectedMessages(page: Page) {
    const events = [rejected, rejectedWithoutMessage]
    await page.route('**/api/events?*', async route => {
        const response = await route.fetch()
        const body = await response.json()
        return route.fulfill({ response, json: { ...body, items: [...events, ...body.items], total: body.total + events.length } })
    })
    await page.route('**/api/events/*', route => {
        const event = events.find(e => route.request().url().endsWith(`/api/events/${e.id}`))
        return event ? route.fulfill({ json: event }) : route.fallback()
    })
}

test.describe('MQTT message log: rejected messages', () => {
    test('a rejected message is marked in the list, an accepted one is not', async ({ page }) => {
        const { log } = useMessageLog(page)
        await serveRejectedMessages(page)
        await page.goto(serviceLog)

        await expect(log.rows).toHaveCount(14)
        await expect(log.row(rejected.id).getByText('Rejected', { exact: true })).toBeVisible()
        await expect(log.row(homeFirst).getByText('Rejected')).toHaveCount(0)
        await expect(log.table.getByText('Rejected', { exact: true })).toHaveCount(2)
    })

    test('the panel shows the error and the value of the rejected message', async ({ page }) => {
        const { log } = useMessageLog(page)
        await serveRejectedMessages(page)
        await page.goto(serviceLog)

        await log.time(log.row(rejected.id)).click()

        const panel = log.panel.element
        await expect(panel.getByRole('region', { name: 'Error' })).toContainText(rejected.data.error)
        await expect(log.panel.content).toContainText('"sensorId"')
    })

    test('the panel of a message without configuration shows the value as sent', async ({ page }) => {
        const { log } = useMessageLog(page)
        await serveRejectedMessages(page)
        await page.goto(serviceLog)

        await log.time(log.row(rejectedWithoutMessage.id)).click()

        await expect(log.panel.element.getByRole('region', { name: 'Error' })).toContainText('invalid message: not json')
        await expect(log.panel.content).toContainText('not json')
    })

    test('the panel of an accepted message has no error', async ({ page }) => {
        const { log } = useMessageLog(page)
        await serveRejectedMessages(page)
        await page.goto(serviceLog)

        await log.time(log.row(homeFirst)).click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.panel.element.getByRole('region', { name: 'Error' })).toHaveCount(0)
    })

    test('the full view of a rejected message shows the error', async ({ page }) => {
        await serveRejectedMessages(page)
        await page.goto(`/dashboard/mqtt/messages/${rejected.id}`)

        await expect(page.getByRole('region', { name: 'Error' })).toContainText(rejected.data.error)
    })
})
