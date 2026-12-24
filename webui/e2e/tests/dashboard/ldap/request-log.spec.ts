import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { layoutLocators } from '../../models/layout'
import { LdapRequestLogModel } from '../../models/ldap'
import { useLdapRequests } from '../../components/ldap'
import { useRequestView } from '../../components/request-view'
import { pauseClock } from '../../helpers/clock'
import { boxOf, expectNoHorizontalScrolling, patchList, setLogWidth, statusLayout } from '../../helpers/log-layout'

// The request events of the LDAP mock (e2e/mocks/ldap.ts) in the order of the log. LDAP Testserver has
// twelve, LDAP Second Server three:
//   search, modify, add, delete (failed, with matched DN), modifydn, compare (the original six),
//   then newId(1) bind, newId(2) unbind, newId(3) search with attributes, newId(4) search with Event Handlers,
//   newId(5) add (failed, with matched DN), newId(6) search without results,
//   and of the second server newId(7) bind, newId(8) search, newId(9) unbind.
const newId = (n: number) => `b1c1a001-0000-4000-8000-00000000000${n}`
const search = 'a1289b9b-aff7-4c53-92a0-808c7ce7d907'
const modify = 'fbe9ade9-2adc-451b-a86b-a900c06c0058'
const add = '762b4a9e-7f26-4314-8ffd-7ae1922ab330'
const remove = '23636b50-e19b-4acc-afc0-f5918a7d2e64'
const modifyDn = '2fa8df80-9b15-427b-9c6d-0503aec06ed3'
const bind = newId(1)
const addFailed = newId(5)
const searchWithAttributes = newId(3)
const searchWithHandlers = newId(4)

const service = 'LDAP Testserver'
const secondService = 'LDAP Second Server'
const servicePath = encodeURIComponent(service)
const serviceLog = `/dashboard/ldap/log/${servicePath}`
const allServicesLog = '/dashboard/ldap/log'
const serviceView = `/dashboard/ldap/service/${servicePath}`
const requestPath = (id: string) => `/dashboard/ldap/ldap/requests/${id}`

function useRequestLog(page: Page) {
    return { ...layoutLocators(page), log: new LdapRequestLogModel(page), view: useRequestView(page) }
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

test.use({ layout: 'new' })

test.describe('LDAP request log: routes', () => {
    test('the log of one service opens in a tab named after the service', async ({ page }) => {
        const { tabs, log } = useRequestLog(page)
        await page.goto(serviceLog)

        await expect(tabs).toHaveText([`${service} requests`])
        await expect(log.rows).toHaveCount(12)
        await expect(log.row(search)).toHaveCount(1)
        await expect(log.row(newId(7))).toHaveCount(0)
    })

    test('the log of all services shows the requests of every service', async ({ page }) => {
        const { tabs, log } = useRequestLog(page)
        await page.goto(allServicesLog)

        await expect(tabs).toHaveText(['Requests'])
        await expect(log.rows).toHaveCount(15)
        await expect(log.row(search)).toHaveCount(1)
        await expect(log.row(newId(7))).toHaveCount(1)
    })
})

test.describe('LDAP request log: breadcrumb', () => {
    test('the log of all services shows LDAP and Requests as breadcrumb', async ({ page }) => {
        const { breadcrumb } = useRequestLog(page)
        await page.goto(allServicesLog)

        await expect(breadcrumb.getByRole('listitem')).toHaveText(['LDAP', 'Requests'])
        await expect(breadcrumb.getByRole('link', { name: 'LDAP' })).toHaveAttribute('href', '/dashboard/ldap')
        await expect(breadcrumb.getByRole('link', { name: 'Requests' })).toHaveCount(0)
    })
})

test.describe('LDAP request log: Requests sub tab', () => {
    test('has the sub tabs Requests, Servers and Configs, Requests is selected', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceView)

        await expect(page.getByRole('tab')).toHaveText(['Requests', 'Servers', 'Configs'])
        await expect(page.getByRole('tab', { name: 'Requests', exact: true })).toHaveAttribute('class', /active/)
        await expect(log.rows).toHaveCount(12)
        await expect(page.getByRole('table', { name: 'Servers' })).toHaveCount(0)
    })

    test('shows the log of the service and a link to open it as a tab', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceView)
        await expect(page.getByRole('region', { name: 'Info' }).getByLabel('Name')).toHaveText(service)

        await expect(log.rows).toHaveCount(12)
        await expect(page.getByRole('link', { name: 'Open as tab' })).toHaveAttribute('href', new RegExp(`/dashboard/ldap/log/${servicePath}$`))
    })
})

