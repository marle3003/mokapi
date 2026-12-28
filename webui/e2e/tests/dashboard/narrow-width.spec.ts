import { test, expect } from '../models/fixture-dashboard'
import type { Locator, Page } from '@playwright/test'
import { enablePlayground } from '../helpers/playground'
import { badgeLineCount } from '../helpers/table'
import { EntryListModel, ServiceSidesModel } from '../models/entry-list'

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

// The list and the right side of a service scroll vertically, on their own, so do the results of the search, the chains of the Timeline on the left and the
// chain on the right. `overflowing` takes them for a scroll area that holds whatever sticks out, so this names the one that would
// have to scroll sideways. The view of a tab in the full width
// is left out, it scrolled as it did before (a table of its own that is wider than the view). The rows of Bootstrap reach
// 12 px out of their tab into the padding of the side, which is no scrolling.
const scrollingSideways = (page: Page) => page.evaluate(() => {
    const areas = Array.from(document.querySelectorAll('.entry-scroll, .detail-scroll, .detail-panel-place, .sides-left .log-layout, .chain-steps, .job-view .log-layout, .jobs-overview, .search-scroll'))
    return areas.filter(area => area.scrollWidth > area.clientWidth + 1).map(area => `${area.tagName.toLowerCase()}.${area.className.trim().split(/\s+/).join('.')} scrollWidth=${area.scrollWidth} clientWidth=${area.clientWidth}`)
})

// `ready` is content that arrives with the data (a protocol tile, a table's first data row), so the
// check doesn't pass on the empty page
// `setup` prepares the page before it is opened (what the view needs from Mokapi that the mock doesn't answer by itself)
type View = { name: string, path: string, ready: (page: Page) => Locator, setup?: (page: Page) => Promise<void> }
const firstRow = (page: Page) => page.getByRole('main').getByRole('table').first().getByRole('row').nth(1)
const regionOf = (name: string) => (page: Page) => page.getByRole('region', { name })
const view = (name: string, path: string, ready: View['ready'] = firstRow, setup?: View['setup']): View => ({ name, path, ready, setup })
// the tabs of a service or a topic: one view for each, at `#tab-<id>`
const tabs = (name: string, path: string, ids: string[], ready?: View['ready']) => ids.map(id => view(`${name} ${id} tab`, `${path}#tab-${id}`, ready))
const tabPanel = (page: Page) => page.getByRole('tabpanel')
// the first tab of a service is a list: its first entry
const firstEntry = (page: Page) => page.locator('.entry-link')

const petstore = '/dashboard/http/services/Swagger%20Petstore'
const kafka = '/dashboard/kafka/service/Kafka%20World'
const mqtt = '/dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API'
const websocket = '/dashboard/websocket/service/WebSocket%20Chat%20API'
const mail = '/dashboard/mail/service/Mail%20Testserver'
const ldap = '/dashboard/ldap/service/LDAP%20Testserver'

// every kind of view of the six protocols: the services with their tabs and all views below them
const pages: View[] = [
    view('overview', '/dashboard', page => page.getByRole('navigation', { name: 'Protocols' }).getByRole('link').first()),
    view('HTTP service', petstore, firstEntry),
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
    view('Kafka service', kafka, firstEntry),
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
    view('MQTT service', mqtt, firstEntry),
    ...tabs('MQTT service', mqtt, ['messages', 'servers', 'clients', 'configs']),
    view('MQTT topic', `${mqtt}/topics/sensors%2F%7BsensorId%7D%2Fdata`),
    ...tabs('MQTT topic', `${mqtt}/topics/sensors%2F%7BsensorId%7D%2Fdata`, ['messages']),
    ...tabs('MQTT topic', `${mqtt}/topics/sensors%2F%7BsensorId%7D%2Fdata`, ['config'], tabPanel),
    view('MQTT client', `${mqtt}/clients/mqtt-client-1`),
    view('MQTT server', `${mqtt}/servers/Broker`),
    view('MQTT message', '/dashboard/mqtt/messages/9f8bd24d-1480-4d2d-a1b4-f022aeddeaf8', regionOf('Value')),
    view('MQTT request', `${mqtt}/requests/93834ead-6c61-47eb-8068-c269fb3f606b`, regionOf('Request')),
    view('WebSocket service', websocket, firstEntry),
    ...tabs('WebSocket service', websocket, ['messages', 'servers', 'clients', 'configs']),
    view('WebSocket channel', `${websocket}/channels/%2Fchat`),
    ...tabs('WebSocket channel', `${websocket}/channels/%2Fchat`, ['messages']),
    ...tabs('WebSocket channel', `${websocket}/channels/%2Fchat`, ['config'], tabPanel),
    view('WebSocket client', `${websocket}/clients/67bab4de-e477-4afe-8696-df3102f7a8d8`),
    view('WebSocket server', `${websocket}/servers/Chat%20Server`),
    view('WebSocket message', '/dashboard/websocket/messages/0ea1241e-2468-4f58-9da0-4d0c08bdf6fb', regionOf('Value')),
    view('WebSocket event', `${websocket}/events/9ab700fa-0003-4c32-9c53-8cd3926dacc4`, regionOf('Event Handlers')),
    view('Mail service', mail, firstEntry),
    ...tabs('Mail service', mail, ['mails', 'servers', 'rules', 'configs']),
    ...tabs('Mail service', mail, ['settings'], tabPanel),
    view('Mailbox', `${mail}/maiboxes/bob@mokapi.io`, page => page.getByRole('table', { name: 'Mails' }).getByRole('row').nth(1)),
    view('Mail', '/dashboard/mail/mail/mails/20230223-084925.763-4196@mokapi.io', regionOf('Mail Body')),
    view('LDAP service', ldap),
    ...tabs('LDAP service', ldap, ['requests', 'servers', 'configs']),
    view('LDAP request', '/dashboard/ldap/ldap/requests/a1289b9b-aff7-4c53-92a0-808c7ce7d907', regionOf('Request')),
]

