import { test, expect } from '../models/fixture-dashboard'
import { OverviewModel } from '../models/overview'
import { SystemModel } from '../models/system'

// The System view (memory and startup values), read from e2e/mocks/system.ts.

// Room of the area right of the sidebar (activity bar 56 px, sidebar 280 px): both sides from 760 px
const withRoom = (room: number) => ({ width: room + 56 + 280, height: 800 })

test.describe('System: address', () => {
    test('has an icon at the bottom of the activity bar that opens the view and marks it on every address of the view', async ({ page }) => {
        const { icon, layout } = new SystemModel(page)
        await page.goto('/dashboard')

        await test.step('is below the other icons', async () => {
            const system = (await icon.boundingBox())!
            const configs = (await layout.activityBar.getByRole('link', { name: 'Configs' }).boundingBox())!
            const bar = (await layout.activityBar.boundingBox())!
            expect(system.y).toBeGreaterThan(configs.y + configs.height + 100)
            expect(bar.y + bar.height - (system.y + system.height)).toBeLessThan(24)
            await expect(icon).not.toHaveAttribute('aria-current', 'page')
        })

        await test.step('opens the overview of the memory', async () => {
            await icon.click()

            await expect(page).toHaveURL(/\/dashboard\/system$/)
            await expect(layout.tabs).toHaveText(['System'])
            await expect(icon).toHaveAttribute('aria-current', 'page')
        })

        await test.step('stays marked on the startup values and on a store', async () => {
            await page.goto('/dashboard/system/startup')
            await expect(icon).toHaveAttribute('aria-current', 'page')

            await page.goto('/dashboard/system/stores/default')
            await expect(icon).toHaveAttribute('aria-current', 'page')
        })
    })

    test('is enough to show Startup, an API and a store, also for a name that is hard to write in a path', async ({ page }) => {
        const { layout, startupTab, entry } = new SystemModel(page)

        await test.step('Startup', async () => {
            await page.goto('/dashboard/system/startup')

            await expect(startupTab).toHaveAttribute('aria-selected', 'true')
            await expect(layout.tabs).toHaveText(['System: Startup'])
        })

        await test.step('an API: the type and the name tell two APIs of the same name apart', async () => {
            await page.goto('/dashboard/system/stores/kafka/Orders')

            await expect(entry('kafka/Orders')).toHaveAttribute('aria-current', 'page')
            await expect(entry('http/Orders')).not.toHaveAttribute('aria-current')
            await expect(layout.tabs).toHaveText(['System: Startup', 'System: Orders'])
        })

        await test.step('a name with a slash, a percent sign and a dot survives the address and a reload', async () => {
            await page.goto('/dashboard/system/stores/http/Orders%2Fv2%20100%25.json')
            await expect(layout.tabs.last()).toHaveText('System: Orders/v2 100%.json')

            await page.reload()

            await expect(layout.tabs.last()).toHaveText('System: Orders/v2 100%.json')
            await expect(page).toHaveURL(/\/stores\/http\/Orders%2Fv2%20100%25\.json$/)
        })

        await test.step('an API named default is not the default size', async () => {
            await page.goto('/dashboard/system/stores/http/default')
            await expect(layout.tabs.last()).toHaveText('System: default')

            await page.goto('/dashboard/system/stores/default')
            await expect(layout.tabs.last()).toHaveText('System: Default size')
        })
    })

    test('pins Startup and opens it again from the pin, not the memory', async ({ page }) => {
        const { startupTab, layout } = new SystemModel(page)
        const pinned = layout.sidebar.getByRole('list', { name: 'Pinned' })
        await page.goto('/dashboard/system/startup')
        await expect(startupTab).toHaveAttribute('aria-selected', 'true')

        await layout.tabs.first().getByRole('button', { name: 'Pin System: Startup' }).click()
        await expect(pinned.getByRole('listitem')).toHaveText(['System: Startup'])
        await page.goto('/dashboard/configs')
        await pinned.getByRole('link', { name: 'System: Startup' }).click()

        await expect(page).toHaveURL(/\/dashboard\/system\/startup$/)
        await expect(startupTab).toHaveAttribute('aria-selected', 'true')
    })
})

