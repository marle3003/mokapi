import { readFileSync } from 'node:fs'
import type { Locator, Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'
import { enablePlayground } from '../helpers/playground'

// the room that the activity bar and the sidebar take from the window
const sidebarAndActivityBar = 56 + 280

test.describe('Playground entry', () => {
    test('opens from the Activity Bar', async ({ page }) => {
        await page.goto('/dashboard')
        await layoutLocators(page).activityBar.getByRole('link', { name: 'Playground' }).click()

        await expect(page).toHaveURL(/\/dashboard\/playground/)
        await expect(page.getByRole('region', { name: 'Playground' })).toBeVisible()
    })
})

function usePlayground(page: Page) {
    const region = page.getByRole('region', { name: 'Playground' })
    const editor = region.getByLabel('Script editor')
    return {
        region,
        editor,
        scripts: region.getByRole('list', { name: 'Your scripts' }),
        output: region.getByRole('region', { name: 'Output' }),
        border: region.getByRole('separator', { name: 'Width of the output' }),
        // an entry of the output: a load, a request, a message or a job run
        entries: region.getByTestId('output-entry'),
        scroller: region.getByRole('group', { name: 'Output entries' }),
        // Script / Output, shown below 760 px
        sides: region.getByRole('group', { name: 'Show' }),
        run: region.getByRole('button', { name: /^Run( again)?$/ }),
        // the name of the open script, the button of the switcher
        script: (name: string) => region.getByRole('button', { name, exact: true }),
        // the start page, or the script of the address
        async open(script?: string) {
            await page.goto(script ? `/dashboard/playground/${script}` : '/dashboard/playground')
            await expect(region).toBeVisible()
        },
        // from the start page: Empty script opens the new script
        async create(name: string) {
            await region.getByRole('button', { name: 'Empty script' }).click()
            const dialog = page.getByRole('dialog')
            await dialog.getByRole('textbox', { name: 'Name' }).fill(name)
            await dialog.getByRole('button', { name: 'Create' }).click()
            await expect(region.getByRole('button', { name, exact: true })).toBeVisible()
        },
        // where the entry with the text is, relative to the list. Both are read in one call: the layout must not change between them.
        offsetOf: (text: string) => page.evaluate(text => {
            const scroller = document.querySelector('.output-scroll')!
            const entry = [...document.querySelectorAll('[data-testid=output-entry]')].find(e => e.textContent!.includes(text))!
            return entry.getBoundingClientRect().top - scroller.getBoundingClientRect().top
        }, text),
        async backToStart() {
            await region.getByRole('link', { name: 'Playground' }).click()
            await expect(page).toHaveURL(/\/dashboard\/playground$/)
        },
        async chooseFromMenu(item: string) {
            await region.getByRole('button', { name: 'More actions' }).click()
            await region.getByRole('menuitem', { name: item }).click()
        },
        async type(text: string) {
            await editor.locator('.monaco-editor').waitFor()
            await editor.locator('.view-lines').click()
            await page.keyboard.insertText(text)
        },
    }
}

test.describe('Playground with the option off', () => {
    test('Download saves the editor content with the name of the script', async ({ page }) => {
        const playground = usePlayground(page)
        await playground.open()
        await playground.create('orders.ts')
        await playground.type('const answer = 42')

        const download = page.waitForEvent('download')
        await playground.region.getByRole('button', { name: 'Download' }).click()

        const file = await download
        expect(file.suggestedFilename()).toBe('orders.ts')
        expect(readFileSync((await file.path())!, 'utf-8')).toBe('const answer = 42')
    })

    test('offers the functions of the Mokapi module', async ({ page }) => {
        const playground = usePlayground(page)
        await playground.open()
        await playground.create('orders.ts')
        await playground.type("import * as mokapi from 'mokapi'\n")
        await page.keyboard.type('mokapi.')
        // the TypeScript worker starts with the first request
        await page.keyboard.press('Control+Space')

        const suggestions = page.locator('.suggest-widget')
        await expect(suggestions).toBeVisible({ timeout: 20_000 })
        await expect(suggestions.getByLabel(/^on[,\s(]/).first()).toBeVisible()
        await expect(suggestions.getByLabel(/^every[,\s(]/).first()).toBeVisible()
    })

    test('a new script can be renamed and deleted with Undo, and drafts survive a reload', async ({ page }) => {
        const playground = usePlayground(page)
        await playground.open()

        await test.step('Empty script opens a new script under its own address', async () => {
            await playground.create('orders.ts')
            await playground.backToStart()
            await playground.create('sensors.js')
            await expect(page).toHaveURL(/\/dashboard\/playground\/sensors\.js$/)
        })

        await test.step('Rename puts the script under its new address, and it survives a reload', async () => {
            await playground.chooseFromMenu('Rename')
            const dialog = page.getByRole('dialog')
            await dialog.getByRole('textbox', { name: 'Name' }).fill('devices.js')
            await dialog.getByRole('button', { name: 'Rename' }).click()
            await expect(page).toHaveURL(/\/dashboard\/playground\/devices\.js$/)

            await page.reload()
            await expect(playground.script('devices.js')).toBeVisible()
        })

        await test.step('Delete leads to the start page, Undo brings the script back', async () => {
            await playground.chooseFromMenu('Delete')
            await expect(page).toHaveURL(/\/dashboard\/playground$/)
            await expect(playground.scripts.getByRole('listitem')).toHaveText([/orders\.ts/])
            await expect(playground.region.locator('.undo-region')).toContainText('devices.js deleted')

            await page.getByRole('button', { name: 'Undo' }).click()

            await expect(page).toHaveURL(/\/dashboard\/playground\/devices\.js$/)
            await expect(playground.script('devices.js')).toBeVisible()
        })
    })
})

test.describe('Playground with the option on', () => {
    test.beforeEach(async ({ page }) => {
        await enablePlayground(page)
    })

    test('lists the script that runs in Mokapi with its source', async ({ page }) => {
        const playground = usePlayground(page)
        await playground.open()

        await test.step('the script is listed as running, with its source', async () => {
            await playground.region.getByRole('button', { name: /^Show all/ }).click()
            const orders = playground.scripts.getByRole('listitem').filter({ hasText: 'orders.ts' })
            await expect(orders).toContainText('running')
            await orders.getByRole('link', { name: 'orders.ts' }).click()
            await expect(playground.region.locator('.script-header > .script-status')).toHaveText('running')
            await expect(playground.editor).toContainText('order requested')
            await expect(playground.region.getByRole('note')).toHaveCount(0)
            await expect(playground.run).toBeEnabled()
        })

        await test.step('Run sends the source of the editor', async () => {
            const request = page.waitForRequest(r => r.method() === 'PUT' && r.url().endsWith('/api/playground/scripts/orders.ts'))
            await playground.run.click()

            expect((await request).postDataJSON().source).toContain("on('http'")
        })
    })

    test('Ctrl/Cmd+Enter runs the script once without a new line, and cursor and focus stay while the view updates', async ({ page }) => {
        const playground = usePlayground(page)
        const runs: string[] = []
        page.on('request', r => r.method() === 'PUT' && r.url().endsWith('/api/playground/scripts/orders.ts') && runs.push(r.url()))
        // what takes the keys of Monaco: an element for text input (EditContext) or a textarea
        const inputArea = playground.editor.locator('.native-edit-context, textarea.inputarea')
        await playground.open('orders.ts')
        await playground.editor.locator('.monaco-editor').waitFor()
        const lineCount = () => playground.editor.locator('.line-numbers').count()
        const lines = await lineCount()

        await test.step('in the editor it runs the script and does not insert a line', async () => {
            await playground.editor.locator('.view-lines').click()
            await page.keyboard.press('ControlOrMeta+Enter')

            await expect.poll(() => runs.length).toBe(1)
            await expect(playground.run).toBeEnabled()
            expect(runs).toHaveLength(1)
            expect(await lineCount()).toBe(lines)
        })

        await test.step('with the focus on a button of the header it runs it too', async () => {
            await playground.region.getByRole('button', { name: 'Download' }).focus()
            await page.keyboard.press('ControlOrMeta+Enter')

            await expect.poll(() => runs.length).toBe(2)
        })

        await test.step('the cursor and the focus stay over several updates of the list', async () => {
            await playground.editor.locator('.view-lines').click()
            await page.keyboard.insertText('X')
            for (let i = 0; i < 2; i++) await page.waitForResponse(r => r.url().endsWith('/api/playground/scripts'))

            await expect(playground.editor.locator('.monaco-editor.focused')).toBeVisible()
            await page.keyboard.insertText('Y')
            await expect(playground.editor).toContainText('XY')
        })

        await test.step('the cursor is where it was after the script was left and opened again', async () => {
            await playground.backToStart()
            await page.goBack()
            await playground.editor.locator('.monaco-editor').waitFor()
            await inputArea.focus()
            await page.keyboard.insertText('Z')

            await expect(playground.editor).toContainText('XYZ')
        })
    })

    test('the notices above the editor: a load error leads to its line, changes can be discarded, the option off says how to turn it on', async ({ page, context }) => {
        const playground = usePlayground(page)
        const notices = playground.region.locator('.script-notices')

        await test.step('a script that failed to load shows the reason, Go to line puts the cursor on the marked line', async () => {
            await playground.open('pricing.js')
            const failed = notices.getByRole('alert')
            await expect(failed).toContainText('Script failed')
            await expect(failed).toContainText('Line 2: SyntaxError: Unexpected token =')

            await failed.getByRole('button', { name: 'Go to line 2' }).click()

            await expect(playground.editor.locator('.active-line-number')).toHaveText('2')
        })

        await test.step('a change shows which version runs, Discard changes brings it back', async () => {
            await playground.open('orders.ts')
            await playground.type('// my change')
            const changed = notices.getByRole('status')
            await expect(changed).toContainText(/You changed the script\. Mokapi still runs the version of \d\d:\d\d:\d\d\./)

            await changed.getByRole('button', { name: 'Discard changes' }).click()

            await expect(changed).toHaveCount(0)
            await expect(playground.editor).not.toContainText('// my change')
            await expect(playground.editor).toContainText('order requested')
        })

        await test.step('without the option the notice gives the command to copy and links the security note', async () => {
            await context.grantPermissions(['clipboard-read', 'clipboard-write'])
            // the later route wins, and the answer comes from Mokapi: the option is off
            await page.route('**/api/info', route => route.continue())
            await playground.open('orders.ts')
            const off = notices.getByRole('note')
            await expect(off).toContainText('Running scripts is turned off. Restart Mokapi with mokapi --api-playground')
            await expect(playground.run).toBeDisabled()
            await expect(off.getByRole('link', { name: 'Security note' })).toHaveAttribute('href', /\/docs\/configuration\/local-setup#script-playground$/)

            await off.getByRole('button', { name: 'Copy' }).click()

            expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('mokapi --api-playground')
        })
    })

    test('every load and request has an entry, also one that logged nothing, and its link opens a new dashboard tab', async ({ page }) => {
        const playground = usePlayground(page)
        const { tabs, tab } = layoutLocators(page)
        await playground.open('orders.ts')
        const request = playground.entries.nth(1)

        await test.step('the newest entry is on top, a request that logged nothing says so', async () => {
            await expect(playground.entries).toHaveCount(3)
            await expect(playground.entries.nth(0)).toContainText('GET /requestWithParams')
            await expect(playground.entries.nth(0)).toContainText('No output')
            await expect(request).toContainText('POST /pet')
            await expect(request).toContainText('order requested')
            await expect(playground.entries.nth(2)).toContainText('Script loaded')
            await expect(playground.entries.nth(2)).toContainText('warn no order id in the request')
        })

        await test.step('a click on the request opens it in a new tab, the script stays open in its own', async () => {
            const before = await tabs.count()
            await request.getByRole('link').click()

            await expect(page).toHaveURL(/\/dashboard\/http\/requests\/9e058601-562a-4063-a3b2-066ba624893a$/)
            await expect(tabs).toHaveCount(before + 1)
            await tab('orders.ts').click()
            await expect(page).toHaveURL(/\/dashboard\/playground\/orders\.ts$/)
            await expect(playground.editor).toBeVisible()
            await expect(playground.entries).toHaveCount(3)
        })

        await test.step('Enter and Ctrl click open one tab each, not two', async () => {
            const before = await tabs.count()
            await request.getByRole('link').focus()
            await page.keyboard.press('Enter')
            await expect(tabs).toHaveCount(before + 1)

            await tab('orders.ts').first().click()
            await request.getByRole('link').click({ modifiers: ['ControlOrMeta'] })
            await expect(tabs).toHaveCount(before + 2)
        })
    })

    test('marks the line of a load error', async ({ page }) => {
        await page.route('**/api/playground/scripts', route => route.fulfill({
            json: [{
                name: 'broken.js',
                source: "const a = 1\nconst = 2\n",
                status: 'error',
                error: { message: 'SyntaxError: Unexpected token =', line: 2, column: 7 }
            }]
        }))
        const playground = usePlayground(page)
        await playground.open()

        const broken = playground.scripts.getByRole('listitem').filter({ hasText: 'broken.js' })
        await expect(broken).toContainText('failed')
        await expect(broken).toContainText('Line 2: SyntaxError: Unexpected token =')
        await broken.getByRole('link', { name: 'broken.js' }).click()
        await expect(playground.region.locator('.script-header > .script-status')).toHaveText('failed')
        await expect(playground.editor.locator('.squiggly-error')).toBeVisible()
    })

    test('a long output is cut and can be opened, an entry whose event is gone keeps its lines, a long URL wraps', async ({ page }) => {
        const playground = usePlayground(page)
        await playground.open('payments.ts')
        const payment = playground.entries.filter({ hasText: 'payment declined' })
        const lines = payment.getByTestId('output-line')

        await test.step('the header counts the errors of the lines and the failed load, each once', async () => {
            await expect(playground.output.getByRole('heading', { name: 'Output' })).toBeVisible()
            await expect(playground.output.locator('.playground-output-errors')).toHaveText('3 errors')
        })

        await test.step('28 lines are cut after five, the error stays and says what is left out before it', async () => {
            await expect(lines).toHaveText(['step 1 of the payment', 'step 2 of the payment', 'step 3 of the payment', 'step 4 of the payment',
                'step 5 of the payment', 'error payment declined: card expired'])
            await expect(payment.getByText('14 lines hidden')).toBeVisible()
            await expect(payment.getByRole('button', { name: 'Show 22 more' })).toHaveAttribute('aria-expanded', 'false')
        })

        await test.step('Show 22 more opens all lines, Show less cuts them again', async () => {
            await payment.getByRole('button', { name: 'Show 22 more' }).click()
            await expect(lines).toHaveCount(28)
            await expect(payment.getByRole('button', { name: 'Show less' })).toHaveAttribute('aria-expanded', 'true')

            await payment.getByRole('button', { name: 'Show less' }).click()
            await expect(lines).toHaveCount(6)
        })

        await test.step('an event that Mokapi no longer has says so and has no link, its lines stay', async () => {
            const gone = playground.entries.filter({ hasText: 'order archived' })
            await expect(gone).toContainText('Event no longer available')
            await expect(gone.getByRole('link')).toHaveCount(0)
        })

        await test.step('a URL without a break wraps at every width, nothing scrolls sideways', async () => {
            const long = playground.entries.filter({ hasText: 'label printed' })
            await expect(long.getByRole('link')).toContainText('/pet/' + 'x'.repeat(240) + '?verbose=true')
            const overflow = () => page.evaluate(() => {
                const out = document.querySelector('.output-scroll')!
                return [out.scrollWidth - out.clientWidth, document.documentElement.scrollWidth - document.documentElement.clientWidth]
            })
            expect(await overflow()).toEqual([0, 0])

            await page.setViewportSize({ width: 390, height: 800 })
            await playground.sides.getByRole('button', { name: /^Output/ }).click()
            await expect(long).toBeVisible()
            expect(await overflow()).toEqual([0, 0])
        })
    })

    test('a live update keeps what the user reads: the top stays on top, an opened entry, its focus and the scroll position stay', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 520 })
        const playground = usePlayground(page)
        await playground.open('ticker.js')
        const scrollTop = () => playground.scroller.evaluate(el => el.scrollTop)
        const load = playground.entries.filter({ hasText: 'Script loaded' })
        const moreOrLess = load.getByRole('button', { name: /^Show/ })
        // where the load is, relative to the list: what the user reads stays at this height
        const loadOffset = () => playground.offsetOf('Script loaded')
        const entryCount = () => playground.entries.count()

        await test.step('the list is at its top and stays there while entries arrive, the newest is on top', async () => {
            await expect.poll(entryCount).toBeGreaterThanOrEqual(7)
            const first = await entryCount()

            await expect.poll(entryCount).toBeGreaterThan(first)

            expect(await scrollTop()).toBe(0)
            await expect(playground.entries.first()).toContainText(/\/pet\/\d+/)
        })

        await test.step('scrolled to the load, an opened entry stays opened, in focus and at its place', async () => {
            await playground.scroller.evaluate(el => { el.scrollTop = el.scrollHeight })
            await moreOrLess.click()
            await expect(moreOrLess).toHaveText('Show less')
            const place = await loadOffset()
            const scrolled = await scrollTop()
            const count = await entryCount()

            await expect.poll(entryCount).toBeGreaterThanOrEqual(count + 2)

            await expect(moreOrLess).toBeFocused()
            await expect(moreOrLess).toHaveAttribute('aria-expanded', 'true')
            expect(Math.abs(await loadOffset() - place)).toBeLessThanOrEqual(1)
            expect(await scrollTop()).toBeGreaterThan(scrolled)
        })

        await test.step('it is where it was after the output was hidden below 760 px and shown again', async () => {
            const place = await loadOffset()
            await page.setViewportSize({ width: 700 + sidebarAndActivityBar, height: 520 })
            await expect(playground.output).toBeHidden()
            const hiddenAt = await entryCount()
            await expect.poll(entryCount, { message: 'entries arrive while the output is hidden' }).toBeGreaterThanOrEqual(hiddenAt + 2)

            await playground.sides.getByRole('button', { name: /^Output/ }).click()

            await expect(load).toBeVisible()
            // the position is put back when the browser tells the size, before it paints but after the click
            await expect.poll(async () => Math.abs(await loadOffset() - place)).toBeLessThanOrEqual(1)
        })

        await test.step('it is where it was after the script was left and opened again', async () => {
            await page.setViewportSize({ width: 1400, height: 520 })
            // the switch is taken away with the width: measured before, the place would be about 40 px too far down
            await expect(playground.sides).toBeHidden()
            await expect(playground.output).toBeVisible()
            const place = await loadOffset()

            await playground.backToStart()
            await page.goBack()

            await expect(load).toBeVisible()
            // the position is put back when the browser tells the size, before it paints but after the click
            await expect.poll(async () => Math.abs(await loadOffset() - place)).toBeLessThanOrEqual(1)
        })
    })

    test('an answer that arrives while the script is left does not move what the user reads', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 520 })
        const playground = usePlayground(page)
        await playground.open('ticker.js')
        const load = playground.entries.filter({ hasText: 'Script loaded' })
        const loadOffset = () => playground.offsetOf('Script loaded')
        await expect.poll(() => playground.entries.count()).toBeGreaterThanOrEqual(7)
        // an entry gets its title (about 2.4 px higher) a moment after it appeared, below what is read it would move the load
        await expect(playground.entries.filter({ hasNot: page.getByRole('link') })).toHaveCount(1)
        await playground.scroller.evaluate(el => { el.scrollTop = el.scrollHeight })
        const place = await loadOffset()

        // the next poll is on its way when the user leaves, its answer comes while the start page is shown
        let onItsWay!: () => void
        const poll = new Promise<void>(resolve => { onItsWay = resolve })
        let answer!: () => void
        const answered = new Promise<void>(resolve => { answer = resolve })
        await page.route(/\/output\?since=/, async route => {
            onItsWay()
            await answered
            await route.continue()
        }, { times: 1 })
        await poll
        await playground.backToStart()
        const entryRequested = page.waitForResponse(/\/api\/events\//)
        answer()
        await entryRequested
        await page.goBack()

        await expect(load).toBeVisible()
        // the position is put back when the browser tells the size, before it paints but after the click
        await expect.poll(async () => Math.abs(await loadOffset() - place)).toBeLessThanOrEqual(1)
    })
})

