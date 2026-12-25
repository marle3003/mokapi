import { test, expect } from '../models/fixture-dashboard'
import type { Locator, Page } from '@playwright/test'
import { badgeLineCount } from '../helpers/table'

// Elements whose right edge is beyond the viewport and that no ancestor scrolls (like the docs
// readability spec), so the failure message names the cause.
const overflowing = (page: Page) => page.evaluate(() => {
    const viewport = document.documentElement.clientWidth
    const scrolls = (el: Element) => ['auto', 'scroll', 'hidden', 'clip'].includes(getComputedStyle(el).overflowX)
    const wide = new Set<Element>()
    for (const el of Array.from(document.querySelectorAll('body *'))) {
        const rect = el.getBoundingClientRect()
        if (rect.width === 0 || rect.right <= viewport + 1) continue
        // a fixed element doesn't make the page scroll
        if (getComputedStyle(el).position === 'fixed') continue
        let clipped = false
        for (let p = el.parentElement; p && p !== document.documentElement; p = p.parentElement) {
            if (scrolls(p)) { clipped = true; break }
        }
        if (!clipped) wide.add(el)
    }
    // only the outermost element of each overflowing branch, not its thead, rows and cells
    const sticksOut = Array.from(wide).filter(el => !el.parentElement || !wide.has(el.parentElement)).map(el => {
        const rect = el.getBoundingClientRect()
        const cls = (el.getAttribute('class') ?? '').trim().split(/\s+/).filter(Boolean).join('.')
        const label = el.getAttribute('aria-labelledby') ?? el.getAttribute('data-testid')
        return `${el.tagName.toLowerCase()}${cls ? '.' + cls : ''}${label ? `[${label}]` : ''} width=${Math.round(rect.width)} right=${Math.round(rect.right)}`
    })
    return { viewport, scrollWidth: document.documentElement.scrollWidth, sticksOut: sticksOut.slice(0, 8) }
})

// `ready` is content that arrives with the data (a protocol tile, a table's first data row), so the
// check doesn't pass on the empty page
type View = { name: string, path: string, ready: (page: Page) => Locator }
const firstRow = (page: Page) => page.getByRole('main').getByRole('table').first().getByRole('row').nth(1)
const regionOf = (name: string) => (page: Page) => page.getByRole('region', { name })
const view = (name: string, path: string, ready: View['ready'] = firstRow): View => ({ name, path, ready })
// the tabs of a service or a topic: one view for each, at `#tab-<id>`
const tabs = (name: string, path: string, ids: string[], ready?: View['ready']) => ids.map(id => view(`${name} ${id} tab`, `${path}#tab-${id}`, ready))
const tabPanel = (page: Page) => page.getByRole('tabpanel')

const petstore = '/dashboard/http/services/Swagger%20Petstore'
const kafka = '/dashboard/kafka/service/Kafka%20World'
const mqtt = '/dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API'
const websocket = '/dashboard/websocket/service/WebSocket%20Chat%20API'
const mail = '/dashboard/mail/service/Mail%20Testserver'
const ldap = '/dashboard/ldap/service/LDAP%20Testserver'

