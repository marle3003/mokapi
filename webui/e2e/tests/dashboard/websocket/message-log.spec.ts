import type { Locator, Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { ServiceSidesModel } from '../../models/entry-list'
import { WebsocketMessageLogModel } from '../../models/websocket'
import { pauseClock } from '../../helpers/clock'
import { formatDateTime } from '../../helpers/format'
import { boxOf, expectNoHorizontalScrolling, setLogWidth } from '../../helpers/log-layout'

// The twelve message events of the WebSocket mock (e2e/mocks/websocket.ts), in the order of the log.
// "send" is a message the client sent to the server, "receive" one the server sent to the client.
//   first   /chat               c0 send    Alice
//   bob     /chat               c1 send    Bob
//   carol   /chats/1234         c1 send    Event Handlers
//   invalid /chats/1234         c1 send    no message id, validation errors, Event Handlers
//   m(5)    /chat               c0 receive Event Handlers
//   m(6)    /chat               c1 send
//   m(7)    /chats/5678         c0 send
//   m(8)    /chats/5678         c1 receive Event Handlers
//   m(9)    /chats/1234         c0 receive sent by a script (cron.js)
//   m(10)   /chats/5678         c0 send
//   m(11)   /chat               c0 send
//   m(12)   /chats/1234         c1 send
// /chat has 5 messages, the template /chats/{chatId} 7 (/chats/1234 4, /chats/5678 3), every client 6.
const m = (n: number) => `a1b2c3d4-${n.toString().padStart(4, '0')}-4d2d-a1b4-f022aeddeaf8`
const first = m(1)
const bob = '4d955c5e-030e-4b29-a762-c3be07d9b7f0'
const invalid = '0ea1241e-2468-4f58-9da0-4d0c08bdf6fb'

const client0 = '67bab4de-e477-4afe-8696-df3102f7a8d8'
const client0Address = '127.0.0.1:53211'
// a chip is cut at 40 characters
const client0Chip = 'Client: 67bab4de-e477-4afe-8696-df3102f…'
const serverAddress = 'localhost:8080'

const service = 'WebSocket Chat API'
const servicePath = encodeURIComponent(service)
const serviceLog = `/dashboard/websocket/log/${servicePath}`
const allServicesLog = '/dashboard/websocket/log'
const channelPath = (name: string) => `/dashboard/websocket/service/${servicePath}/channels/${encodeURIComponent(name)}`
const clientPath = (id: string) => `/dashboard/websocket/service/${servicePath}/clients/${id}`
const template = '/chats/{chatId}'

function useMessageLog(page: Page) {
    return { ...layoutLocators(page), log: new WebsocketMessageLogModel(page) }
}

// More than one page: 10 rows per page, the log has 12 messages.
async function usePageSize10(page: Page) {
    await page.addInitScript(() => localStorage.setItem('page_size', '10'))
}

test.describe('WebSocket message log: routes', () => {
    test('the log of one service opens in a tab named after the service', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto(serviceLog)

        await expect(tabs).toHaveText([`${service} messages`])
        await expect(log.rows).toHaveCount(12)
        await expect(log.row(first)).toHaveCount(1)
    })

    test('the log of all services shows the messages of every service', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await usePageSize10(page)
        await page.goto(allServicesLog)

        await expect(tabs).toHaveText(['Messages'])
        await expect(log.rows).toHaveCount(10)
        await expect(log.row(first)).toHaveCount(1)
    })
})

test.describe('WebSocket message log: breadcrumb', () => {
    test('the log of all services shows Websocket and Messages as breadcrumb', async ({ page }) => {
        const { breadcrumb } = useMessageLog(page)
        await page.goto(allServicesLog)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['Websocket', 'Messages'])
        await expect(breadcrumb.getByRole('link', { name: 'Websocket' })).toHaveAttribute('href', '/dashboard/websocket')
        await expect(breadcrumb.getByRole('link', { name: 'Messages' })).toHaveCount(0)
    })
})

test.describe('WebSocket message log: Messages sub tab', () => {
    test('shows the log of the service and a link to open it as a tab', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(`/dashboard/websocket/service/${servicePath}`)
        await expect(page.getByRole('region', { name: 'Service header' }).getByTestId('service-name')).toHaveText(service)

        await page.getByRole('tab', { name: 'Messages', exact: true }).click()

        await expect(page).toHaveURL(/#tab-messages$/)
        await expect(log.rows).toHaveCount(12)
        await expect(page.getByRole('link', { name: 'Open as tab' })).toHaveAttribute('href', new RegExp(`/dashboard/websocket/log/${servicePath}$`))
    })
})

