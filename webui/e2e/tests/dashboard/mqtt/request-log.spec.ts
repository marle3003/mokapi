import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { MqttRequestLogModel } from '../../models/mqtt'
import { useMqttRequests } from '../../components/mqtt'
import { useRequestView } from '../../components/request-view'
import { pauseClock } from '../../helpers/clock'
import { formatDateTime } from '../../helpers/format'

// The request events of client 'mqtt-client-2' in the MQTT mock (e2e/mocks/mqtt.ts), in the order of
// the log. They share one time.
const time = '2026-02-14T09:49:25.482366+01:00'
const connect = '93834ead-6c61-47eb-8068-c269fb3f606b'
const subscribe = '8897df7c-c3bb-4e57-8bbe-ef5a1f71d978'
const disconnect = '469a585e-9254-4c05-bbb6-3369fde147a9'

const cluster = 'MQTT Temperature Sensor API'
const client = `/dashboard/mqtt/service/${encodeURIComponent(cluster)}/clients/mqtt-client-2`

function useRequestLog(page: Page) {
    return { ...layoutLocators(page), log: new MqttRequestLogModel(page), view: useRequestView(page) }
}

test.describe('MQTT request log', () => {
    test.use({ layout: 'new' })

    test.describe('detail panel', () => {
        test('a click on a row opens the panel with the head and highlights the row', async ({ page }) => {
            const { log, view } = useRequestLog(page)
            await page.goto(client)
            await expect(log.rows).toHaveCount(3)
            await expect(log.panel.element).toHaveCount(0)

            await log.time(log.row(connect)).click()

            const panel = log.panel.element
            await expect(panel).toBeVisible()
            await expect(log.selectedRow).toHaveCount(1)
            await expect(log.selectedRow.locator(`a[href$="/requests/${connect}"]`)).toHaveCount(1)
            await expect(page).toHaveURL(new RegExp(`/clients/mqtt-client-2\\?request=${connect}$`))
            await expect(view.field(panel, 'Type')).toHaveText('Connect')
            await expect(view.field(panel, 'Time')).toHaveText(formatDateTime(time))
        })

        test('a click on the type of a row selects it instead of leaving the client', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(client)

            await log.row(subscribe).getByRole('link').first().click()

            await expect(log.panel.element).toBeVisible()
            await expect(page).toHaveURL(new RegExp(`\\?request=${subscribe}$`))
        })

        test('the row link keeps the address of the full request view', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(client)

            await expect(log.row(connect).getByRole('link').first()).toHaveAttribute('href', `/dashboard/mqtt/service/${encodeURIComponent(cluster)}/requests/${connect}`)
        })

        test('has the sub tabs Request and Response, Request is selected', async ({ page }) => {
            const { log, view } = useRequestLog(page)
            await page.goto(client)
            await log.time(log.row(connect)).click()

            await expect(log.panel.tabs).toHaveText(['Request', 'Response'])
            await expect(log.panel.tab('Request')).toHaveAttribute('aria-selected', 'true')
            await expect(view.field(log.panel.content, 'Clean Session')).toHaveText('true')
            await expect(view.field(log.panel.content, 'Keep Alive')).toHaveText('60')

            await log.panel.tab('Response').click()
            await expect(log.panel.tab('Response')).toHaveAttribute('aria-selected', 'true')
            await expect(view.field(log.panel.content, 'Reason')).toHaveText('Success')
            await expect(view.field(log.panel.content, 'Session Present')).toHaveText('false')
        })

        test('a request without a response has only the Request tab', async ({ page }) => {
            const { log, view } = useRequestLog(page)
            await page.goto(client)

            await log.time(log.row(disconnect)).click()

            await expect(view.field(log.panel.element, 'Type')).toHaveText('Disconnect')
            await expect(log.panel.tabs).toHaveText(['Request'])
            await expect(view.field(log.panel.content, 'Reason')).toHaveText('0 (Normal disconnection)')
        })

        test('Open as tab replaces the client tab with a plain click', async ({ page }) => {
            const { tabs, log, view } = useRequestLog(page)
            await page.goto(client)
            await log.time(log.row(connect)).click()

            await log.panel.openAsTab.click()

            await expect(tabs).toHaveText(['MQTT Request'])
            await expect(page).toHaveURL(new RegExp(`/requests/${connect}$`))
            await expect(view.field(view.head, 'Type')).toHaveText('Connect')
        })

        test('the full view opens from a row with the helper', async ({ page }) => {
            const { log, view } = useRequestLog(page)
            await page.goto(client)

            await useMqttRequests(page).openFullView(log.time(log.row(subscribe)))

            await expect(view.field(view.head, 'Type')).toHaveText('Subscribe')
        })

        test('a request that is gone shows the not found state in the panel', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(`${client}?request=00000000-0000-4000-8000-000000000000`)

            await expect(log.panel.element.getByRole('heading', { name: 'MQTT request not found' })).toBeVisible()
            await expect(log.rows).toHaveCount(3)
        })
    })

    test.describe('Pause', () => {
        // A request of mqtt-client-2, served on top of the request log once `arrive()` was called.
        const arrivingRequest = {
            id: '469a585e-9254-4c05-bbb6-3369fde14999',
            traits: { namespace: 'mqtt', name: cluster, type: 'request', clientId: 'mqtt-client-2' },
            time: '2026-02-14T10:00:00+01:00',
            data: { type: 8, request: { messageId: 5, topics: [{ name: 'home/#', qos: 0 }] }, response: { reasonCodes: [0] } }
        }

        async function serveArrivingRequest(page: Page) {
            let arrived = false
            let loads = 0
            await page.route('**/api/events?*', async route => {
                // only the request log is served here, the message log of the client view loads as it is
                if (new URL(route.request().url()).searchParams.get('traits[type]') !== 'request') {
                    return route.fallback()
                }
                loads++
                const response = await route.fetch()
                if (!arrived) {
                    return route.fulfill({ response })
                }
                const body = await response.json()
                return route.fulfill({ response, json: { ...body, items: [arrivingRequest, ...body.items], total: body.total + 1 } })
            })
            return { arrive: () => { arrived = true }, loads: () => loads }
        }

        // The log reloads every second (?refresh=1). The clock stays paused after the page has loaded,
        // so only runFor() lets a reload happen.
        async function openRefreshingLog(page: Page) {
            const { log } = useRequestLog(page)
            const events = await serveArrivingRequest(page)
            await page.clock.install()
            await page.goto(`${client}?refresh=1`)
            await expect(log.rows).toHaveCount(3)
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
            await expect(log.rows).toHaveCount(3)
        })
    })
})