test.describe('System: list and sides', () => {
    test('selects with a click, moves with the arrow keys, opens with Enter, and keeps the list as it was', async ({ page }) => {
        const system = new SystemModel(page)
        // a low window, so that the list scrolls
        await page.setViewportSize({ width: 1400, height: 520 })
        await page.goto('/dashboard/system')

        await test.step('lists Overview first and marked, then the APIs largest first, the stores without an API and the default size', async () => {
            await expect(system.overviewEntry).toHaveAttribute('aria-current', 'page')
            const names = await system.names()
            expect(names[0]).toBe('Overview')
            expect(names[1]).toBe('Swagger Petstore')
            expect(names.indexOf('Chat')).toBeGreaterThan(names.indexOf('Mail Testserver'))
            expect(names.indexOf('Logs')).toBeGreaterThan(names.indexOf('Chat'))
            expect(names.at(-1)).toBe('Default size')
            await expect(system.entry('http/Orders')).toBeVisible()
            await expect(system.entry('kafka/Orders')).toBeVisible()
        })

        await test.step('a click selects an API and shows it on the right', async () => {
            await system.entry('http/CRM API').click()

            await expect(page).toHaveURL(/\/dashboard\/system\/stores\/http\/CRM%20API$/)
            await expect(system.entry('http/CRM API')).toHaveAttribute('aria-current', 'page')
            await expect(system.overviewEntry).not.toHaveAttribute('aria-current')
            await expect(system.heading('CRM API')).toBeVisible()
        })

        const keys = await system.entries.evaluateAll(links => links.map(link => link.getAttribute('data-entry')!))
        const at = keys.indexOf('http/CRM API')

        await test.step('the arrow keys move the focus, Enter opens the entry', async () => {
            await system.entry('http/CRM API').focus()

            await page.keyboard.press('ArrowDown')
            await expect(system.entry(keys[at + 1])).toBeFocused()
            await page.keyboard.press('Enter')
            await expect(system.entry(keys[at + 1])).toHaveAttribute('aria-current', 'page')

            await page.keyboard.press('ArrowUp')
            await page.keyboard.press('ArrowUp')
            await expect(system.entry(keys[at - 1])).toBeFocused()
            await page.keyboard.press('Enter')
            await expect(system.entry(keys[at - 1])).toHaveAttribute('aria-current', 'page')
        })

        await test.step('another entry keeps the scroll position of the list and the focus in it', async () => {
            await system.scrollTo(10_000)
            const scrolled = await system.scrollTop()
            expect(scrolled).toBeGreaterThan(50)

            await system.entry('default').click()

            await expect(page).toHaveURL(/\/dashboard\/system\/stores\/default$/)
            await expect(system.heading('Default size')).toBeVisible()
            await expect(system.entry('default')).toBeFocused()
            expect(Math.abs(await system.scrollTop() - scrolled)).toBeLessThan(2)
        })

        await test.step('Back returns to the entry before, and the list keeps its position', async () => {
            await page.goBack()

            await expect(system.entry(keys[at - 1])).toHaveAttribute('aria-current', 'page')
            await expect(system.entry('default')).not.toHaveAttribute('aria-current')
        })
    })

    test('leads back to the overview with its entry, the title and the tab Memory, and Startup is another tab', async ({ page }) => {
        const system = new SystemModel(page)
        await page.setViewportSize({ width: 1400, height: 800 })
        await page.goto('/dashboard/system/stores/kafka/Orders')
        await expect(system.heading('Orders')).toBeVisible()

        await test.step('Overview in the list', async () => {
            await system.overviewEntry.click()

            await expect(page).toHaveURL(/\/dashboard\/system$/)
            await expect(system.overviewEntry).toHaveAttribute('aria-current', 'page')
        })

        await test.step('the title System', async () => {
            await system.entry('kafka/Orders').click()
            await expect(page).toHaveURL(/\/stores\/kafka\/Orders$/)

            await system.titleLink.click()

            await expect(page).toHaveURL(/\/dashboard\/system$/)
        })

        await test.step('the tab Memory', async () => {
            await system.entry('mqtt/Temperature Sensors').click()
            await expect(page).toHaveURL(/\/stores\/mqtt\/Temperature%20Sensors$/)

            await system.memoryTab.click()

            await expect(page).toHaveURL(/\/dashboard\/system$/)
            await expect(system.memoryTab).toHaveAttribute('aria-selected', 'true')
        })

        await test.step('the tab Startup leaves the list, and the arrow keys move between the tabs and keep the focus', async () => {
            await system.memoryTab.focus()

            await page.keyboard.press('ArrowRight')

            await expect(page).toHaveURL(/\/dashboard\/system\/startup$/)
            await expect(system.startupTab).toBeFocused()
            await expect(system.startupTab).toHaveAttribute('aria-selected', 'true')
            await expect(system.entries).toHaveCount(0)
            await expect(system.right).toHaveCount(0)

            await system.memoryTab.click()
            await expect(system.overviewEntry).toHaveAttribute('aria-current', 'page')
        })
    })

    test('shows both sides from 760 px, and below it the list first and an entry with a button back', async ({ page }) => {
        const system = new SystemModel(page)
        await page.setViewportSize(withRoom(760))
        await page.goto('/dashboard/system/stores/http/CRM%20API')
        await expect(system.heading('CRM API')).toBeVisible()
        await expect(system.left).toBeVisible()
        await expect(system.back).toHaveCount(0)

        await test.step('the list gets 38 % of the room, at least 320 px', async () => {
            expect((await system.left.boundingBox())!.width).toBeCloseTo(320, 0)
        })

        await test.step('below 760 px the entry has a button back, which leads to the list', async () => {
            await page.setViewportSize(withRoom(759))

            await expect(system.left).toHaveCount(0)
            await expect(system.heading('CRM API')).toBeVisible()
            await expect(system.back).toHaveText('Event stores')

            await system.back.click()

            await expect(page).toHaveURL(/\/dashboard\/system$/)
            await expect(system.left).toBeVisible()
            await expect(system.right).toHaveCount(0)
        })

        await test.step('the overview is an entry that opens on the right, and has the way back as well', async () => {
            await system.overviewEntry.click()

            await expect(system.left).toHaveCount(0)
            await expect(system.back).toHaveText('Event stores')
            await system.back.click()
            await expect(system.left).toBeVisible()
            await expect(page).toHaveURL(/\/dashboard\/system$/)
        })
    })
})

