import { test, expect } from './models/fixture-dashboard'
import type { Page } from '@playwright/test'

test('header in dashboard', async ({ dashboard }) => {
    await dashboard.open()

    await test.step("navigation links", async () => {
        const links = dashboard.header.getNavLinks()
        await expect(links.nth(0)).toHaveText('Dashboard')
        await expect(links.nth(1)).toHaveText('Docs')
        await expect(links.nth(2)).toHaveText('Resources')
        await expect(links).toHaveCount(3)
        await expect(dashboard.header.getActiveNavLink()).toHaveText('Dashboard')
    })

    await test.step('Resources opens the website', async () => {
        await expect(dashboard.header.getNavLinks().nth(2)).toHaveAttribute('href', 'https://mokapi.io/resources')
    })

    await test.step('version number', async() => {
        await expect(dashboard.header.version).toHaveText('v0.11.0')
    })
})

test('header has a link to star Mokapi on GitHub', async ({ dashboard }) => {
    await dashboard.open()

    const link = dashboard.header.starLink
    await expect(link).toHaveText('Star')
    await expect(link.locator('.bi-github')).toBeVisible()
    await expect(link).toHaveAttribute('href', 'https://github.com/marle3003/mokapi')
    await expect(link).toHaveAttribute('target', '_blank')
    await expect(link).toHaveAttribute('rel', /noopener/)
    await expect(link).toHaveAttribute('title', 'Star Mokapi on GitHub')
    await expect(link).toHaveAccessibleName('Star Mokapi on GitHub')
    await expect(dashboard.header.version).toHaveText('v0.11.0')
})

test.describe('header link to GitHub on small screens', () => {
    // 390px: the tools move into the menu (max-width 400px), 576px and 992px are the breakpoints
    for (const width of [390, 576, 768, 992]) {
        test(`fits at ${width}px`, async ({ dashboard, page }) => {
            await page.setViewportSize({ width, height: 844 })
            await dashboard.open()
            if (width <= 400) {
                await page.locator('#navbar-toggler').click()
                await expect(page.locator('#navbar')).toHaveClass(/show/)
            }

            const link = dashboard.header.starLink
            await expect(link).toBeVisible()
            await expect(link.locator('.bi-github')).toBeVisible()
            await expect(link.getByText('Star')).toBeVisible({ visible: width >= 576 })
            // the dashboard content behind the open menu can be wider than the window, the header must not be
            const header = page.locator('header')
            expect(await header.evaluate(el => el.scrollWidth <= el.clientWidth), 'header overflows').toBe(true)
            const box = (await link.boundingBox())!
            expect(box.x).toBeGreaterThanOrEqual(0)
            expect(box.x + box.width).toBeLessThanOrEqual(width)
        })
    }
})