test.describe('Playground addresses', () => {
    test.beforeEach(async ({ page }) => {
        await enablePlayground(page)
    })

    test('a script has its own address that survives a reload, can be pinned and is part of the history', async ({ page }) => {
        const playground = usePlayground(page)
        const { tabs, sidebar } = layoutLocators(page)

        await test.step('a direct link opens the script, also after a reload', async () => {
            await page.goto('/dashboard/playground/orders.ts')
            await expect(playground.editor).toContainText('order requested')
            await expect(tabs).toHaveText(['orders.ts'])

            await page.reload()

            await expect(playground.editor).toContainText('order requested')
            await expect(tabs).toHaveText(['orders.ts'])
        })

        await test.step('the pin leads back to the script', async () => {
            await tabs.first().getByRole('button', { name: 'Pin orders.ts' }).click()

            await expect(sidebar.getByRole('list', { name: 'Pinned' }).getByRole('link', { name: 'orders.ts' }))
                .toHaveAttribute('href', /\/dashboard\/playground\/orders\.ts$/)
        })

        await test.step('Back and Forward go between the start page and the script', async () => {
            await playground.backToStart()
            await expect(playground.editor).toHaveCount(0)

            await page.goBack()
            await expect(page).toHaveURL(/\/dashboard\/playground\/orders\.ts$/)
            await expect(playground.editor).toContainText('order requested')

            await page.goForward()
            await expect(page).toHaveURL(/\/dashboard\/playground$/)
        })
    })

    test('an unknown name says that the script is not here and leads to the start page', async ({ page }) => {
        const playground = usePlayground(page)
        await page.goto('/dashboard/playground/gone.ts')

        await expect(playground.region.getByRole('heading', { name: 'Script not found' })).toBeVisible()
        await expect(playground.region).toContainText('saved in the browser they were written in')

        await playground.region.getByRole('link', { name: 'All scripts and templates' }).click()

        await expect(page).toHaveURL(/\/dashboard\/playground$/)
        await expect(playground.region.getByRole('heading', { name: 'Script not found' })).toHaveCount(0)
    })
})