// The logs of a service with a selection (spec dashboard-list-detail-layout, part 2): the log on the left and the request, message
// or mail on the right, or only one of them below 760 px. The panel is what the right side shows.
const books = '/dashboard/http/services/Books%20API'
const booksRequest = 'dd000008-0000-4000-8000-000000000008'
const callOfPetstore = 'ee000001-0000-4000-8000-000000000001'
const streamOfChat = 'ff000001-0000-4000-8000-000000000001'
const panelOf = (page: Page) => page.locator('.detail-panel-place .log-detail-panel')
const withSelection: View[] = [
    view('HTTP requests with a request', `${books}?request=${booksRequest}#tab-requests`, panelOf),
    view('HTTP path with a request', `${books}/paths/books?request=${booksRequest}`, panelOf),
    view('HTTP streaming with a stream', `/dashboard/http/services/Chat%20API?request=${streamOfChat}#tab-streaming`, panelOf),
    view('HTTP webhook calls with a call', `${petstore}?request=${callOfPetstore}#tab-webhooks`, panelOf),
    view('HTTP webhook with a call', `${petstore}/webhooks/newPet/post?request=${callOfPetstore}`, panelOf),
    view('Kafka messages with a message', `${kafka}?message=5d549ffe-97cd-477d-8db6-27ed4963c08d#tab-messages`, panelOf),
    view('Kafka topic with a message', `${kafka}/topics/mokapi.shop.products?message=5d549ffe-97cd-477d-8db6-27ed4963c08d`, panelOf),
    view('MQTT messages with a message', `${mqtt}?message=9f8bd24d-1480-4d2d-a1b4-f022aeddeaf8#tab-messages`, panelOf),
    view('WebSocket messages with a message', `${websocket}?message=0ea1241e-2468-4f58-9da0-4d0c08bdf6fb#tab-messages`, panelOf),
    view('Mail mails with a mail', `${mail}?message=273cd167-f5a5-4da1-969e-d44213686491#tab-mails`, panelOf),
    view('LDAP requests with a request', `${ldap}?request=a1289b9b-aff7-4c53-92a0-808c7ce7d907`, panelOf),
]

// The Timeline (spec dashboard-timeline-chains): the chains on the left, the chain on the right, or only one of them below 760 px.
// The books request is a chain of four events, the first of them has effects of effects.
const booksChain = 'dd000011-0000-4000-8000-000000000011'
const timeline: View[] = [
    view('Timeline', '/dashboard/timeline'),
    view('Timeline with a chain', `/dashboard/timeline?event=${booksChain}`, page => page.getByRole('list', { name: 'Events of the chain' })),
]