test.describe('mobile menu', () => {
    test.use({ viewport: { width: 390, height: 844 } })

    // Samples the first nav link on every animation frame, so the test sees the states Bootstrap
    // passes through while the menu is opening or closing.
    type NavLinkState = { collapsing: boolean, show: boolean, paddingBottom: string, height: number }
    type NavLinkWindow = { navLinkStates: NavLinkState[], navLinkSampler: number }

    async function recordNavLinkStates(page: Page) {
        await page.locator('#navbar .nav-link').first().waitFor({ state: 'attached' })
        await page.evaluate(() => {
            const w = window as unknown as NavLinkWindow
            w.navLinkStates = []
            const link = document.querySelector('#navbar .nav-link')!
            const sample = () => {
                const navbar = document.getElementById('navbar')!
                const style = getComputedStyle(link)
                w.navLinkStates.push({
                    collapsing: navbar.classList.contains('collapsing'),
                    show: navbar.classList.contains('show'),
                    paddingBottom: style.paddingBottom,
                    height: link.getBoundingClientRect().height,
                })
                w.navLinkSampler = requestAnimationFrame(sample)
            }
            sample()
        })
    }

    async function navLinkStates(page: Page) {
        return page.evaluate(() => {
            const w = window as unknown as NavLinkWindow
            cancelAnimationFrame(w.navLinkSampler)
            return w.navLinkStates
        })
    }

    test('nav links keep their spacing while the menu opens', async ({ dashboard, page }) => {
        await dashboard.open()
        await recordNavLinkStates(page)

        await page.locator('#navbar-toggler').click()
        await expect(page.locator('#navbar')).toHaveClass(/show/)
        await expect(page.locator('#navbar')).not.toHaveClass(/collapsing/)
        const states = await navLinkStates(page)

        const opening = states.filter(s => s.collapsing)
        expect(opening.length, 'frames sampled while collapsing').toBeGreaterThan(0)
        const open = states[states.length - 1]
        for (const state of opening) {
            expect(state.paddingBottom).toBe(open.paddingBottom)
            expect(state.height).toBe(open.height)
        }
    })

    test('nav links keep their spacing while the menu closes', async ({ dashboard, page }) => {
        await dashboard.open()
        await page.locator('#navbar-toggler').click()
        await expect(page.locator('#navbar')).toHaveClass(/show/)
        await expect(page.locator('#navbar')).not.toHaveClass(/collapsing/)
        await recordNavLinkStates(page)

        await page.locator('#navbar .nav-link', { hasText: 'Docs' }).click()
        await expect(page.locator('#navbar')).not.toHaveClass(/show|collapsing/)
        const states = await navLinkStates(page)

        const open = states[0]
        expect(open.paddingBottom).not.toBe('0px')
        const closing = states.filter(s => s.collapsing || !s.show)
        expect(closing.length, 'frames sampled while closing').toBeGreaterThan(0)
        for (const state of closing) {
            expect(state.paddingBottom).toBe(open.paddingBottom)
        }
    })

    test('clicking the link of the current page closes the menu', async ({ page }) => {
        // same route and query as the Dashboard link, so vue-router treats the click as no navigation
        await page.goto('/dashboard?refresh=20')
        await expect(page.locator('#navbar-toggler')).toBeVisible()
        await page.locator('#navbar-toggler').click()
        await expect(page.locator('#navbar')).toHaveClass(/show/)

        await page.locator('#navbar .nav-link', { hasText: 'Dashboard' }).first().click()

        await expect(page.locator('#navbar')).not.toHaveClass(/show/)
        await expect(page.locator('#navbar-toggler')).toHaveAttribute('aria-expanded', 'false')
    })

    test('navigating without a menu link closes the menu', async ({ dashboard, page }) => {
        await dashboard.open()
        await page.locator('#navbar-toggler').click()
        await expect(page.locator('#navbar')).toHaveClass(/show/)

        // keyboard shortcut "g h" opens the HTTP dashboard
        await page.keyboard.press('g')
        await page.keyboard.press('h')

        await expect(page).toHaveURL(/\/dashboard\/http/)
        await expect(page.locator('#navbar')).not.toHaveClass(/show|collapsing/)
    })

    test('a double click on the toggler does not break closing the menu with a link', async ({ dashboard, page }) => {
        await dashboard.open()
        // Bootstrap ignores the second click while the menu animates
        await page.locator('#navbar-toggler').dblclick()
        await expect(page.locator('#navbar')).toHaveClass(/show/)
        await expect(page.locator('#navbar')).not.toHaveClass(/collapsing/)

        await page.locator('#navbar .nav-link', { hasText: 'Docs' }).click()

        await expect(page.locator('#navbar')).not.toHaveClass(/show|collapsing/)
    })

    test('menu toggler shows a focus ring when focused with the keyboard', async ({ dashboard, page }) => {
        await dashboard.open()
        const toggler = page.locator('#navbar-toggler')
        for (let i = 0; i < 10 && !(await toggler.evaluate(el => el === document.activeElement)); i++) {
            await page.keyboard.press('Tab')
        }
        await expect(toggler).toBeFocused()

        await expect(toggler).not.toHaveCSS('box-shadow', 'none')
    })

    test('Escape closes the menu and returns focus to the toggler', async ({ dashboard, page }) => {
        await dashboard.open()
        await page.locator('#navbar-toggler').click()
        await expect(page.locator('#navbar')).toHaveClass(/show/)
        await page.locator('#navbar .nav-link').first().focus()

        await page.keyboard.press('Escape')

        await expect(page.locator('#navbar')).not.toHaveClass(/show|collapsing/)
        await expect(page.locator('#navbar-toggler')).toBeFocused()
    })

    test('page behind the menu does not scroll while the menu is open', async ({ dashboard, page }) => {
        await dashboard.open()
        const overflow = () => page.evaluate(() => getComputedStyle(document.body).overflow)
        expect(await overflow()).not.toBe('hidden')

        await page.locator('#navbar-toggler').click()
        await expect(page.locator('#navbar')).toHaveClass(/show/)
        expect(await overflow()).toBe('hidden')

        await page.locator('#navbar-toggler').click()
        await expect(page.locator('#navbar')).not.toHaveClass(/show|collapsing/)
        expect(await overflow()).not.toBe('hidden')
    })

    test('chapter chevron buttons have a name and reflect their state', async ({ dashboard, page }) => {
        await dashboard.open()
        await page.locator('#navbar-toggler').click()
        await expect(page.locator('#navbar')).toHaveClass(/show/)

        // top level chapters only, the nested ones are hidden until their chapter is open
        const chevrons = page.locator('#navbar .navbar-nav > li > .chapter > div > button')
        expect(await chevrons.count()).toBeGreaterThan(0)
        for (const chevron of await chevrons.all()) {
            await expect(chevron).toHaveAccessibleName(/^Toggle .+/)
            const target = await chevron.getAttribute('aria-controls')
            const isShown = await page.locator(`#${target}`).evaluate(el => el.classList.contains('show'))
            await expect(chevron).toHaveAttribute('aria-expanded', String(isShown))
        }
        await expect(page.locator('#navbar [aria-labelledby^="btn"]')).toHaveCount(0)
    })

    test('clicking a chapter chevron keeps the menu open', async ({ dashboard, page }) => {
        await dashboard.open()
        await page.locator('#navbar-toggler').click()
        await expect(page.locator('#navbar')).toHaveClass(/show/)

        await page.locator('#navbar .chapter > div > button').first().click()

        await expect(page.locator('#navbar')).toHaveClass(/show/)
    })
})