// The room of the view is the window less the activity bar (56 px) and the sidebar (280 px), two sides need 760 px of it.

test.describe('Playground layout', () => {
    test.beforeEach(async ({ page }) => {
        await enablePlayground(page)
    })

    test('script and output reach the bottom of the window and the border between them moves with mouse and keys', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 800 })
        const playground = usePlayground(page)
        await playground.open('orders.ts')
        await expect(playground.editor.locator('.monaco-editor')).toBeVisible()
        const widthOf = async (side: Locator) => (await side.boundingBox())!.width

        await test.step('both sides end at the bottom of the view, the page does not scroll', async () => {
            const view = (await page.locator('.dashboard-view').boundingBox())!
            for (const side of [playground.editor, playground.output]) {
                const box = (await side.boundingBox())!
                expect(Math.abs(box.y + box.height - (view.y + view.height))).toBeLessThanOrEqual(2)
            }
            expect(await page.locator('.dashboard-view').evaluate(el => el.scrollHeight - el.clientHeight)).toBe(0)
        })

        await test.step('the mouse moves the border, the output gets what is right of it', async () => {
            const sides = (await playground.region.locator('.split-pane-sides').boundingBox())!
            const border = (await playground.border.boundingBox())!
            await page.mouse.move(border.x + border.width / 2, border.y + 100)
            await page.mouse.down()
            await page.mouse.move(sides.x + sides.width * 0.5, border.y + 100, { steps: 5 })
            await page.mouse.up()

            await expect(playground.border).toHaveAttribute('aria-valuenow', /^(49|50|51)$/)
            expect(Math.abs(await widthOf(playground.output) - sides.width * 0.5)).toBeLessThanOrEqual(12)
        })

        await test.step('the arrow keys move it by 3 %, up to 70 %', async () => {
            await playground.border.focus()
            const before = Number(await playground.border.getAttribute('aria-valuenow'))

            await page.keyboard.press('ArrowLeft')
            await expect(playground.border).toHaveAttribute('aria-valuenow', String(before + 3))
            await page.keyboard.press('ArrowRight')
            await page.keyboard.press('ArrowRight')
            await expect(playground.border).toHaveAttribute('aria-valuenow', String(before - 3))

            for (let i = 0; i < 20; i++) await page.keyboard.press('ArrowLeft')
            await expect(playground.border).toHaveAttribute('aria-valuenow', '70')
            await expect(playground.border).toHaveAttribute('aria-valuemax', '70')
            await expect(playground.border).toHaveAttribute('aria-valuemin', '25')
        })

        await test.step('the place is the same for another script and after a reload', async () => {
            await page.goto('/dashboard/playground/payments.ts')
            await expect(playground.border).toHaveAttribute('aria-valuenow', '70')
            await page.reload()
            await expect(playground.border).toHaveAttribute('aria-valuenow', '70')
        })
    })

    test('with less than 760 px of room the switch shows either the script or its output', async ({ page }) => {
        const playground = usePlayground(page)
        const sides = page.getByRole('group', { name: 'Show' })
        const shortcut = playground.run.locator('.script-shortcut')

        await test.step('from 760 px both are shown with the shortcut in Run', async () => {
            await page.setViewportSize({ width: 760 + sidebarAndActivityBar, height: 800 })
            await playground.open('orders.ts')
            await expect(playground.editor).toBeVisible()
            await expect(playground.output).toBeVisible()
            await expect(sides).toHaveCount(0)
            await expect(shortcut).toBeVisible()
        })

        await test.step('below it the script is shown, the shortcut is gone', async () => {
            await page.setViewportSize({ width: 759 + sidebarAndActivityBar, height: 800 })
            await expect(playground.output).toBeHidden()
            await expect(playground.editor).toBeVisible()
            await expect(sides.getByRole('button', { name: 'Script' })).toHaveAttribute('aria-pressed', 'true')
            await expect(shortcut).toBeHidden()
        })

        await test.step('Output replaces the script and shows how much it has', async () => {
            await sides.getByRole('button', { name: /^Output/ }).click()
            await expect(playground.output).toBeVisible()
            await expect(playground.editor).toBeHidden()
            await expect(sides.getByRole('button', { name: 'Output 3' })).toHaveAttribute('aria-pressed', 'true')
        })

        await test.step('Go to line leaves the output for the script and puts the cursor on the marked line', async () => {
            await playground.open('pricing.js')
            await sides.getByRole('button', { name: /^Output/ }).click()
            await expect(playground.editor).toBeHidden()

            await playground.region.getByRole('button', { name: 'Go to line 2' }).click()

            await expect(sides.getByRole('button', { name: 'Script' })).toHaveAttribute('aria-pressed', 'true')
            await expect(playground.editor.locator('.active-line-number')).toHaveText('2')
        })
    })
})