// every kind of view of the six protocols: the services with their tabs and all views below them
const pages: View[] = [
    view('overview', '/dashboard', page => page.getByRole('navigation', { name: 'Protocols' }).getByRole('link').first()),
    view('HTTP service', petstore),
    ...tabs('HTTP service', petstore, ['webhooks', 'requests', 'servers', 'configs']),
    ...tabs('HTTP streaming service', '/dashboard/http/services/Chat%20API', ['streaming']),
    view('HTTP operation', `${petstore}/paths/pet/%7BpetId%7D/get`),
    view('HTTP path', `${petstore}/paths/pet/findByStatus`),
    view('HTTP webhook', `${petstore}/webhooks/newPet/post`, regionOf('Response')),
    view('HTTP request', '/dashboard/http/requests/a5348a42-b69d-409f-8698-044d2ba845a3', regionOf('Response')),
    view('HTTP request with a trace', '/dashboard/http/requests/dd000011-0000-4000-8000-000000000011', regionOf('Trace')),
    view('HTTP request with a stream', '/dashboard/http/requests/ff000001-0000-4000-8000-000000000001', regionOf('Response')),
    view('HTTP webhook call', '/dashboard/http/requests/ee000001-0000-4000-8000-000000000001', regionOf('Response')),
    view('HTTP request log', '/dashboard/http/log'),
    view('Kafka service', kafka),
    ...tabs('Kafka service', kafka, ['messages', 'groups', 'servers', 'clients', 'configs']),
    view('Kafka topic', `${kafka}/topics/mokapi.shop.products`),
    ...tabs('Kafka topic', `${kafka}/topics/mokapi.shop.products`, ['messages', 'partitions', 'groups']),
    ...tabs('Kafka topic', `${kafka}/topics/mokapi.shop.products`, ['configs'], tabPanel),
    view('Kafka group', `${kafka}/groups/foo`),
    view('Kafka group member', `${kafka}/groups/foo/julie`, regionOf('Info')),
    view('Kafka client', `${kafka}/clients/consumer-1`),
    view('Kafka server', `${kafka}/servers/Broker`),
    view('Kafka message', '/dashboard/kafka/messages/5d549ffe-97cd-477d-8db6-27ed4963c08d', regionOf('Value')),
    view('Kafka request', `${kafka}/requests/b0000000-0000-4000-8000-000000000011`, regionOf('Response')),
    view('MQTT service', mqtt),
    ...tabs('MQTT service', mqtt, ['messages', 'servers', 'clients', 'configs']),
    view('MQTT topic', `${mqtt}/topics/sensors%2F%7BsensorId%7D%2Fdata`),
    ...tabs('MQTT topic', `${mqtt}/topics/sensors%2F%7BsensorId%7D%2Fdata`, ['messages']),
    ...tabs('MQTT topic', `${mqtt}/topics/sensors%2F%7BsensorId%7D%2Fdata`, ['config'], tabPanel),
    view('MQTT client', `${mqtt}/clients/mqtt-client-1`),
    view('MQTT server', `${mqtt}/servers/Broker`),
    view('MQTT message', '/dashboard/mqtt/messages/9f8bd24d-1480-4d2d-a1b4-f022aeddeaf8', regionOf('Value')),
    view('MQTT request', `${mqtt}/requests/93834ead-6c61-47eb-8068-c269fb3f606b`, regionOf('Request')),
    view('WebSocket service', websocket),
    ...tabs('WebSocket service', websocket, ['messages', 'servers', 'clients', 'configs']),
    view('WebSocket channel', `${websocket}/channels/%2Fchat`),
    ...tabs('WebSocket channel', `${websocket}/channels/%2Fchat`, ['messages']),
    ...tabs('WebSocket channel', `${websocket}/channels/%2Fchat`, ['config'], tabPanel),
    view('WebSocket client', `${websocket}/clients/67bab4de-e477-4afe-8696-df3102f7a8d8`),
    view('WebSocket server', `${websocket}/servers/Chat%20Server`),
    view('WebSocket message', '/dashboard/websocket/messages/0ea1241e-2468-4f58-9da0-4d0c08bdf6fb', regionOf('Value')),
    view('WebSocket event', `${websocket}/events/9ab700fa-0003-4c32-9c53-8cd3926dacc4`, regionOf('Event Handlers')),
    view('Mail service', mail),
    ...tabs('Mail service', mail, ['mails', 'servers', 'rules', 'configs']),
    ...tabs('Mail service', mail, ['settings'], tabPanel),
    view('Mailbox', `${mail}/maiboxes/bob@mokapi.io`, page => page.getByRole('table', { name: 'Mails' }).getByRole('row').nth(1)),
    view('Mail', '/dashboard/mail/mail/mails/20230223-084925.763-4196@mokapi.io', regionOf('Mail Body')),
    view('LDAP service', ldap),
    ...tabs('LDAP service', ldap, ['requests', 'servers', 'configs']),
    view('LDAP request', '/dashboard/ldap/ldap/requests/a1289b9b-aff7-4c53-92a0-808c7ce7d907', regionOf('Request')),
]