test.describe('LDAP request log: protocol page', () => {
    test('keeps the log with panel, chips and Pause', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto('/dashboard/ldap?refresh=1')
        await expect(log.rows).toHaveCount(15)

        await log.time(log.rows.first()).click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(/request=/)
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.addFilter).toBeVisible()
        await expect(log.pause).toBeVisible()
    })

    test('the log stays when a filter has no result', async ({ page }) => {
        const { log } = useRequestLog(page)
        await seedStorage(page, 'ldap-requests-filter', { service: secondService, operation: 'modify' })
        await page.goto('/dashboard/ldap')

        await expect(log.log).toBeVisible()
        await expect(log.chips).toHaveText([`Service: ${secondService}`, 'Operation: Modify'])
        await expect(log.rows).toHaveCount(0)
    })
})

test.describe('LDAP request log: rows', () => {
    test('the log of all services names the service of each request, the log of one service does not', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(allServicesLog)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Request', 'Service', 'Status', 'Duration'])
        await expect(log.cellOf(log.row(search), 'service')).toHaveText(service)

        await page.goto(serviceLog)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Request', 'Status', 'Duration'])
    })

    test('a failed request shows its reason in the row, the others their criteria', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        const failed = log.row(addFailed)
        await expect(log.reason(failed)).toHaveText('add operation failed: entry already exists: cn=bob,cn=users,dc=mokapi,dc=io')
        await expect(log.cellOf(failed, 'status')).toHaveText('EntryAlreadyExists')
        await expect(log.detail(log.row(search))).toHaveText('(objectClass=user)')
        await expect(log.onlyFailed).toHaveText('Only failed 1')
    })

    // a status has no spaces: it wraps between its words and is never cut off
    test('a long status wraps between its words in a narrow log', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.setViewportSize({ width: 1400, height: 900 })
        await page.goto(serviceLog)
        await expect(log.rows).toHaveCount(12)
        const status = log.cellOf(log.row(addFailed), 'status')
        // the window is wide: the column is as wide as the status
        expect(await statusLayout(status)).toEqual({ brokenWords: 0, lines: 1, cutOff: false })

        await setLogWidth(page, 560)
        expect(await statusLayout(status)).toEqual({ brokenWords: 0, lines: 1, cutOff: false })

        await setLogWidth(page, 420)
        expect(await statusLayout(status)).toEqual({ brokenWords: 0, lines: 2, cutOff: false })
        await expectNoHorizontalScrolling(page)
    })
})

test.describe('LDAP request log: status beside the panel', () => {
    for (const code of ['EntryAlreadyExists', 'UnwillingToPerform']) {
        test(`${code} wraps between its words and the entry keeps two lines`, async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.setViewportSize({ width: 1400, height: 900 })
            await patchList(page, items => {
                const failed = items.find(x => x.id === addFailed)
                if (failed) {
                    (failed.data as LdapEventData).response.status = code
                }
            })
            await page.goto(serviceLog)
            await expect(log.rows).toHaveCount(12)

            await log.time(log.row(addFailed)).click()
            await expect(log.panel.element).toBeVisible()

            const status = log.cellOf(log.row(addFailed), 'status')
            await expect(status).toHaveText(code)
            expect(await statusLayout(status)).toEqual({ brokenWords: 0, lines: 2, cutOff: false })
            const height = async (id: string) => (await boxOf(log.row(id))).height
            expect(Math.abs(await height(addFailed) - await height(search))).toBeLessThanOrEqual(1)
            await expectNoHorizontalScrolling(page)
        })
    }
})