// The requests of mqtt-client-1 that Mokapi refused (CONNECT with a wrong will) or ended (a packet
// above maximumPacketSize, DISCONNECT with reason 149).
test.describe('MQTT request log: errors', () => {
    test.use({ layout: 'new' })
    const rejectedConnect = '5d2c8f0e-7a41-4c36-b1d4-2e9a6f3c0b11'
    const tooLarge = '5d2c8f0e-7a41-4c36-b1d4-2e9a6f3c0b12'
    const client1 = `/dashboard/mqtt/service/${encodeURIComponent(cluster)}/clients/mqtt-client-1`

    test('the rows show why the connection was refused or ended', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(client1)

        await expect(log.rows).toHaveCount(2)
        await expect(log.row(rejectedConnect)).toContainText("will topic 'home/other' does not match lastWill topic 'sensors/status'")
        await expect(log.row(tooLarge)).toContainText('149 (Packet too large)')
        await expect(log.row(tooLarge)).toContainText('packet size 2048 exceeds maximumPacketSize 1200')
    })

    test('the Response tab of a refused CONNECT shows the reason code and the error', async ({ page }) => {
        const { log, view } = useRequestLog(page)
        await page.goto(client1)
        await log.time(log.row(rejectedConnect)).click()

        await log.panel.tab('Response').click()

        await expect(view.field(log.panel.content, 'Reason Code')).toHaveText('144')
        await expect(view.field(log.panel.content, 'Error')).toHaveText("will topic 'home/other' does not match lastWill topic 'sensors/status' of server Broker")
    })

    test('a DISCONNECT of the server shows the reason and the error', async ({ page }) => {
        const { log, view } = useRequestLog(page)
        await page.goto(client1)

        await log.time(log.row(tooLarge)).click()

        await expect(view.field(log.panel.content, 'Reason')).toHaveText('149 (Packet too large)')
        await expect(view.field(log.panel.content, 'Error')).toHaveText('packet size 2048 exceeds maximumPacketSize 1200 of server Broker')
    })

    test('a request without error has no Error field', async ({ page }) => {
        const { log, view } = useRequestLog(page)
        await page.goto(client)
        await log.time(log.row(disconnect)).click()

        await expect(view.field(log.panel.content, 'Reason')).toHaveText('0 (Normal disconnection)')
        await expect(log.panel.content.getByText('Error', { exact: true })).toHaveCount(0)
    })
})