test('theme button has an accessible name', async ({ dashboard, page }) => {
    await dashboard.open()

    await expect(page.getByRole('banner').getByRole('button', { name: /theme|light mode|dark mode/i })).toBeVisible()
})

test('theme button can be operated with the keyboard', async ({ dashboard, page }) => {
    await dashboard.open()
    const html = page.locator('html')
    await expect(html).toHaveAttribute('data-theme', 'dark')

    const button = page.locator('#navbar .tools button.btn.icon').last()
    await button.focus()
    await expect(button).toBeFocused()
    await page.keyboard.press('Enter')

    await expect(html).toHaveAttribute('data-theme', 'light')
})

test.describe('theme switch', () => {
    const themeButton = (page: Page) => page.getByRole('banner').getByRole('button', { name: /^Switch/ })

    test('switches without reloading the page and keeps scroll position and URL', async ({ page }) => {
        await page.goto('/docs/http/overview')
        await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
        await page.evaluate(() => {
            window.scrollTo({ top: 300, behavior: 'instant' })
            ;(window as unknown as { marker: string }).marker = 'same page'
        })
        await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0)
        const scrollY = await page.evaluate(() => window.scrollY)
        const navigations: string[] = []
        page.on('framenavigated', frame => navigations.push(frame.url()))
        page.on('load', () => navigations.push('load'))

        await themeButton(page).click()

        const html = page.locator('html')
        await expect(html).toHaveAttribute('data-theme', 'light')
        await expect(html).toHaveAttribute('data-bs-theme', 'light')
        await expect(html).toHaveAttribute('style', /color-scheme:\s*light/)
        expect(await page.evaluate(() => (window as unknown as { marker: string }).marker)).toBe('same page')
        expect(await page.evaluate(() => window.scrollY)).toBe(scrollY)
        await expect(page).toHaveURL(/\/docs\/http\/overview$/)
        expect(navigations).toEqual([])
    })

    test('the button names the theme it switches to', async ({ dashboard, page }) => {
        await dashboard.open()
        await expect(themeButton(page)).toHaveAccessibleName('Switch to light mode')
        await expect(themeButton(page)).toHaveAttribute('title', 'Switch to light mode')

        await themeButton(page).click()

        await expect(themeButton(page)).toHaveAccessibleName('Switch to dark mode')
        await expect(themeButton(page)).toHaveAttribute('title', 'Switch to dark mode')
    })

    test('the theme is stored and used after a reload', async ({ dashboard, page }) => {
        await dashboard.open()

        await themeButton(page).click()
        await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')

        expect(await page.evaluate(() => localStorage.getItem('theme'))).toBe('light')
        await page.reload()
        await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
        await expect(themeButton(page)).toHaveAccessibleName('Switch to dark mode')
    })

    test('switches although saving the theme throws', async ({ dashboard, page }) => {
        const errors: Error[] = []
        page.on('pageerror', error => errors.push(error))
        await dashboard.open()
        await page.evaluate(() => {
            Storage.prototype.setItem = () => { throw new DOMException('full', 'QuotaExceededError') }
        })

        await themeButton(page).click()

        await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
        await expect(themeButton(page)).toHaveAccessibleName('Switch to dark mode')
        expect(errors).toEqual([])
    })
})

// Blocked site data makes localStorage.getItem throw a SecurityError. Only the key `theme` fails,
// the app reads other keys on its own and is out of scope here.
test('the page falls back to the OS preference when reading the theme throws', async ({ dashboard, page }) => {
    const errors: Error[] = []
    page.on('pageerror', error => errors.push(error))
    await page.addInitScript(() => {
        const getItem = Storage.prototype.getItem
        Storage.prototype.getItem = function (key: string) {
            if (key === 'theme') {
                throw new DOMException('blocked', 'SecurityError')
            }
            return getItem.call(this, key)
        }
    })
    await page.emulateMedia({ colorScheme: 'light' })

    await dashboard.open()

    const html = page.locator('html')
    await expect(html).toHaveAttribute('data-theme', 'light')
    await expect(html).toHaveAttribute('data-bs-theme', 'light')
    await expect(html).toHaveAttribute('style', /color-scheme:\s*light/)
    expect(errors).toEqual([])
})

test('navbar is expanded without mobile panel styles at the lg breakpoint (992px)', async ({ dashboard, page }) => {
    await page.setViewportSize({ width: 992, height: 800 })
    await dashboard.open()

    await expect(page.locator('#navbar-toggler')).toBeHidden()
    await expect(page.locator('#navbar')).toHaveCSS('position', 'static')
})