// The log of a channel opens the log of the service on the left, filtered by the channel, and the message on the right (spec
// dashboard-list-detail-layout, part 2). The generic behavior of the frame is tested in `http/log-detail.spec.ts`.
test.describe('WebSocket message log: from a channel', () => {
    test.use({ viewport: { width: 1400, height: 900 } })

    const channels: [string, string, number][] = [
        ['channel', '/chat', 5],
        ['template path', template, 7],
        ['instance of a template', '/chats/1234', 4],
    ]

    for (const [name, channel, count] of channels) {
        test(`a click on a row of the ${name} opens the log on the left, filtered by it, and the message on the right`, async ({ page }) => {
            const { log } = useMessageLog(page)
            const sides = new ServiceSidesModel(page, service)
            await page.goto(channelPath(channel))
            await expect(log.rows).toHaveCount(count)
            const id = await log.rows.first().getAttribute('data-event-id')

            await log.time(log.rows.first()).click()

            await expect(page).toHaveURL(new RegExp(`/channels/.+\\?message=${id}$`))
            await expect(sides.left.getByRole('tab', { name: 'Messages', exact: true })).toHaveAttribute('aria-selected', 'true')
            await expect(log.entryChip).toHaveText(`Path: ${channel}`)
            await expect(log.rows).toHaveCount(count)
            await expect(log.selectedRow).toHaveAttribute('data-event-id', id!)
            await expect(sides.right.locator('.log-detail-panel')).toBeVisible()
            await expect(page.locator('.detail-scroll')).toBeHidden()
            await expect(log.panel.element.getByRole('button', { name: channel })).toBeVisible()
        })
    }

    test('keeps the sub tab of the channel on the way there and back, Escape shows the channel', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(`${channelPath('/chats/1234')}#tab-messages`)
        await expect(log.rows).toHaveCount(4)

        await log.time(log.rows.first()).click()
        await expect(page).toHaveURL(/\?message=[^#]+#tab-messages$/)
        await page.keyboard.press('Escape')

        await expect(page).toHaveURL(/\/channels\/%2Fchats%2F1234#tab-messages$/)
        await expect(log.rows).toHaveCount(4)
        await expect(log.panel.element).toHaveCount(0)
    })

    test('x shows the log of the whole service, the message stays', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(channelPath('/chat'))
        await log.time(log.rows.first()).click()
        const id = await log.selectedRow.getAttribute('data-event-id')

        await log.removeEntry.click()

        await expect(page).toHaveURL(new RegExp(`/service/${servicePath}\\?message=${id}#tab-messages$`))
        await expect(log.entryChip).toHaveCount(0)
        await expect(log.rows).toHaveCount(12)
        await expect(log.panel.element).toBeVisible()
    })
})

test.describe('WebSocket message log: embedded logs keep the panel', () => {
    // wide enough for the panel beside a log that is inside a card of its view
    test.use({ viewport: { width: 1400, height: 900 } })

    // the logs of a client and of the WebSocket page are not in the frame of a service: the panel is beside them
    const views: [string, string, number][] = [
        ['client view', clientPath(client0), 6],
        ['WebSocket page', '/dashboard/websocket', 12],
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

test.describe('WebSocket message log: detail panel', () => {
    test('a click on a row opens the panel with the summary and highlights the row', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await expect(log.panel.element).toHaveCount(0)

        await log.time(log.row(m(5))).click()

        const panel = log.panel.element
        await expect(panel).toBeVisible()
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.selectedRow.locator(`a[href$="/messages/${m(5)}"]`)).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`/dashboard/websocket/log/${servicePath}\\?message=${m(5)}`))
        await expect(panel.getByLabel('Path', { exact: true })).toHaveText('/chat')
        await expect(panel.getByLabel('Path', { exact: true })).toHaveAttribute('href', new RegExp(`/dashboard/websocket/service/${servicePath}/channels/%2Fchat$`))
        await expect(panel.getByLabel('Time', { exact: true })).toHaveText(formatDateTime('2026-02-13T09:51:00.000000+01:00'))
        await expect(panel.getByLabel('Invalid', { exact: true })).toHaveCount(0)
    })

    test('a click on the path of a row selects it instead of leaving the log', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await log.row(m(5)).getByRole('link').click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`/dashboard/websocket/log/${servicePath}\\?message=${m(5)}`))
    })

    test('Full details replaces the log tab with a plain click', async ({ page }) => {
        const { tabs, log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(first)).click()

        await log.panel.fullDetails.click()

        await expect(tabs).toHaveText(['Websocket Message'])
        await expect(page).toHaveURL(new RegExp(`/dashboard/websocket/messages/${first}$`))
    })
})