test.describe('Playground menus', () => {
    test('the switcher and the menu of the actions open inside the window (375px)', async ({ page }) => {
        await enablePlayground(page)
        const viewport = { width: 375, height: 667 }
        await page.setViewportSize(viewport)
        const playground = usePlayground(page)
        await playground.open('orders.ts')

        await test.step('the switcher lists the scripts', async () => {
            await playground.script('orders.ts').click()
            const menu = playground.region.getByRole('menu', { name: 'Scripts' })
            await expect(menu.getByRole('menuitem', { name: /^orders\.ts/ })).toHaveAttribute('aria-current', 'true')
            const box = (await menu.boundingBox())!
            expect(box.x).toBeGreaterThanOrEqual(0)
            expect(box.x + box.width).toBeLessThanOrEqual(viewport.width)

            await page.keyboard.press('Escape')
            await expect(menu).toBeHidden()
            await expect(playground.script('orders.ts')).toBeFocused()
        })

        await test.step('the menu of the actions is right below its button, aligned to its right edge', async () => {
            const button = playground.region.getByRole('button', { name: 'More actions' })
            await button.click()
            const menu = playground.region.getByRole('menu', { name: 'More actions' })
            const [b, m] = [(await button.boundingBox())!, (await menu.boundingBox())!]

            expect(m.y).toBeGreaterThanOrEqual(b.y + b.height)
            expect(m.y).toBeLessThanOrEqual(b.y + b.height + 4)
            expect(Math.abs(m.x + m.width - (b.x + b.width))).toBeLessThanOrEqual(2)
            expect(m.x).toBeGreaterThanOrEqual(0)
        })
    })
})