// The frame of the flat design (spec dashboard-base-design): hairlines and spacing separate header, tabs,
// tables and logs. A card is only an independent tile of the metrics grid, so a `.card` anywhere else is a
// card around something (header, tabs, tables, logs, facts) or inside another card. Dialogs aren't part of a
// view, their content lies on a layer of its own and isn't opened here. The overview has its own spec (a card
// around the problems table stays, "Overview, Timeline ... get no new layout" in the spec), so it's left out.
const cardViolations = (page: Page) => page.evaluate(() => {
    const describe = (el: Element) => `${el.tagName.toLowerCase()}.${(el.getAttribute('class') ?? '').trim().split(/\s+/).join('.')}${el.getAttribute('aria-label') ? `[${el.getAttribute('aria-label')}]` : ''}`
    const cards = Array.from(document.querySelectorAll('.card')).filter(card => !card.closest('.modal'))
    const found: string[] = []
    for (const card of cards) {
        const outer = card.parentElement?.closest('.card')
        if (outer) found.push(`${describe(card)} is inside ${describe(outer)}`)
        else if (!card.closest('.metric-grid')) found.push(`${describe(card)} is a card, not a tile of the metrics`)
    }
    return found.slice(0, 8)
})

// Each view is loaded once: it is checked for cards at the widest width, then the window gets narrower and the
// view must still fit. The steps name the check and the width, so a failure says which one broke.
const widths = [1400, 1000, 768, 700, 390]

test.describe('Dashboard views', () => {
    for (const { name, path, ready } of pages) {
        test(`${name} is flat and does not scroll horizontally`, async ({ page }) => {
            await page.setViewportSize({ width: widths[0]!, height: 800 })
            await page.goto(path)
            await expect(ready(page).first()).toBeVisible()

            if (name !== 'overview') {
                await test.step('has no card but the tiles of the metrics', async () => {
                    expect(await cardViolations(page)).toEqual([])
                })
            }

            for (const width of widths) {
                await test.step(`does not scroll horizontally at ${width}px`, async () => {
                    await page.setViewportSize({ width, height: 800 })
                    await expect.poll(async () => {
                        const result = await overflowing(page)
                        return result.scrollWidth <= result.viewport ? 'fits' : JSON.stringify(result, null, 1)
                    }, { message: `${name} at ${width}px` }).toBe('fits')
                })
            }
        })
    }
})

