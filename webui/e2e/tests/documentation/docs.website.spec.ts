import type { Page } from '@playwright/test'
import { expect, test } from '../models/fixture-website'

test.describe('docs on the website', () => {

    test('images render', async ({ page }) => {
        for (const path of ['/docs/http/quick-start', '/docs/get-started/dashboard', '/docs/http/dashboard', '/docs/integrations/storybook']) {
            await test.step(path, async () => {
                await page.goto(path)
                const images = page.locator('.content img')
                await expect(images.first()).toBeVisible()
                for (const image of await images.all()) {
                    // images are lazy: they load when they come near the viewport, so scroll to each one
                    // inside the poll until it has loaded.
                    await expect.poll(() => image.evaluate((img: HTMLImageElement) => {
                        img.scrollIntoView({ block: 'center' })
                        return img.naturalWidth
                    })).toBeGreaterThan(0)
                }
            })
        }
    })

    test('thunderbird carousel images render', async ({ page }) => {
        await page.goto('/docs/mail/client')
        const images = page.locator('.carousel img')
        await expect(images).toHaveCount(4)
        // hidden slides are lazy: an image loads once its slide is shown
        const slides = page.locator('.carousel-item')
        for (let i = 0; i < 4; i++) {
            const image = slides.nth(i).locator('img')
            await expect(image).toBeVisible()
            await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)
            if (i < 3) {
                await page.locator('.carousel-control-next').click()
                // Bootstrap ignores a click while the slide transition runs
                await expect(slides.nth(i + 1)).toHaveClass(/\bactive\b/)
            }
        }
    })

    // Bootstrap listens as soon as the entry script is loaded, the app starts only after the Markdown
    // chunk of the page is loaded. Hold the chunk to click in between: the app must keep the state.
    // The chunk is named after the file of the page. The entry script asks for it after it has loaded
    // Bootstrap, so a click after that request is handled by Bootstrap (an earlier one does nothing).
    async function clickBeforeTheAppHasStarted(page: Page, path: string, markdownChunk: string, click: () => Promise<void>, expectKept: () => Promise<void>) {
        let loadMarkdown!: () => void
        let markdownRequested!: () => void
        const markdownHeld = new Promise<void>(resolve => (loadMarkdown = resolve))
        const bootstrapListens = new Promise<void>(resolve => (markdownRequested = resolve))
        await page.route(new RegExp(`/assets/${markdownChunk}-[\\w-]+\\.js$`), async route => {
            markdownRequested()
            await markdownHeld
            await route.continue()
        })
        await page.goto(path, { waitUntil: 'commit' })
        await bootstrapListens
        await click()
        await expectKept()

        loadMarkdown()
        // Vue sets __vue_app__ once the hydration is done
        await page.waitForFunction(() => '__vue_app__' in document.getElementById('app')!)
        await expectKept()
    }

    test('a click on the carousel before the app has started is kept', async ({ page }) => {
        const slides = page.locator('.carousel-item')
        await clickBeforeTheAppHasStarted(page, '/docs/mail/client', 'client',
            async () => {
                await expect(slides).toHaveCount(4)
                await page.locator('.carousel-control-next').click()
            },
            () => expect(slides.nth(1)).toHaveClass(/\bactive\b/))
    })

    test('a tab selected before the app has started is kept', async ({ page }) => {
        // docs/configuration/patching.md has a chunk with the same name, this page only loads its own
        const result = page.getByRole('tab', { name: 'Result' }).first()
        await clickBeforeTheAppHasStarted(page, '/docs/http/patching', 'patching',
            () => result.click(),
            async () => {
                await expect(result).toHaveAttribute('aria-selected', 'true')
                await expect(page.getByRole('tabpanel', { name: 'Result' }).first()).toBeVisible()
            })
    })

    test('a click on a tab whose name has a blank shows only its panel', async ({ page }) => {
        await page.goto('/docs/http/patching')
        await page.waitForFunction(() => '__vue_app__' in document.getElementById('app')!)

        const group = page.locator('.content .code').first()
        for (const name of ['Patch Config', 'Result', 'Base Config']) {
            await test.step(name, async () => {
                await group.getByRole('tab', { name }).click()
                await expect(group.getByRole('tab', { name })).toHaveAttribute('aria-selected', 'true')
                await expect(group.getByRole('tabpanel', { name })).toBeVisible()
                await expect(group.locator('.tab-pane')).toHaveCount(3)
                await expect(group.locator('.tab-pane:visible')).toHaveCount(1)
            })
        }
    })

    test('a click on the C# tab shows its panel without an error', async ({ page }) => {
        const errors: string[] = []
        page.on('pageerror', error => errors.push(error.message))
        await page.goto('/resources/tutorials/get-started-with-kafka')
        await page.waitForFunction(() => '__vue_app__' in document.getElementById('app')!)

        const tab = page.getByRole('tab', { name: 'C#' }).first()
        await tab.click()
        await expect(page.getByRole('tabpanel', { name: 'C#' }).first()).toBeVisible()
        expect(errors).toEqual([])
    })

    test('links to pages of the website stay internal', async ({ page }) => {
        await page.goto('/docs/ldap/overview')
        await expect(page.locator('.content').getByRole('link', { name: /Mock LDAP Authentication in Node.js/ }))
            .toHaveAttribute('href', '/resources/tutorials/mock-ldap-authentication-in-node')
    })

    test('footer shows Ko-fi and merch', async ({ page }) => {
        await page.goto('/docs/welcome')
        const footer = page.locator('footer')
        await expect(footer.getByRole('link', { name: 'Buy a Beer on Ko-fi' })).toHaveAttribute('href', 'https://ko-fi.com/mokapi')
        await expect(footer.getByAltText('Mokapi Gear for True API Nerds')).toBeVisible()
    })

    test.describe('search', () => {
        test.beforeEach(async ({ page }) => {
            await page.goto('/docs/welcome')
        })

        test('finds docs pages', async ({ page }) => {
            await page.getByRole('button', { name: 'Search' }).click()
            await page.getByRole('textbox', { name: 'Search' }).fill('Email Client Documentation')
            await expect(page.locator('.search-results')).toContainText('Email Client Documentation')
        })

        test('finds blogs', async ({ page }) => {
            await page.getByRole('button', { name: 'Search' }).click()
            await page.getByRole('textbox', { name: 'Search' }).fill("Explore and Debug APIs with AI: Mokapi's MCP Server")
            await expect(page.locator('.search-results')).toContainText("Explore and Debug APIs with AI: Mokapi's MCP Server")
        })

        test('slash opens the search', async ({ page }) => {
            await expect(page.locator('.content h1')).toBeVisible()
            // the prerendered h1 is visible before the app mounts, and the shortcut listener only
            // exists after the mount (Header.vue registers it in onMounted)
            await page.waitForFunction(() => '__vue_app__' in document.getElementById('app')!)
            await page.keyboard.press('/')
            await expect(page.getByRole('textbox', { name: 'Search' })).toBeFocused()

            await page.keyboard.type('Email Client Documentation')
            await expect(page.locator('.search-results')).toContainText('Email Client Documentation')
        })
    })

    // not in the describe above: its beforeEach has already loaded the page
    test.describe('search before the app has started', () => {
        test('a search opened before the app has started finds pages afterwards', async ({ page }) => {
            const search = page.getByRole('textbox', { name: 'Search' })
            await clickBeforeTheAppHasStarted(page, '/docs/welcome', 'welcome',
                () => page.locator('#navbar').getByRole('button', { name: 'Search' }).click(),
                () => expect(page.getByRole('dialog', { name: 'Search docs' })).toBeVisible())

            await expect(search).toBeFocused()
            await page.keyboard.type('Email Client Documentation')
            await expect(page.locator('.search-results')).toContainText('Email Client Documentation')
        })

        test('a search text typed before the app has started is kept and searched', async ({ page }) => {
            const search = page.getByRole('textbox', { name: 'Search' })
            await clickBeforeTheAppHasStarted(page, '/docs/welcome', 'welcome',
                async () => {
                    await page.locator('#navbar').getByRole('button', { name: 'Search' }).click()
                    await search.fill('Email Client Documentation')
                },
                () => expect(search).toHaveValue('Email Client Documentation'))

            await expect(page.locator('.search-results')).toContainText('Email Client Documentation')
        })
    })
})
