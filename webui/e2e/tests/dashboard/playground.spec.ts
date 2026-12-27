import { readFileSync } from 'node:fs'
import type { Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'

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
        scripts: region.getByRole('list', { name: 'Scripts' }),
        outputLines: region.getByTestId('output-line'),
        run: region.getByRole('button', { name: 'Run', exact: true }),
        async open() {
            await page.goto('/dashboard/playground')
            await expect(region).toBeVisible()
        },
        async create(name: string) {
            await region.getByRole('button', { name: 'New' }).click()
            await region.getByRole('menuitem', { name: 'Empty' }).click()
            await region.getByRole('textbox', { name: 'Name' }).fill(name)
            await region.getByRole('button', { name: 'Create' }).click()
            await expect(region.getByRole('heading', { name })).toBeVisible()
        },
        async type(text: string) {
            await editor.locator('.monaco-editor').waitFor()
            await editor.locator('.view-lines').click()
            await page.keyboard.insertText(text)
        },
    }
}

// The option --api-playground is on: the info of Mokapi says so
async function enablePlayground(page: Page) {
    await page.route('**/api/info', route => route.fulfill({
        json: { version: '0.11.0', activeServices: ['http', 'kafka', 'ldap', 'mail', 'mqtt', 'websocket'], search: { enabled: true }, playground: { enabled: true } }
    }))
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

    test('a new script can be renamed and deleted, and drafts survive a reload', async ({ page }) => {
        const playground = usePlayground(page)
        await playground.open()
        await playground.create('orders.ts')
        await playground.create('sensors.js')
        await expect(playground.scripts.getByRole('listitem')).toHaveText(['orders.ts', 'sensors.js'])

        await playground.region.getByRole('button', { name: 'Rename' }).click()
        await playground.region.getByRole('textbox', { name: 'Name' }).fill('devices.js')
        await playground.region.getByRole('form', { name: 'Script name' }).getByRole('button', { name: 'Rename' }).click()
        await expect(playground.scripts.getByRole('listitem')).toHaveText(['orders.ts', 'devices.js'])

        await page.reload()
        await expect(playground.scripts.getByRole('listitem')).toHaveText(['orders.ts', 'devices.js'])

        await playground.scripts.getByRole('button', { name: 'devices.js' }).click()
        await playground.region.getByRole('button', { name: 'Delete' }).click()
        await expect(playground.scripts.getByRole('listitem')).toHaveText(['orders.ts'])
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
            const orders = playground.scripts.getByRole('listitem').filter({ hasText: 'orders.ts' })
            await expect(orders.getByRole('img', { name: 'running' })).toBeVisible()
            await expect(playground.region.getByLabel('Status')).toHaveText('running')
            await expect(playground.editor).toContainText('order requested')
            await expect(playground.region.getByTestId('playground-hint')).toHaveCount(0)
            await expect(playground.run).toBeEnabled()
        })

        await test.step('Run sends the source of the editor', async () => {
            const request = page.waitForRequest(r => r.method() === 'PUT' && r.url().endsWith('/api/playground/scripts/orders.ts'))
            await playground.run.click()

            expect((await request).postDataJSON().source).toContain("on('http'")
        })
    })

    test('a line of a handler links to its event', async ({ page }) => {
        const playground = usePlayground(page)
        await playground.open()

        await test.step('the output shows the lines of the script', async () => {
            await expect(playground.outputLines).toHaveCount(3)
            await expect(playground.outputLines.nth(0)).toContainText('script loaded')
            await expect(playground.outputLines.nth(1)).toContainText('warn')
            await expect(playground.outputLines.nth(1)).toContainText('no order id in the request')
        })

        await test.step('the line of a handler leads to its event', async () => {
            await playground.outputLines.nth(2).getByRole('link', { name: 'View event' }).click()

            await expect(page).toHaveURL(/\/dashboard\/http\/requests\/9e058601-562a-4063-a3b2-066ba624893a/)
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

        await expect(playground.scripts.getByRole('img', { name: 'error' })).toBeVisible()
        await expect(playground.region.getByLabel('Status')).toHaveText('error')
        await expect(playground.editor.locator('.squiggly-error')).toBeVisible()
    })
})

test.describe('Playground New menu', () => {
    test('opens right below the New button, aligned to its right edge and inside the viewport (375px)', async ({ page }) => {
        const viewport = { width: 375, height: 667 }
        await page.setViewportSize(viewport)
        const playground = usePlayground(page)
        await playground.open()
        await playground.region.getByRole('button', { name: 'New' }).click()

        const button = (await playground.region.getByRole('button', { name: 'New' }).boundingBox())!
        const menu = (await playground.region.getByRole('menu', { name: 'New' }).boundingBox())!

        // Bootstrap leaves a gap of 2px between toggle and menu
        expect(menu.y).toBeGreaterThanOrEqual(button.y + button.height)
        expect(menu.y).toBeLessThanOrEqual(button.y + button.height + 4)
        expect(Math.abs(menu.x + menu.width - (button.x + button.width))).toBeLessThanOrEqual(2)
        expect(menu.x).toBeGreaterThanOrEqual(0)
        expect(menu.x + menu.width).toBeLessThanOrEqual(viewport.width)
    })
})

test.describe('Playground templates', () => {
    async function openTemplates(page: Page) {
        const playground = usePlayground(page)
        await playground.open()
        await playground.region.getByRole('button', { name: 'New' }).click()
        await playground.region.getByRole('menuitem', { name: 'Template...' }).click()
        const dialog = page.locator('#playground-template')
        await expect(dialog.getByRole('heading', { name: 'New script from a template' })).toBeVisible()
        return { playground, dialog }
    }

    test('inserts a template filled with an operation of a loaded API', async ({ page }) => {
        const { playground, dialog } = await openTemplates(page)
        await dialog.getByLabel('HTTP operation').selectOption('Swagger Petstore · POST /pet/{petId}')
        await expect(dialog.getByLabel('Name')).toHaveValue('change-response.ts')
        await dialog.getByRole('button', { name: 'Create' }).click()

        await expect(playground.region.getByRole('heading', { name: 'change-response.ts' })).toBeVisible()
        await expect(playground.scripts.getByRole('listitem')).toHaveText(['change-response.ts'])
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
                await playground.open()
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
