import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { KafkaMessageLogModel, KafkaRequestLogModel } from '../../models/kafka'
import { useKafkaRequests } from '../../components/kafka'
import { useRequestView } from '../../components/request-view'
import { pauseClock } from '../../helpers/clock'

// The request events of client 'consumer' in the Kafka mock (e2e/mocks/kafka.ts) that the tests use,
// plus one request of consumer-1, a client that has messages too.
const joinGroup = { id: 'b0000000-0000-4000-8000-000000000011', time: '2025-02-13T09:50:00+01:00' }
const syncGroup = { id: 'b0000000-0000-4000-8000-000000000014', time: '2025-02-13T09:51:00+01:00' }
const consumer1Request = 'b0000000-0000-4000-8000-000000000100'
const consumer1Message = 'a0000000-0000-4000-8000-000000000001'

const client = '/dashboard/kafka/service/Kafka%20World/clients/consumer'
const clientWithMessages = '/dashboard/kafka/service/Kafka%20World/clients/consumer-1'

function useRequestLog(page: Page) {
    return { ...layoutLocators(page), log: new KafkaRequestLogModel(page), view: useRequestView(page) }
}

test.describe('Kafka request log', () => {
    test.use({ layout: 'new' })

    test.describe('detail panel', () => {
        test('a click on a row opens the panel with the head and highlights the row', async ({ page }) => {
            const { log, view } = useRequestLog(page)
            await page.goto(client)
            await expect(log.rows).toHaveCount(5)
            await expect(log.panel.element).toHaveCount(0)

            await log.time(log.row(joinGroup.id)).click()

            const panel = log.panel.element
            await expect(panel).toBeVisible()
            await expect(log.selectedRow).toHaveCount(1)
            await expect(log.selectedRow.locator(`a[href$="/requests/${joinGroup.id}"]`)).toHaveCount(1)
            await expect(page).toHaveURL(new RegExp(`/clients/consumer\\?request=${joinGroup.id}$`))
            await expect(view.field(panel, 'API Key')).toHaveText('JoinGroup (11)')
        })

        test('a click on the API key of a row selects it instead of leaving the client', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(client)

            await log.row(syncGroup.id).getByRole('link').first().click()

            await expect(log.panel.element).toBeVisible()
            await expect(page).toHaveURL(new RegExp(`\\?request=${syncGroup.id}$`))
        })

        test('Full details replaces the client tab with a plain click', async ({ page }) => {
            const { tabs, log, view } = useRequestLog(page)
            await page.goto(client)
            await log.time(log.row(joinGroup.id)).click()

            await log.panel.fullDetails.click()

            await expect(tabs).toHaveText(['Kafka Request'])
            await expect(page).toHaveURL(new RegExp(`/requests/${joinGroup.id}$`))
            await expect(view.field(view.head, 'API Key')).toHaveText('JoinGroup (11)')
        })

        test('the full view opens from a row with the helper', async ({ page }) => {
            const { log, view } = useRequestLog(page)
            await page.goto(client)

            await useKafkaRequests(page).openFullView(log.time(log.row(syncGroup.id)))

            await expect(view.field(view.head, 'API Key')).toHaveText('SyncGroup (14)')
        })
    })

    test.describe('one selection per client view', () => {
        const messages = (page: Page) => new KafkaMessageLogModel(page)

        test('selecting a request removes the selected message', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(`${clientWithMessages}?message=${consumer1Message}`)
            await expect(messages(page).panel.element).toBeVisible()

            await log.time(log.row(consumer1Request)).click()

            await expect(log.panel.element).toBeVisible()
            await expect(messages(page).panel.element).toHaveCount(0)
            await expect(page).toHaveURL(new RegExp(`\\?request=${consumer1Request}$`))
        })

        test('selecting a message removes the selected request', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(`${clientWithMessages}?request=${consumer1Request}`)
            await expect(log.panel.element).toBeVisible()

            await messages(page).time(messages(page).row(consumer1Message)).click()

            await expect(messages(page).panel.element).toBeVisible()
            await expect(log.panel.element).toHaveCount(0)
            await expect(page).toHaveURL(new RegExp(`\\?message=${consumer1Message}$`))
        })

        test('a link with both opens the message panel and drops the request without a history entry', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto('/dashboard/configs')
            await page.goto(`${clientWithMessages}?message=${consumer1Message}&request=${consumer1Request}`)

            await expect(messages(page).panel.element).toBeVisible()
            await expect(log.panel.element).toHaveCount(0)
            await expect(page).toHaveURL(new RegExp(`\\?message=${consumer1Message}$`))

            await page.goBack()
            await expect(page).toHaveURL(/\/dashboard\/configs/)
        })

        test('the arrow keys and Escape act on the open panel only', async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(`${clientWithMessages}?request=${consumer1Request}`)
            await expect(log.panel.element).toBeVisible()

            await page.keyboard.press('ArrowDown')
            await expect(page).toHaveURL(new RegExp(`\\?request=${consumer1Request}$`))
            await page.keyboard.press('Escape')

            await expect(log.panel.element).toHaveCount(0)
            await expect(messages(page).panel.element).toHaveCount(0)
            await expect(page).toHaveURL(new RegExp(`${clientWithMessages}$`))
        })
    })

    test.describe('Pause', () => {
        // A request of client consumer, served on top of the request log once `arrive()` was called.
        const arrivingRequest = {
            id: 'b0000000-0000-4000-8000-000000000999',
            traits: { namespace: 'kafka', name: 'Kafka World', type: 'request', clientId: 'consumer' },
            time: '2025-02-13T10:00:00+01:00',
            data: {
                api: 'Kafka World',
                header: { requestKey: 10, requestName: 'FindCoordinator', version: 2 },
                request: { key: 'bar', keyType: 0 },
                response: { errorCode: '', errorMessage: '', host: 'localhost', port: 9092 }
            }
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
            await expect(log.rows).toHaveCount(5)
            await pauseClock(page)
            return { log, events }
        }

        test('the Pause button is on the right, as in the message logs', async ({ page }) => {
            const { log } = await openRefreshingLog(page)

            const card = await log.log.boundingBox()
            const pause = await log.pause.boundingBox()
            expect(pause!.x).toBeGreaterThan(card!.x + card!.width / 2)
        })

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
            await expect(log.rows).toHaveCount(5)
        })
    })
})

// The Classic layout is the default of the fixture.
test.describe('Kafka request log: Classic layout', () => {
    test.use({ layout: 'classic' })

    test('a request can be selected', async ({ page }) => {
        const { log, view } = useRequestLog(page)
        await page.goto(client)
        await expect(log.rows).toHaveCount(5)

        await log.time(log.row(joinGroup.id)).click()

        await expect(log.panel.element).toBeVisible()
        await expect(view.field(log.panel.element, 'API Key')).toHaveText('JoinGroup (11)')
        await expect(log.selectedRow).toHaveCount(1)
    })

    test('the log can be paused and resumed', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(`${client}?refresh=1`)
        await expect(log.rows).toHaveCount(5)

        await log.pause.click()
        await expect(log.paused).toBeVisible()
        await log.resume.click()

        await expect(log.paused).toHaveCount(0)
        await expect(log.pause).toBeVisible()
    })
})