// The tables answer to the width of the view (container `view` of the tab, see dashboard.css), which
// is the window less the activity bar, the sidebar (overlay below 768 px) and the padding of the view.
test.describe('Columns of a table of a service view', () => {
    const http = { path: '/dashboard/http/services/Swagger%20Petstore', table: 'Paths' }
    const kafka = { path: '/dashboard/kafka/service/Kafka%20World', table: 'Topics' }
    const widths = [
        { width: 1400, view: 'wide', http: ['Path', 'Operations', 'Summary', 'Requests', 'Failed', 'Last'], kafka: ['Name', 'Summary', 'Messages', 'Last'] },
        { width: 1000, view: 'below 760 px', http: ['Path', 'Operations', 'Requests', 'Failed', 'Last'], kafka: ['Name', 'Messages', 'Last'] },
        { width: 700, view: 'below 760 px', http: ['Path', 'Operations', 'Requests', 'Failed', 'Last'], kafka: ['Name', 'Messages', 'Last'] },
        { width: 390, view: 'below 480 px', http: ['Path', 'Requests', 'Failed'], kafka: ['Name', 'Messages'] },
    ]

    for (const { width, view, ...columns } of widths) {
        for (const { path, table, key } of [{ ...http, key: 'http' as const }, { ...kafka, key: 'kafka' as const }]) {
            test(`${table} at ${width} px (view ${view}) shows ${columns[key].join(', ')}`, async ({ page }) => {
                await page.setViewportSize({ width, height: 800 })
                await page.goto(path)

                const list = page.getByRole('table', { name: table })
                await expect(list.getByRole('row').nth(1)).toBeVisible()
                await expect(list.getByRole('columnheader')).toHaveText(columns[key])
            })
        }
    }

    test('the groups of a topic keep Name, State, Members and Lag in a narrow view and fit without scrolling', async ({ page }) => {
        await page.setViewportSize({ width: 390, height: 800 })
        await page.goto(`${kafka.path}/topics/mokapi.shop.products#tab-groups`)

        const table = page.getByRole('table', { name: 'Topic Groups' })
        await expect(table.getByRole('columnheader')).toHaveText(['Name', 'State', 'Members', 'Lag'])
        // the table has its own scroll area (`table-responsive-sm`), which is empty if everything fits
        expect(await table.evaluate(el => el.parentElement!.scrollWidth - el.parentElement!.clientWidth)).toBeLessThanOrEqual(0)
    })

    test('the groups of a topic have all columns in a wide view', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(`${kafka.path}/topics/mokapi.shop.products#tab-groups`)

        await expect(page.getByRole('table', { name: 'Topic Groups' }).getByRole('columnheader'))
            .toHaveText(['Name', 'State', 'Protocol', 'Generation', 'Last Rebalancing', 'Members', 'Lag'])
    })

    test('the methods of a path stand below it where the view has no column for them', async ({ page }) => {
        await page.setViewportSize({ width: 390, height: 800 })
        await page.goto(http.path)

        const row = page.getByRole('table', { name: 'Paths' }).getByRole('row', { name: /\/pet\/\{petId\}/ })
        const methods = row.getByRole('link', { name: /^(GET|POST|DELETE)$/ })
        await expect(methods).toHaveText(['GET', 'POST', 'DELETE'])
        const path = (await row.getByRole('link', { name: '/pet/{petId}' }).boundingBox())!
        const first = (await methods.first().boundingBox())!
        expect(first.y).toBeGreaterThan(path.y + path.height - 1)
    })

    test('the methods have their column and are not repeated below the path in a wide view', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(http.path)

        const row = page.getByRole('table', { name: 'Paths' }).getByRole('row', { name: /\/pet\/\{petId\}/ })
        await expect(row.getByRole('link', { name: /^(GET|POST|DELETE)$/ })).toHaveCount(3)
        await expect(row.locator('.operations-below')).toBeHidden()
    })

    test('a long path wraps and leaves its summary in one line', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(http.path)

        const table = page.getByRole('table', { name: 'Paths' })
        const longPath = table.getByRole('row', { name: /Zorem/ })
        const lines = (cell: Locator) => cell.evaluate(el => {
            const range = document.createRange()
            range.selectNodeContents(el)
            return new Set([...range.getClientRects()].map(rect => Math.round(rect.top))).size
        })
        // "A long path example" stays in one line instead of one word per line
        expect(await lines(longPath.getByRole('cell').nth(2))).toBe(1)
    })

    for (const width of [1400, 1000, 700]) {
        test(`three methods stay in one line at ${width} px`, async ({ page }) => {
            await page.setViewportSize({ width, height: 800 })
            await page.goto(http.path)

            const operations = page.getByRole('table', { name: 'Paths' }).getByRole('row', { name: /\/pet\/\{petId\}/ }).getByRole('cell').nth(1)
            await expect(operations.getByRole('link')).toHaveCount(3)
            expect(await badgeLineCount(operations)).toBe(1)
        })
    }

    test('the time of an update in the Configs tab stays in one line', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(`${http.path}#tab-configs`)

        const update = page.getByRole('table', { name: 'Configs' }).getByRole('row').nth(1).getByRole('cell').nth(2)
        await expect(update).toHaveText(/\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}/)
        const lines = await update.evaluate(el => {
            const range = document.createRange()
            range.selectNodeContents(el)
            return new Set([...range.getClientRects()].map(rect => Math.round(rect.top))).size
        })
        expect(lines).toBe(1)
    })
})
