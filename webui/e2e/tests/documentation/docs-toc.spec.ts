import type { Page } from '@playwright/test'
import { expect, test } from '@playwright/test'

const dashboardApi = '/docs/configuration/dashboard-api'
const cliFlags = '/docs/configuration/static/cli-flags'

function useToc(page: Page) {
    const toc = page.getByRole('navigation', { name: 'On this page' })
    return {
        toc,
        entry: (name: string) => toc.getByRole('link', { name, exact: true }),
        entries: toc.getByRole('link'),
        current: toc.locator('a[aria-current="location"]'),
    }
}

// WCAG contrast ratio of two computed colors ("rgb(r, g, b)")
function contrast(a: string, b: string) {
    const luminance = (rgb: string) => {
        const [r, g, bl] = rgb.match(/\d+(\.\d+)?/g)!.slice(0, 3).map((v) => {
            const c = Number(v) / 255
            return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
        }) as [number, number, number]
        return 0.2126 * r + 0.7152 * g + 0.0722 * bl
    }
    const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number]
    return (hi + 0.05) / (lo + 0.05)
}

async function headerBottom(page: Page) {
    return page.locator('header').evaluate((h) => h.getBoundingClientRect().bottom)
}

// the smooth scroll to a heading is over when the position stops changing
async function scrollSettled(page: Page) {
    let last = -1
    await expect.poll(async () => {
        const y = await page.evaluate(() => window.scrollY)
        const settled = y === last
        last = y
        return settled
    }, { intervals: [300] }).toBe(true)
}

// scrolls instantly, so the test doesn't wait for the smooth scroll of the page
async function scrollHeadingBelowHeader(page: Page, heading: string) {
    const offset = await headerBottom(page)
    await page.locator(`[id="${heading}"]`).evaluate((el, top) => {
        window.scrollTo({ top: el.getBoundingClientRect().top + window.scrollY - top, behavior: 'instant' })
    }, offset)
}