test.describe('System: overview', () => {
    test('the button of the warning selects the API that grows the most and puts the focus into New size', async ({ page }) => {
        const system = new SystemModel(page)
        await page.setViewportSize({ width: 1400, height: 900 })
        await page.goto('/dashboard/system')

        await test.step('the warning says what Mokapi needs and names the API', async () => {
            await expect(system.warning).toContainText(/With full event stores Mokapi needs at least ≈ [\d.]+ GB, the container limit is 512 MB\./)
            await expect(system.warning).toContainText('Swagger Petstore grows the most')
            await expect(system.overviewEntry).toContainText('1 warning')
        })

        await test.step('the button selects the API and focuses the field', async () => {
            await system.warning.getByRole('button', { name: 'Change size of Swagger Petstore' }).click()

            await expect(page).toHaveURL(/\/dashboard\/system\/stores\/http\/Swagger%20Petstore$/)
            await expect(system.entry('http/Swagger Petstore')).toHaveAttribute('aria-current', 'page')
            await expect(system.newSize).toBeFocused()
        })

        await test.step('Back returns to the overview with its warning', async () => {
            await page.goBack()

            await expect(system.warning).toBeVisible()
        })
    })
})

test.describe('System: change size', () => {
    test('a new size changes the estimate and the snippet at once, and an invalid one says why', async ({ page }) => {
        const system = new SystemModel(page)
        await page.setViewportSize({ width: 1400, height: 900 })
        await page.goto('/dashboard/system/stores/http/CRM%20API')
        await expect(system.changeSize).toContainText('Now 200 from its own entry')

        await test.step('shows the estimate for the size that is entered', async () => {
            await system.newSize.fill('20')

            await expect(system.changeSize.getByRole('status')).toHaveText('200 → 20: at least ≈ 7.6 MB → ≈ 1.5 MB when full')
            await expect(system.snippet).toHaveText('event:\n  store:\n    CRM API:\n      size: 20')
        })

        await test.step('the other forms have the size as well', async () => {
            await system.form('CLI').click()
            await expect(system.snippet).toHaveText(`--event-store 'CRM API={"size": 20}'`)

            await system.form('Environment').click()
            await expect(system.snippet).toHaveText(`MOKAPI_EVENT_STORE='CRM API={"size": 20}'`)
        })

        await test.step('keeps what was entered for another API and back', async () => {
            await system.entry('kafka/Orders').click()
            await expect(system.heading('Orders')).toBeVisible()
            await system.entry('http/CRM API').click()

            await expect(system.newSize).toHaveValue('20')
        })

        await test.step('says what is wrong with an invalid size, and keeps the snippet of the current one', async () => {
            await system.newSize.fill('1.5')

            await expect(system.changeSize.getByRole('status')).toHaveText('The size is a whole number of events, such as 100.')
            await expect(system.newSize).toHaveAttribute('aria-invalid', 'true')
            await system.form('Config file').click()
            await expect(system.snippet).toHaveText('event:\n  store:\n    CRM API:\n      size: 200')
        })
    })

    test('Copy puts the snippet on the clipboard, and selects it and says so where the browser has no clipboard', async ({ page, context }) => {
        const system = new SystemModel(page)
        const { copy } = system
        await context.grantPermissions(['clipboard-read', 'clipboard-write'])
        await page.goto('/dashboard/system/stores/http/CRM%20API')
        await system.newSize.fill('20')

        await test.step('copies', async () => {
            await copy.click()

            await expect(copy).toHaveText('Copied')
            expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('event:\n  store:\n    CRM API:\n      size: 20')
        })

        await test.step('selects the text without a clipboard (a pod without https)', async () => {
            await page.addInitScript(() => Object.defineProperty(navigator, 'clipboard', { value: undefined }))
            await page.reload()
            await system.newSize.fill('20')

            await copy.click()

            await expect(copy).toHaveText('Press Ctrl+C')
            expect(await page.evaluate(() => window.getSelection()!.toString())).toBe('event:\n  store:\n    CRM API:\n      size: 20')
        })
    })
})