test.describe('LDAP request log: detail panel', () => {
    test('the panel of a failed request starts with status and reason', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        await log.time(log.row(addFailed)).click()

        const why = log.panel.element.locator('.problem-why')
        await expect(why).toContainText('EntryAlreadyExists')
        await expect(why).toContainText('entry already exists')
    })

    test('a click on a row opens the panel and highlights the row', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await expect(log.panel.element).toHaveCount(0)

        await log.time(log.row(search)).click()

        await expect(log.panel.element).toBeVisible()
        await expect(log.selectedRow).toHaveCount(1)
        await expect(log.selectedRow.locator(`a[href$="/ldap/requests/${search}"]`)).toHaveCount(1)
        await expect(page).toHaveURL(new RegExp(`/dashboard/ldap/log/${servicePath}\\?request=${search}$`))
    })

    test('a click on the operation of a row selects it instead of leaving the log', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        await log.row(modify).getByRole('link').click()

        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`\\?request=${modify}$`))
    })

    test('Request shows the fields of a Search', async ({ page }) => {
        const { log, view } = useRequestLog(page)
        await page.goto(serviceLog)

        await log.time(log.row(search)).click()

        const content = log.panel.content
        await expect(view.field(content, 'Base DN')).toHaveText('dc=mokapi,dc=io')
        await expect(view.field(content, 'Scope')).toHaveText('SingleLevel')
        await expect(view.field(content, 'Size Limit')).toHaveText('10')
        await expect(view.field(content, 'Time Limit')).toHaveText('30 [s]')
        await expect(view.field(content, 'Attributes')).toHaveText('memberOf, thumbnailphoto')
    })

    test('Details shows the message and the matched DN of a failed Delete', async ({ page }) => {
        const { log, view } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(remove)).click()

        await expect(log.panel.tab('Details')).toHaveAttribute('aria-selected', 'true')
        await expect(view.field(log.panel.content, 'Message')).toHaveText('delete operation failed: the specified entry does not exist: cn=turangal,cn=users,dc=mokapi,dc=io')
        await expect(view.field(log.panel.content, 'Matched DN')).toHaveText('cn=users,dc=mokapi,dc=io')
    })

    test('a request without Request tab opens on Details', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(add)).click()
        await expect(log.panel.tab('Request')).toHaveAttribute('aria-selected', 'true')

        await log.time(log.row(remove)).click()

        await expect(log.panel.tabs).toHaveText(['Details'])
        await expect(log.panel.tab('Details')).toHaveAttribute('aria-selected', 'true')
    })

    test('the selected sub tab stays for the next request that has it', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(modify)).click()
        await log.panel.tab('Details').click()

        await log.time(log.row(add)).click()

        await expect(log.panel.tab('Details')).toHaveAttribute('aria-selected', 'true')
    })

    test('Full details replaces the log tab with a plain click', async ({ page }) => {
        const { tabs, log } = useRequestLog(page)
        await page.goto(serviceLog)
        await log.time(log.row(search)).click()

        await log.panel.fullDetails.click()

        await expect(tabs).toHaveText(['LDAP Request'])
        await expect(page).toHaveURL(new RegExp(`/requests/${search}$`))
    })

    test('the full view opens from a row with the helper', async ({ page }) => {
        const { log, view } = useRequestLog(page)
        await page.goto(serviceLog)

        await useLdapRequests(page).openFullView(log.time(log.row(bind)))

        await expect(page).toHaveURL(new RegExp(`/requests/${bind}$`))
        await expect(view.field(view.head, 'Operation').locator('.badge')).toHaveText('Bind')
    })
})

test.describe('LDAP request log: Search result dialog', () => {
    async function openResult(page: Page) {
        const { log } = useRequestLog(page)
        await page.goto(`${serviceLog}?request=${searchWithAttributes}`)
        await log.panel.tab('Response').click()
        await log.panel.content.getByRole('row', { name: /cn=alice,cn=users/ }).click()
        return { log, dialog: page.getByRole('dialog') }
    }

    test('a click on a result opens the attributes dialog above the backdrop', async ({ page }) => {
        const { view } = useRequestLog(page)
        const { dialog } = await openResult(page)

        await expect(dialog).toBeVisible()
        await expect(dialog).toContainText('DN: cn=alice,cn=users,dc=mokapi,dc=io')
        await view.expectRows(dialog.getByRole('table'), [['cn', 'alice'], ['objectClass', 'topperson'], ['sn', 'Smith']])
        // the click only reaches the button when nothing, like the backdrop, covers it
        await dialog.getByRole('button', { name: 'Close' }).click()
        await expect(dialog).toHaveCount(0)
    })

    test('ArrowDown inside the dialog does not move the selection of the log', async ({ page }) => {
        const { dialog } = await openResult(page)
        await expect(dialog).toBeVisible()

        await page.keyboard.press('ArrowDown')

        await expect(page).toHaveURL(new RegExp(`request=${searchWithAttributes}`))
    })

    test('Escape closes the dialog and keeps the panel', async ({ page }) => {
        const { log, dialog } = await openResult(page)
        await expect(dialog).toBeVisible()

        await page.keyboard.press('Escape')

        await expect(dialog).toHaveCount(0)
        await expect(log.panel.element).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`request=${searchWithAttributes}`))
    })
})