test.describe('On this page', () => {

    test.describe('at 1400px', () => {
        test.use({ viewport: { width: 1400, height: 900 } })

        test('lists the h2 and h3 headings of the page in document order', async ({ page }) => {
            await page.goto(dashboardApi)
            const { toc, entries } = useToc(page)

            await expect(toc).toBeVisible()
            await expect(toc.getByText('On this page', { exact: true })).toBeVisible()
            await expect(entries).toHaveText([
                'Filter events',
                'Runs of one job',
                'Failed events',
                'Validation errors',
                'Search',
                'LDAP entry',
                'Configs',
                'System memory',
                'Values that can be missing',
                'Event stores',
                'Search index',
                'Startup configuration',
                'Secrets',
                'Override an operation',
                'Validate a request and response',
                'Result',
                'Partial responses',
                'Finding the operation',
                'What is checked',
                'Status codes',
                'CORS',
                'Validate a WebSocket message',
                'Message result',
                'Finding the channel',
                'Choosing the message',
                'Message status codes',
                'Stream messages',
            ])
        })

        test('h3 entries are indented compared to h2 entries', async ({ page }) => {
            await page.goto(dashboardApi)
            const { entry } = useToc(page)

            const h2 = (await entry('Validate a request and response').boundingBox())!
            const h3 = (await entry('Result').boundingBox())!
            expect(h3.x).toBeGreaterThan(h2.x)
        })

        test('is placed right of the content', async ({ page }) => {
            await page.goto(dashboardApi)
            const { toc } = useToc(page)

            const content = (await page.locator('.content').boundingBox())!
            const column = (await toc.boundingBox())!
            expect(column.x).toBeGreaterThanOrEqual(content.x + content.width)
            expect(column.x + column.width).toBeLessThanOrEqual(1400)
        })

        test('shows the text of inline code without markup', async ({ page }) => {
            await page.goto(cliFlags)
            const { entry } = useToc(page)

            await expect(entry('javascript.modules')).toBeVisible()
        })

        test('a page with fewer than 2 h2/h3 headings shows no column', async ({ page }) => {
            await page.goto('/docs/javascript-api/mokapi-kafka/message')

            await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
            await expect(useToc(page).toc).toHaveCount(0)
        })

        test('a click on an entry sets the hash, scrolls below the header and marks the entry', async ({ page }) => {
            await page.goto(dashboardApi)
            const { entry } = useToc(page)
            const heading = page.getByRole('heading', { name: 'Partial responses', level: 3 })
            await expect(heading).not.toBeInViewport()

            await entry('Partial responses').click()

            await expect(page).toHaveURL(/\/docs\/configuration\/dashboard-api#partial-responses$/)
            await expect(heading).toBeInViewport()
            await expect.poll(async () => (await heading.boundingBox())!.y).toBeGreaterThan(await headerBottom(page) - 1)
            await expect(entry('Partial responses')).toHaveAttribute('aria-current', 'location')
        })

        test('a click on an entry keeps the page: the selected tab stays and the content is not mounted again', async ({ page }) => {
            await page.goto('/docs/http/patching')
            await page.waitForFunction(() => '__vue_app__' in document.getElementById('app')!)
            const { entry } = useToc(page)
            const group = page.locator('.content .code').first()
            await group.getByRole('tab', { name: 'Result' }).click()
            await expect(group.getByRole('tabpanel', { name: 'Result' })).toBeVisible()
            await page.locator('.content').evaluate((el) => { (el as HTMLElement & { sameNode?: boolean }).sameNode = true })

            await entry('Parameters').click()

            await expect(page).toHaveURL(/\/docs\/http\/patching#parameters$/)
            await expect(entry('Parameters')).toHaveAttribute('aria-current', 'location')
            await expect(group.getByRole('tab', { name: 'Result' })).toHaveAttribute('aria-selected', 'true')
            await expect(group.getByRole('tabpanel', { name: 'Result' })).toBeVisible()
            expect(await page.locator('.content').evaluate((el) => (el as HTMLElement & { sameNode?: boolean }).sameNode)).toBe(true)
        })

        test('after Enter on an entry the next Tab goes to the next entry', async ({ page }) => {
            await page.goto('/docs/http/patching')
            await page.waitForFunction(() => '__vue_app__' in document.getElementById('app')!)
            const { entry } = useToc(page)
            await entry('Parameters').press('Enter')
            await expect(page).toHaveURL(/\/docs\/http\/patching#parameters$/)
            await expect(entry('Parameters')).toHaveAttribute('aria-current', 'location')

            await page.keyboard.press('Tab')
            await expect(entry('Security')).toBeFocused()
        })

        test('the entry of the last section is marked after a click although it cannot reach the top', async ({ page }) => {
            await page.goto(dashboardApi)
            const { entry, current } = useToc(page)

            await entry('Message status codes').click()
            await expect(page).toHaveURL(/#message-status-codes$/)
            await expect(current).toHaveCount(1)
            await expect(entry('Message status codes')).toHaveAttribute('aria-current', 'location')
        })

        test('the entry of a link with a hash is marked, until the reader scrolls', async ({ page }) => {
            await page.goto(`${dashboardApi}#cors`)
            const { entry } = useToc(page)

            await expect(entry('CORS')).toHaveAttribute('aria-current', 'location')

            await page.mouse.move(600, 400)
            await page.mouse.wheel(0, -1500)

            await expect(entry('CORS')).not.toHaveAttribute('aria-current', 'location')
        })

        test('back returns to the previous position', async ({ page }) => {
            await page.goto(dashboardApi)
            const { entry } = useToc(page)
            await entry('Partial responses').click()
            await expect(page).toHaveURL(/#partial-responses$/)
            await scrollSettled(page)
            const position = await page.evaluate(() => window.scrollY)
            await entry('Status codes').click()
            await expect(page).toHaveURL(/#status-codes$/)
            await scrollSettled(page)
            expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(position)

            await page.goBack()

            await expect(page).toHaveURL(/#partial-responses$/)
            await scrollSettled(page)
            expect(await page.evaluate(() => window.scrollY)).toBe(position)
        })

        test('scrolling marks the entry of the current section', async ({ page }) => {
            await page.goto(dashboardApi)
            const { entry, current } = useToc(page)

            await expect(current).toHaveText('Filter events')

            await scrollHeadingBelowHeader(page, 'what-is-checked')
            await expect(current).toHaveText('What is checked')
            await expect(entry('What is checked')).toHaveAttribute('aria-current', 'location')

            await scrollHeadingBelowHeader(page, 'finding-the-operation')
            await expect(current).toHaveText('Finding the operation')
        })

        test('the column stays below the header and scrolls on its own', async ({ page }) => {
            await page.setViewportSize({ width: 1400, height: 500 })
            await page.goto(cliFlags)
            const { toc } = useToc(page)
            await expect(toc).toBeVisible()
            await page.evaluate(() => window.scrollTo({ top: 600, behavior: 'instant' }))

            // the header grows when the promo banner appears, so compare with its current bottom
            await expect.poll(async () => Math.abs((await toc.boundingBox())!.y - await headerBottom(page))).toBeLessThan(1)
            const box = (await toc.boundingBox())!
            expect(box.y + box.height).toBeLessThanOrEqual(500)
            expect(await toc.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true)

            await toc.hover()
            await page.mouse.wheel(0, 400)
            await expect.poll(() => toc.evaluate((el) => el.scrollTop)).toBeGreaterThan(0)
        })
    })

    test.describe('themes at 1400px', () => {
        test.use({ viewport: { width: 1400, height: 900 } })

        async function colorsIn(page: Page, theme: 'dark' | 'light') {
            await page.addInitScript((value) => localStorage.setItem('theme', value), theme)
            await page.goto(`${dashboardApi}#cors`)
            const { toc, entry } = useToc(page)
            await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
            await expect(toc).toBeVisible()
            await expect(entry('CORS')).toHaveAttribute('aria-current', 'location')

            const color = (link: ReturnType<typeof entry>) => link.evaluate((el) => getComputedStyle(el).color)
            return {
                inactive: await color(entry('Result')),
                active: await color(entry('CORS')),
                background: await page.locator('body').evaluate((el) => getComputedStyle(el).backgroundColor),
            }
        }

        test('the dark theme shows readable entries that differ from the light theme', async ({ page, browser }) => {
            const dark = await colorsIn(page, 'dark')
            const lightPage = await (await browser.newContext({ viewport: { width: 1400, height: 900 } })).newPage()
            const light = await colorsIn(lightPage, 'light')

            for (const colors of [dark, light]) {
                expect(colors.inactive).not.toBe(colors.active)
                expect(colors.inactive).not.toBe(colors.background)
                expect(colors.active).not.toBe(colors.background)
                expect(contrast(colors.inactive, colors.background)).toBeGreaterThan(4.5)
                expect(contrast(colors.active, colors.background)).toBeGreaterThan(4.5)
            }
            expect(dark.inactive).not.toBe(light.inactive)
            expect(dark.active).not.toBe(light.active)
            expect(dark.background).not.toBe(light.background)
        })
    })

    test.describe('below 1400px', () => {
        test.use({ viewport: { width: 1399, height: 900 } })

        test('shows no column and keeps the position of the content', async ({ page }) => {
            await page.goto(dashboardApi)
            await expect(page.locator('.content')).toBeVisible()
            const { toc } = useToc(page)

            await expect(toc).toBeHidden()
            const at1399 = (await page.locator('.content').boundingBox())!

            await page.setViewportSize({ width: 1200, height: 900 })
            const at1200 = (await page.locator('.content').boundingBox())!

            expect(at1399.x).toBe(at1200.x)
            expect(at1399.width).toBe(at1200.width)
            expect(await page.locator('main').evaluate((m) => getComputedStyle(m).gridTemplateColumns.split(' ').length)).toBe(2)
        })
    })

    test.describe('heading links', () => {
        test.use({ viewport: { width: 1400, height: 700 } })

        const links = [
            { path: dashboardApi, id: 'partial-responses' },
            { path: '/docs/configuration/dynamic/git', id: 'tempdir' },
            { path: '/docs/configuration/dynamic/git', id: 'referencing-repository-files' },
            { path: '/docs/configuration/dynamic/overview', id: 'several-files-for-one-api' },
            { path: '/docs/configuration/use-cases/sample-data', id: 'random-data' },
            { path: '/docs/http/export-bruno', id: 'environments' },
            { path: '/docs/websocket/export-bruno', id: 'environments' },
            { path: cliFlags, id: 'log-level' },
            { path: '/docs/mail/client', id: '1-access-account-setup-in-your-email-client' },
        ]

        for (const { path, id } of links) {
            test(`${path}#${id} scrolls to its heading`, async ({ page }) => {
                await page.goto(`${path}#${id}`)

                const target = page.locator(`[id="${id}"]`)
                await expect(target).toBeInViewport()
                await expect.poll(async () => (await target.boundingBox())!.y).toBeGreaterThan(await headerBottom(page) - 1)
            })
        }

        test('an entry with an ID that starts with a digit scrolls to its heading', async ({ page }) => {
            await page.goto('/docs/mail/client')
            const { entry } = useToc(page)

            await entry('1. Access Account Setup in Your Email Client').click()

            await expect(page).toHaveURL(/#1-access-account-setup-in-your-email-client$/)
            await expect(page.getByRole('heading', { name: '1. Access Account Setup in Your Email Client' })).toBeInViewport()
            await expect(page.getByRole('heading', { name: '1. Access Account Setup in Your Email Client' })).toHaveAttribute('id', '1-access-account-setup-in-your-email-client')
        })

        test('every id on the CLI flags page is unique', async ({ page }) => {
            await page.goto(cliFlags)
            await expect(page.getByRole('heading', { level: 1 })).toBeVisible()

            const duplicates = await page.evaluate(() => {
                const seen = new Set<string>()
                const duplicates: string[] = []
                for (const el of document.querySelectorAll('.content :is(h1, h2, h3, h4, h5, h6, a)[id]')) {
                    if (seen.has(el.id)) duplicates.push(el.id)
                    seen.add(el.id)
                }
                return duplicates
            })
            expect(duplicates).toEqual([])
        })

        test('duplicate headings get a numbered suffix', async ({ page }) => {
            await page.goto('/docs/configuration/dynamic/git')
            await expect(page.getByRole('heading', { level: 1 })).toBeVisible()

            // "Pull Interval" is a heading in two sections of the page
            const ids = await page.locator('.content h3').evaluateAll((hs) => hs.map((h) => h.id).filter((id) => id.startsWith('pull-interval')))
            expect(ids).toEqual(['pull-interval', 'pull-interval-1'])
        })
    })
})