test.describe('Playground templates', () => {
    test('inserts a template filled with an operation of a loaded API', async ({ page }) => {
        const playground = usePlayground(page)
        await playground.open()
        await playground.region.getByRole('button', { name: /^Change the response/ }).click()
        const dialog = page.getByRole('dialog')
        await expect(dialog.getByRole('heading', { name: 'Change the response (status, data)' })).toBeVisible()
        await dialog.getByLabel('HTTP operation').selectOption('Swagger Petstore · POST /pet/{petId}')
        await expect(dialog.getByLabel('Name')).toHaveValue('change-response.ts')
        await dialog.getByRole('button', { name: 'Create' }).click()

        await expect(playground.script('change-response.ts')).toBeVisible()
        await expect(page).toHaveURL(/\/dashboard\/playground\/change-response\.ts$/)
        await expect(playground.editor).toContainText("app.api('Swagger Petstore').http()")
        await expect(playground.editor).toContainText("'/pet/{petId}'")
        await expect(dialog).toBeHidden()
    })
})

// The hover of the code editor (error message of a marker) must be readable in both themes: the text
// needs WCAG AA contrast (4.5) against what is actually behind it, and the parts of the hover must not
// lie on top of each other. Colors are composed over the layers behind the text.
test.describe('Playground editor tooltip', () => {
    type Part = { text: string; color: string; background: string; ratio: number; box: { x: number; y: number; width: number; height: number } }

    async function measureHover(page: Page): Promise<Part[]> {
        return page.evaluate(() => {
            type Rgba = [number, number, number, number]
            const parse = (value: string): Rgba => {
                const [r, g, b, a = 1] = (value.match(/[\d.]+/g) ?? []).map(Number)
                return [r, g, b, a]
            }
            const over = (top: Rgba, below: Rgba): Rgba => {
                const a = top[3] + below[3] * (1 - top[3])
                const mix = (i: number) => (top[i] * top[3] + below[i] * below[3] * (1 - top[3])) / a
                return [mix(0), mix(1), mix(2), a]
            }
            const backgroundOf = (element: Element): Rgba => {
                const layers: Rgba[] = []
                for (let e: Element | null = element; e; e = e.parentElement) layers.push(parse(getComputedStyle(e).backgroundColor))
                return layers.reduceRight((below, layer) => over(layer, below), [255, 255, 255, 1] as Rgba)
            }
            const luminance = ([r, g, b]: Rgba) => {
                const channel = (c: number) => { const s = c / 255; return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4 }
                return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b)
            }
            const hover = document.querySelector('.monaco-hover:not(.hidden)')!
            const withText = [...hover.querySelectorAll('*')].filter(e => [...e.childNodes].some(n => n.nodeType === Node.TEXT_NODE && n.textContent!.trim() !== ''))
            return withText.map(e => {
                const color = over(parse(getComputedStyle(e).color), backgroundOf(e))
                const background = backgroundOf(e)
                const [light, dark] = [luminance(color), luminance(background)].sort((a, b) => b - a)
                const { x, y, width, height } = e.getBoundingClientRect()
                return {
                    text: e.textContent!.trim().slice(0, 40),
                    color: getComputedStyle(e).color,
                    background: `rgb(${background.slice(0, 3).map(Math.round).join(', ')})`,
                    ratio: Math.round(((light + 0.05) / (dark + 0.05)) * 100) / 100,
                    box: { x, y, width, height }
                }
            })
        })
    }

    const overlaps = (a: Part['box'], b: Part['box']) =>
        a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height

    for (const theme of ['light', 'dark'] as const) {
        test.describe(`${theme} theme`, () => {
            test.beforeEach(async ({ page }) => {
                await page.addInitScript(t => localStorage.setItem('theme', t), theme)
                await page.route('**/api/playground/scripts', route => route.fulfill({
                    json: [{
                        name: 'broken.js',
                        source: "const a = 1\nconst = 2\n",
                        status: 'error',
                        error: { message: 'SyntaxError: Unexpected token =', line: 2, column: 7 }
                    }]
                }))
                await enablePlayground(page)
            })

            test('the hover of an error marker is readable', async ({ page }) => {
                const playground = usePlayground(page)
                await playground.open('broken.js')
                // the squiggle lies in a layer below the text, so force skips the check that it receives
                // the pointer; the mouse still moves to the middle of the marked character. TypeScript adds
                // a marker of its own behind the one of Mokapi as soon as its worker is ready.
                const marker = playground.editor.locator('.squiggly-error').first()
                await expect(marker).toBeVisible()
                const hover = page.locator('.monaco-hover:not(.hidden)')
                // Monaco can lose a single mouse move while the language features are still starting
                await expect(async () => {
                    await marker.hover({ force: true })
                    await expect(hover).toContainText('SyntaxError: Unexpected token =', { timeout: 1000 })
                }).toPass({ timeout: 10000 })

                const parts = await measureHover(page)
                const report = JSON.stringify(parts, null, 1)
                expect(parts.filter(p => p.ratio < 4.5), `contrast below 4.5\n${report}`).toEqual([])
                const stacked = parts.filter((p, i) => parts.some((q, j) => i < j && overlaps(p.box, q.box)))
                expect(stacked, `parts on top of each other\n${report}`).toEqual([])
            })
        })
    }
})