// The Jobs page (spec dashboard-jobs): jobs or runs on the left, the overview, a job or a run on the right, or only one of them below 760 px.
// The job `every` has five runs and so bars, its run 7002 failed.
const everyJob = '0c3a5d52-7d6e-4b0f-8a3e-4c7a6d9b1e21-0'
const jobs: View[] = [
    view('Jobs', '/dashboard/jobs', page => page.getByRole('region', { name: 'Jobs', exact: true }).locator('.entry-link')),
    view('Jobs with a job', `/dashboard/jobs?entry=${everyJob}`, page => page.locator('.run-bar')),
    view('Jobs, the runs', '/dashboard/jobs#tab-runs', page => page.locator('.sides-left tbody tr')),
    view('Jobs with a run', '/dashboard/jobs?job=7002', panelOf),
    view('Jobs with a run of a job', `/dashboard/jobs?entry=${everyJob}&job=7002`, panelOf),
    view('Jobs with a job that is gone', '/dashboard/jobs?entry=gone', page => page.getByRole('heading', { name: 'Job not found' })),
]

// The Configs view (spec dashboard-configs): the tree on the left, the start of the view or a file on the right, or only one of
// them below 760 px. orders/asyncapi.yaml has an error, a measurement schema is used by two files.
const config = (n: number) => `/dashboard/config/cf000000-0000-4000-8000-${String(n).padStart(12, '0')}`
const configTitle = (page: Page) => page.getByRole('region', { name: 'Config', exact: true }).getByRole('heading', { level: 2 })
const configViews: View[] = [
    view('Configs', '/dashboard/configs', page => page.getByRole('treeitem')),
    view('Configs with a failed file', config(6), configTitle),
    view('Configs with a file in folders with long names', config(28), configTitle),
    view('Configs with the files that use a file', `${config(13)}#tab-usedby`, configTitle),
    view('Configs with a file that is gone', '/dashboard/config/gone', page => page.getByRole('heading', { name: 'Config not found' })),
]

// The search (spec dashboard-search): the results on the left, the selected one on the right, or only one of them below 760 px.
// The request of the Petstore is a result of the query.
const searchResult = 'event%3Ahttp%3Aa5348a42-b69d-409f-8698-044d2ba845a3'
const search: View[] = [
    view('Search', '/dashboard/search?q=findByStatus', page => page.locator('a.search-item')),
    view('Search with a result', `/dashboard/search?q=findByStatus&selected=${searchResult}`, regionOf('Request details')),
]

// The Playground (spec dashboard-playground): the start page, and a script with its editor and output side by side, or only one of them
// below 760 px. pricing.js failed to load, so the notice above the editor is part of it.
const playground: View[] = [
    view('Playground', '/dashboard/playground', page => page.getByRole('heading', { name: 'Start from a template' })),
    view('Playground with a script', '/dashboard/playground/pricing.js', page => page.getByRole('region', { name: 'Output' }), enablePlayground),
]

// The System view (spec dashboard-system): the list and the overview or an API, or only one of them below 760 px, and the startup values in the
// full width. CRM API has a path with a very long name, Startup has long keys and values.
const system: View[] = [
    view('System', '/dashboard/system', page => page.getByRole('region', { name: 'System', exact: true }).locator('a.entry-link').first()),
    view('System with an API', '/dashboard/system/stores/http/CRM%20API', page => page.getByRole('table').first()),
    view('System, Startup', '/dashboard/system/startup', page => page.getByRole('table').first()),
]

// The frame of the flat design (spec dashboard-base-design): hairlines and spacing separate header, tabs,
// tables and logs. A card is only an independent tile of the metrics grid, so a `.card` anywhere else is a
// card around something (header, tabs, tables, logs, facts) or inside another card. Dialogs aren't part of a
// view, their content lies on a layer of its own and isn't opened here. The cards inside of a detail panel stay (the panels
// of the message logs are the same as before). The overview has its own spec (a card
// around the problems table stays, "Overview, Timeline ... get no new layout" in the spec), so it's left out.
const cardViolations = (page: Page) => page.evaluate(() => {
    const describe = (el: Element) => `${el.tagName.toLowerCase()}.${(el.getAttribute('class') ?? '').trim().split(/\s+/).join('.')}${el.getAttribute('aria-label') ? `[${el.getAttribute('aria-label')}]` : ''}`
    const cards = Array.from(document.querySelectorAll('.card')).filter(card => !card.closest('.modal, .log-detail-panel'))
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
const widths = [1600, 1400, 1000, 768, 700, 390]

test.describe('Dashboard views', () => {
    for (const { name, path, ready, setup } of [...pages, ...withSelection, ...timeline, ...jobs, ...configViews, ...search, ...playground, ...system]) {
        test(`${name} is flat and does not scroll horizontally`, async ({ page }) => {
            await page.setViewportSize({ width: widths[0]!, height: 800 })
            await setup?.(page)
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
                    await expect.poll(() => scrollingSideways(page), { message: `${name} at ${width}px` }).toEqual([])
                })
            }
        })
    }
})

