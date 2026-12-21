import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { WebsocketRequestLogModel } from '../../models/websocket'
import { useWebsocketRequests } from '../../components/websocket'
import { pauseClock } from '../../helpers/clock'
import { formatDateTime } from '../../helpers/format'

// The connection events of client b4788220 (c1) in the WebSocket mock (e2e/mocks/websocket.ts), in
// the order of the log: it connects to /chats/1234 and closes the connection, with Event Handlers.
// Client 67bab4de (c0) has one connect event on /chats/general, a path that is not configured.
const connect = '9ab700fa-0002-4c32-9c53-8cd3926dacc4'
const connectTime = '2026-02-13T09:52:20.000000+01:00'
const close = '9ab700fa-0003-4c32-9c53-8cd3926dacc4'

const service = 'WebSocket Chat API'
const servicePath = encodeURIComponent(service)
const client1 = 'b4788220-b169-483c-8406-498fbeb482fd'
const client1Address = '127.0.0.1:53298'
const clientPath = (id: string) => `/dashboard/websocket/service/${servicePath}/clients/${id}`
const client = clientPath(client1)

function useRequestLog(page: Page) {
    return { ...layoutLocators(page), log: new WebsocketRequestLogModel(page), view: page.getByRole('main') }
}

test.describe('WebSocket connection request log', () => {
    test.use({ layout: 'new' })

    test.describe('detail panel', () => {
        test('a click on a Connect row opens the panel with the head and highlights the row', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(client)
            await expect(log.rows).toHaveCount(2)
            await expect(log.panel.element).toHaveCount(0)

            await log.time(log.row(connect)).click()

            const panel = log.panel.element
            await expect(panel).toBeVisible()
            await expect(log.selectedRow).toHaveCount(1)
            await expect(log.selectedRow.locator(`a[href$="/events/${connect}"]`)).toHaveCount(1)
            await expect(page).toHaveURL(new RegExp(`/clients/${client1}\\?request=${connect}$`))
            await expect(panel.getByLabel('Type', { exact: true })).toHaveText('Connect')
            await expect(panel.getByLabel('Type', { exact: true })).toHaveClass(/badge operation connect/)
            await expect(panel.getByLabel('Time', { exact: true })).toHaveText(formatDateTime(connectTime))
        })

        test('a click on the type of a row selects it instead of leaving the client', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(client)

            await log.row(close).getByRole('link').first().click()

            await expect(log.panel.element).toBeVisible()
            await expect(page).toHaveURL(new RegExp(`\\?request=${close}$`))
        })

        test('Full details replaces the client tab with a plain click', async ({ page }) => {
            const { tabs, log, view } = useRequestLog(page)
            await page.goto(client)
            await log.time(log.row(connect)).click()

            await log.panel.fullDetails.click()

            await expect(tabs).toHaveText(['Websocket Event'])
            await expect(page).toHaveURL(new RegExp(`/events/${connect}$`))
            await expect(view.getByLabel('Type', { exact: true })).toHaveText('Connect')
        })

        test('the full view opens from a row with the helper', async ({ page }) => {
            const { log, view } = useRequestLog(page)
            await page.goto(client)

            await useWebsocketRequests(page).openFullView(log.time(log.row(close)))

            await expect(view.getByLabel('Type', { exact: true })).toHaveText('Close')
        })

    })

    // The badge has white text, so without a background of its own it disappears on the light page.
    test.describe('light theme', () => {
        const transparent = 'rgba(0, 0, 0, 0)'

        test.beforeEach(async ({ page }) => {
            await page.addInitScript(() => localStorage.setItem('theme', 'light'))
        })

        test('the Close badge of a row has a background that differs from the row', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(client)
            await expect(log.rows).toHaveCount(2)

            const badge = log.row(close).locator('.badge.operation')
            const rowBackground = await log.row(close).evaluate(e => getComputedStyle(e).backgroundColor)
            await expect(badge).toHaveText('Close')
            await expect(badge).not.toHaveCSS('background-color', transparent)
            await expect(badge).not.toHaveCSS('background-color', rowBackground)
        })

        test('the Close badge of the detail panel has a background', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(client)
            await log.time(log.row(close)).click()

            const badge = log.panel.element.getByLabel('Type', { exact: true })
            await expect(badge).toHaveText('Close')
            await expect(badge).not.toHaveCSS('background-color', transparent)
        })

        test('the Connect badge has a background', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(client)

            await expect(log.row(connect).locator('.badge.operation')).not.toHaveCSS('background-color', transparent)
        })
    })

    test.describe('Pause', () => {
        // A connection event of client b4788220, served on top of the request log once `arrive()` was called.
        const arrivingRequest = {
            id: '9ab700fa-0099-4c32-9c53-8cd3926dacc4',
            traits: { namespace: 'websocket', name: service, channel: '/chats/1234', type: 'connection', clientId: client1 },
            time: '2026-02-13T10:00:00+01:00',
            data: {
                type: 'connect',
                channel: '/chats/1234',
                client: { id: client1, query: {}, header: {}, address: client1Address, server: 'localhost:8080' },
                api: service,
            }
        }

        async function serveArrivingRequest(page: Page) {
            let arrived = false
            let loads = 0
            await page.route('**/api/events?*', async route => {
                // only the request log is served here, the message log of the client view loads as it is
                if (new URL(route.request().url()).searchParams.get('traits[type]') !== 'connection') {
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
            await expect(log.rows).toHaveCount(2)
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
            await expect(log.rows).toHaveCount(2)
        })
    })
})