test.describe('WebSocket message log: validation errors in the panel', () => {
    const errorsOf = (panel: Locator, messageId: string) => panel.getByRole('table', { name: `Validation errors, ${messageId}` })

    test('the errors of every message id are open and the value can be validated against the schema', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await log.time(log.row(invalid)).click()

        await expect(log.panel.element.locator('.problem-why')).toContainText('Matches none of the 2 messages of /chats/{chatId}')
        await expect(log.panel.tabs).toHaveText(['Value', 'Details', 'Errors'])
        await expect(log.panel.tab('Errors')).toHaveAttribute('aria-selected', 'true')
        // a header row and a row per violation
        await expect(errorsOf(log.panel.content, 'ChatMessage').getByRole('row')).toHaveCount(2)
        await expect(errorsOf(log.panel.content, 'Foo').getByRole('row')).toHaveCount(3)
        await expect(log.panel.content.getByRole('button', { name: 'Schema' })).toHaveCount(2)
        await log.panel.content.getByRole('button', { name: 'Validate' }).first().click()
        const dialog = page.getByRole('dialog')
        await expect(dialog.getByRole('region', { name: 'Content' })).toContainText('{"bar": "not a number"}')
        await dialog.getByRole('button', { name: 'Close' }).click()
    })

    // Opens the Validate dialog of the invalid message's first message id with the focus on its Close button.
    async function openValidateDialog(page: Page) {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(invalid)).click()
        await log.panel.content.getByRole('button', { name: 'Validate' }).first().click()
        const dialog = page.getByRole('dialog')
        // Bootstrap ignores Escape while the dialog fades in and focuses it when the transition ends
        await expect(dialog).toBeFocused()
        await dialog.getByRole('button', { name: 'Close' }).focus()
        return { log, dialog }
    }

    test('Escape in the Validate dialog closes only the dialog', async ({ page }) => {
        const { log, dialog } = await openValidateDialog(page)

        await page.keyboard.press('Escape')

        await expect(dialog).toBeHidden()
        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`message=${invalid}`))
        await expect(page.locator('.modal-backdrop')).toHaveCount(0)
        await expect(page.locator('body')).not.toHaveClass(/modal-open/)
    })

    test('arrow keys in the Validate dialog do not select another message', async ({ page }) => {
        const { dialog } = await openValidateDialog(page)

        await page.keyboard.press('ArrowDown')
        await page.keyboard.press('ArrowUp')

        await expect(page).toHaveURL(new RegExp(`message=${invalid}`))
        await expect(dialog).toBeVisible()
    })

    test('the dialogs of the errors work again after the next row was selected', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(invalid)).click()
        await log.time(log.row(m(5))).click()
        await log.time(log.row(invalid)).click()

        await log.panel.content.getByRole('button', { name: 'Validate' }).nth(1).click()

        await expect(page.getByRole('dialog').getByRole('region', { name: 'Content' })).toContainText('{"bar": "not a number"}')
    })

    test('the Errors tab falls back to Value for a valid message', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(invalid)).click()
        await log.panel.tab('Errors').click()

        await log.time(log.row(m(5))).click()

        await expect(log.panel.tabs).toHaveText(['Value', 'Details'])
        await expect(log.panel.tab('Value')).toHaveAttribute('aria-selected', 'true')
    })
})

test.describe('WebSocket message log: full message view', () => {
    test('shows the validation errors of every message id below the header', async ({ page }) => {
        await page.goto(`/dashboard/websocket/messages/${invalid}`)

        const errors = page.getByRole('region', { name: 'Validation errors' })
        await expect(errors.getByRole('heading', { name: 'Validation errors' })).toBeVisible()
        await expect(errors).toContainText('Matches none of the 2 messages of /chats/{chatId}')
        await expect(errors.getByRole('table', { name: 'Validation errors, ChatMessage' })).toBeVisible()
        await expect(errors.getByRole('table', { name: 'Validation errors, Foo' })).toBeVisible()
    })
})