test.describe('LDAP request log: full request view', () => {
    test('a Search lists its results and opens the attributes dialog', async ({ page }) => {
        const { view } = useRequestLog(page)
        await page.goto(requestPath(searchWithAttributes))

        await view.expectRows(view.response.getByRole('table'), [
            ['cn=alice,cn=users,dc=mokapi,dc=io', '3'],
            ['cn=alice2,cn=users,dc=mokapi,dc=io', '3'],
        ])
        await view.response.getByRole('row', { name: /cn=alice2/ }).click()
        await expect(page.getByRole('dialog')).toContainText('DN: cn=alice2,cn=users,dc=mokapi,dc=io')
    })
})

test.describe('LDAP request log: filter chips', () => {
    test('the operation is chosen in the popover and shown as the protocol names it', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Operation')
        await popover.getByRole('combobox', { name: 'Operation' }).selectOption({ label: 'Search' })
        await page.keyboard.press('Escape')

        await expect(popover).toHaveCount(0)
        await expect(log.chips).toHaveText(['Operation: Search'])
        await expect(log.rows).toHaveCount(4)
        await expect(log.row(searchWithHandlers)).toHaveCount(1)
    })

    test('the popover offers all eight operations', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Operation')

        await expect(popover.getByRole('combobox', { name: 'Operation' }).getByRole('option')).toHaveText(['', 'Bind', 'Unbind', 'Search', 'Add', 'Modify', 'Delete', 'ModifyDN', 'Compare'])
    })

    test('the chip of ModifyDN reads like the operation', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(serviceLog)

        const popover = await log.openAddFilter('Operation')
        await popover.getByRole('combobox', { name: 'Operation' }).selectOption({ label: 'ModifyDN' })
        await page.keyboard.press('Escape')

        await expect(log.chips).toHaveText(['Operation: ModifyDN'])
        await expect(log.rows).toHaveCount(1)
        await expect(log.row(modifyDn)).toHaveCount(1)
    })

    test('the service is chosen in the popover of the log of all services', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(allServicesLog)

        const popover = await log.openAddFilter('Service')
        await popover.getByRole('combobox', { name: 'Service' }).selectOption(secondService)
        await page.keyboard.press('Escape')

        await expect(log.chip(`Service: ${secondService}`).element).toBeVisible()
        await expect(log.rows).toHaveCount(3)
        await expect(log.row(newId(7))).toHaveCount(1)
    })

    test('the operation filter applies to all services', async ({ page }) => {
        const { log } = useRequestLog(page)
        await page.goto(allServicesLog)

        const popover = await log.openAddFilter('Operation')
        await popover.getByRole('combobox', { name: 'Operation' }).selectOption({ label: 'Bind' })
        await page.keyboard.press('Escape')

        await expect(log.rows).toHaveCount(2)
        await expect(log.row(bind)).toHaveCount(1)
        await expect(log.row(newId(7))).toHaveCount(1)
    })

    const offered: [string, string, string[]][] = [
        ['the log of all services', allServicesLog, ['Service', 'Operation']],
        ['the log of a service', serviceLog, ['Operation']],
        ['the protocol page', '/dashboard/ldap', ['Service', 'Operation']],
    ]
    for (const [name, path, fields] of offered) {
        test(`${name} does not offer the fields the view fixes`, async ({ page }) => {
            const { log } = useRequestLog(page)
            await page.goto(path)
            await expect(log.rows.first()).toBeVisible()

            await log.addFilter.click()

            await expect(log.addFilterMenu.getByRole('menuitem')).toHaveText(fields)
        })
    }
})

// A request of LDAP Testserver, served on top of the log once `arrive()` was called.
const arrivingRequest = {
    id: newId(99),
    traits: { namespace: 'ldap', name: service, operation: 'bind' },
    time: '2025-02-28T09:30:00+01:00',
    data: {
        duration: 2,
        request: { operation: 'Bind', version: '3', name: 'cn=new,dc=mokapi,dc=io', password: 'secret', auth: 'simple' },
        response: { status: 'Success' },
    }
}

async function serveArrivingRequest(page: Page) {
    let arrived = false
    let loads = 0
    await page.route('**/api/events?*', async route => {
        loads++
        const response = await route.fetch()
        if (!arrived) {
            return route.fulfill({ response })
        }
        const body = await response.json()
        return route.fulfill({ response, json: { ...body, items: [arrivingRequest, ...body.items], total: body.total + 1 } })
    })
    return {
        arrive: () => { arrived = true },
        loads: () => loads,
    }
}

test.describe('LDAP request log: Pause', () => {
    // The log reloads every second (?refresh=1). The clock stays paused after the page has loaded,
    // so only runFor() lets a reload happen.
    async function openRefreshingLog(page: Page) {
        const { log } = useRequestLog(page)
        const events = await serveArrivingRequest(page)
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