test.describe('System: loading', () => {
    test('loads the data of the open tab when it opens and with Refresh, and reloads by itself only with ?refresh', async ({ page }) => {
        const system = new SystemModel(page)
        const loads = { memory: 0, config: 0 }
        page.on('request', request => {
            const path = new URL(request.url()).pathname
            if (path === '/api/system/memory') loads.memory++
            if (path === '/api/system/config') loads.config++
        })
        // the clock lets a minute pass at once, so that the test can tell that nothing reloads
        await page.clock.install()
        await page.goto('/dashboard/system')
        await expect(system.overviewEntry).toBeVisible()
        await system.entry('http/CRM API').click()
        await expect(system.heading('CRM API')).toBeVisible()
        await system.newSize.fill('33')

        await test.step('asks for the memory once, and for nothing else of the view', async () => {
            await page.clock.fastForward(60_000)

            expect(loads).toEqual({ memory: 1, config: 0 })
        })

        await test.step('Refresh asks again and keeps the API and the entered size', async () => {
            await system.refresh.click()

            await expect.poll(() => loads.memory).toBe(2)
            await expect(system.entry('http/CRM API')).toHaveAttribute('aria-current', 'page')
            await expect(system.newSize).toHaveValue('33')
        })

        await test.step('the tab Startup asks for its values only, and Refresh follows the open tab', async () => {
            await system.startupTab.click()
            await expect(system.left.getByRole('heading', { name: /^CLI flags/ })).toBeVisible()
            expect(loads).toEqual({ memory: 2, config: 1 })

            await system.refresh.click()

            await expect.poll(() => loads.config).toBe(2)
            expect(loads.memory).toBe(2)
        })

        await test.step('with ?refresh the open tab loads by itself and keeps the focus in the list', async () => {
            await page.goto('/dashboard/system/stores/http/CRM%20API?refresh=1')
            await expect(system.heading('CRM API')).toBeVisible()
            await system.entry('kafka/Orders').focus()
            const before = loads.memory

            await page.clock.fastForward(3000)

            await expect.poll(() => loads.memory).toBeGreaterThan(before)
            await expect(system.entry('kafka/Orders')).toBeFocused()
            await expect(system.entry('http/CRM API')).toHaveAttribute('aria-current', 'page')
            expect(loads.config).toBe(2)
        })

        await test.step('a lost connection shows the banner of the dashboard only, the old values stay and are dimmed', async () => {
            await page.goto('/dashboard/system/startup')
            const table = system.left.getByRole('table').first()
            await expect(table).toBeVisible()

            await page.route('**/api/system/config', route => route.abort('connectionrefused'))
            await page.route('**/api/info', route => route.abort('connectionrefused'))
            await page.clock.fastForward(5000)
            await system.refresh.click()

            await expect(page.getByRole('status').filter({ hasText: 'Connection lost' })).toBeVisible()
            await expect(page.getByRole('alert')).toHaveCount(0)
            await expect(table).toBeVisible()
            await expect(table).toHaveCSS('opacity', '0.5')
        })
    })
})

test.describe('System: links of the overview', () => {
    test('uptime and memory in the heading of the overview lead to the view', async ({ page }) => {
        const system = new SystemModel(page)
        const { runtime } = new OverviewModel(page)
        await page.goto('/dashboard')

        await test.step('uptime', async () => {
            await runtime.getByRole('link', { name: /^Uptime / }).click()

            await expect(page).toHaveURL(/\/dashboard\/system$/)
            await expect(system.overviewEntry).toHaveAttribute('aria-current', 'page')
        })

        await test.step('memory', async () => {
            await page.goBack()
            await expect(runtime).toBeVisible()

            await runtime.getByRole('link', { name: /^Memory / }).click()

            await expect(page).toHaveURL(/\/dashboard\/system$/)
            await expect(system.overviewEntry).toHaveAttribute('aria-current', 'page')
        })
    })
})