test.describe('WebSocket message log: filter chips', () => {
    test('a filter added through Add filter becomes a chip and filters the log', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Client')
        await popover.getByRole('textbox', { name: 'Client' }).fill(client0)
        await page.keyboard.press('Escape')

        await expect(popover).toHaveCount(0)
        await expect(log.chips).toHaveText([client0Chip])
        await expect(log.rows).toHaveCount(6)
        await expect(log.row(first)).toHaveCount(1)
        await expect(log.row(bob)).toHaveCount(0)
    })

    test('the path filter matches the path of the messages', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Path')
        await popover.getByRole('combobox', { name: 'Path' }).fill('/chat')
        await page.keyboard.press('Escape')

        await expect(log.chips).toHaveText(['Path: /chat'])
        await expect(log.rows).toHaveCount(5)
    })

    test('the path filter with the template matches all its instances', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Path')
        await popover.getByRole('combobox', { name: 'Path' }).fill(template)
        await page.keyboard.press('Escape')

        await expect(log.rows).toHaveCount(7)
        await expect(log.row(m(7))).toHaveCount(1)
        await expect(log.row(m(9))).toHaveCount(1)
    })

    const offered: [string, string, string[]][] = [
        ['the log of all services', allServicesLog, ['Service', 'Path', 'Client']],
        ['the log of a service', serviceLog, ['Path', 'Client']],
        ['a path', channelPath('/chat'), ['Client']],
        ['a template path', channelPath(template), ['Client']],
        ['a path instance', channelPath('/chats/1234'), ['Client']],
        ['a client', clientPath(client0), ['Path']],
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

// A message of the WebSocket service, served on top of the log once `arrive()` was called.
const arrivingMessage = {
    id: m(99),
    traits: { namespace: 'websocket', name: service, channel: '/chat', type: 'message', clientId: client0 },
    time: '2026-02-13T10:30:00+01:00',
    data: {
        channel: '/chat',
        message: { value: JSON.stringify({ userId: 'alice', username: 'Alice', text: 'Still there?' }) },
        messageId: 'ChatMessage',
        api: service,
        direction: 'send',
        client: { id: client0, address: client0Address, server: serverAddress, query: {}, header: {} },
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

test.describe('WebSocket message log: Pause', () => {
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

test.describe('WebSocket message log: rows', () => {
    test('the log of all services names the service of each message, the log of one service does not', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(allServicesLog)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Message', 'Service'])
        await expect(log.cellOf(log.row(first), 'service')).toHaveText(service)

        await page.goto(serviceLog)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Message'])
    })

    test('an entry names direction, path and client, an invalid one its reason', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.goto(serviceLog)

        await expect(log.entry(log.row(first))).toHaveAccessibleName(`send /chat ${client0Address}`)
        await expect(log.entry(log.row(m(5)))).toHaveAccessibleName(`receive /chat ${client0Address}`)
        await expect(log.entry(log.row(first)).getByTitle('sent by the client')).toHaveText('send')
        await expect(log.detail(log.row(first))).toContainText('"userId":"alice"')
        await expect(log.reason(log.row(invalid))).toContainText('Invalid message: ChatMessage: invalid type, expected object but got string')
        await expect(log.detail(log.row(invalid))).toHaveCount(0)

        await log.time(log.row(invalid)).click()

        await expect(log.panel.element.locator('.problem-why')).toContainText('Matches none of the 2 messages of /chats/{chatId}')
        await expect(log.panel.tab('Errors')).toBeVisible()
    })

    // the client address gives way first: it is cut before the path of a message loses a letter
    test('the path of a message is whole while the client address is cut, in the log on the left of a service', async ({ page }) => {
        const { log } = useMessageLog(page)
        await page.setViewportSize({ width: 1400, height: 900 })
        await page.goto(`/dashboard/websocket/service/${servicePath}#tab-messages`)
        const entry = log.entry(log.row(m(7)))

        await expect(entry.locator('.log-name')).toHaveText('/chats/5678')
        const cut = await entry.locator('.log-name').evaluate(el => {
            const range = document.createRange()
            range.selectNodeContents(el)
            return range.getBoundingClientRect().width - el.getBoundingClientRect().width
        })
        // a path that is a hair too wide for its box is cut by the ellipsis, two letters at once
        expect(cut).toBeLessThanOrEqual(0.01)
    })

    // the label is the part of the row that only this log has
    for (const width of [860, 360, 359]) {
        test(`the direction stays in front of the path in a log of ${width} px`, async ({ page }) => {
            const { log } = useMessageLog(page)
            await page.setViewportSize({ width: 1400, height: 900 })
            await page.goto(serviceLog)
            await expect(log.rows).toHaveCount(12)
            await setLogWidth(page, width)

            const entry = log.entry(log.row(m(5)))
            const label = await boxOf(entry.locator('.log-label'))
            const path = await boxOf(entry.locator('.log-name'))
            expect(label.x + label.width).toBeLessThanOrEqual(path.x)
            // the same start of the path for send and receive, but on a phone
            const sendPath = await boxOf(log.entry(log.row(first)).locator('.log-name'))
            expect(Math.abs(sendPath.x - path.x) <= 1).toBe(width >= 360)
            await expect(entry.locator('.log-sub')).toBeVisible({ visible: width >= 360 })
            await expectNoHorizontalScrolling(page)
        })
    }
})