// Room of the area right of the sidebar (activity bar 56 px, sidebar 280 px): the list and the selected entry are side by side
// from 760 px, below that only one of them is shown (see http/list-detail.spec.ts). The two windows are the two sides of that
// breakpoint, the widths in between are the same layout as one of them. That the list fits at every width is in the matrix.
const atBreakpoint = [{ width: 760 + 56 + 280, bothSides: true }, { width: 759 + 56 + 280, bothSides: false }]

// The list of a service answers to the room of the left side: one line per entry with its name and the number at the right
// edge. EntryList is the same component for paths and topics, the text of a topic is in kafka/list-detail.spec.ts.
test.describe('Lists of a service', () => {
    for (const { width, bothSides } of atBreakpoint) {
        test(`the paths at ${width} px are lines with the name and the count at the right edge, in the list`, async ({ page }) => {
            await page.setViewportSize({ width, height: 800 })
            await page.goto(petstore)
            const list = new EntryListModel(page, 'paths')

            const line = list.entry('/pet/{petId}')
            await expect(line).toBeVisible()
            await expect(new ServiceSidesModel(page, 'Swagger Petstore').right).toHaveCount(bothSides ? 1 : 0)
            await expect(line).toHaveText(/\s\d+$/, { useInnerText: true })
            await expect(list.region.getByRole('table')).toHaveCount(0)
            await expect(list.region.getByRole('columnheader')).toHaveCount(0)
            const box = (await line.boundingBox())!
            const scroller = (await list.scroller.boundingBox())!
            expect(box.x).toBeGreaterThanOrEqual(scroller.x)
            expect(box.x + box.width).toBeLessThanOrEqual(scroller.x + scroller.width + 1)
            // the count is the last thing of the line, at its right edge
            const countEnd = await line.evaluate(el => {
                const range = document.createRange()
                range.selectNodeContents(el)
                return Math.max(...[...range.getClientRects()].map(rect => rect.right)) - el.getBoundingClientRect().right
            })
            expect(countEnd).toBeLessThanOrEqual(1)
        })
    }

    // a path that is longer than the list breaks after a slash, it is neither cut off nor scrolled
    test('a long path wraps in the list and is not cut off', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(petstore)
        const list = new EntryListModel(page, 'paths')

        const longPath = list.entry('/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod')
        await expect(longPath).toBeVisible()
        const lines = await longPath.locator('.entry-name').evaluate(el => {
            const range = document.createRange()
            range.selectNodeContents(el)
            return new Set([...range.getClientRects()].map(rect => Math.round(rect.top))).size
        })
        expect(lines).toBeGreaterThan(1)
        expect(await longPath.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
    })
})

// The tables of the other tabs and the views of an entry answer to the width of the view (container `view` of the tab,
// see dashboard.css), which is the window less the activity bar, the sidebar (overlay below 768 px) and the padding.
test.describe('Tables and views of a service', () => {
    test('the groups of a topic keep Name, State, Members and Lag in a narrow view and fit without scrolling', async ({ page }) => {
        const groups = `${kafka}/topics/mokapi.shop.products#tab-groups`
        const table = page.getByRole('table', { name: 'Topic Groups' })

        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(groups)
        await expect(table.getByRole('columnheader'))
            .toHaveText(['Name', 'State', 'Protocol', 'Generation', 'Last Rebalancing', 'Members', 'Lag'])

        await page.setViewportSize({ width: 390, height: 800 })
        await expect(table.getByRole('columnheader')).toHaveText(['Name', 'State', 'Members', 'Lag'])
        // the table has its own scroll area (`table-responsive-sm`), which is empty if everything fits
        expect(await table.evaluate(el => el.parentElement!.scrollWidth - el.parentElement!.clientWidth)).toBeLessThanOrEqual(0)
    })

    // the methods are buttons in the view of a path, no longer a column of the table of the paths
    for (const { width, bothSides } of atBreakpoint) {
        test(`the three methods of a path stay in one line at ${width} px`, async ({ page }) => {
            await page.setViewportSize({ width, height: 800 })
            await page.goto(`${petstore}/paths/pet/%7BpetId%7D`)

            const methods = page.getByRole('group', { name: 'Method' })
            await expect(methods.getByRole('button')).toHaveCount(3)
            await expect(new EntryListModel(page, 'paths').region).toHaveCount(bothSides ? 1 : 0)
            expect(await badgeLineCount(methods)).toBe(1)
        })
    }

    test('the time of an update in the Configs tab stays in one line', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto(`${petstore}#tab-configs`)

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
