import { test, expect } from '../models/fixture-dashboard'

const booksApi = '/dashboard/http/services/Books%20API'

test.describe('Service tabs', () => {
    test('the first tab shows how many entries it lists', async ({ page }) => {
        await page.goto(booksApi)

        await expect(page.getByRole('tab', { name: /^Paths \d+$/ })).toHaveAttribute('aria-selected', 'true')
        await expect(page.getByRole('tab', { name: 'Servers', exact: true })).toHaveAttribute('aria-selected', 'false')
    })

    test('the arrow keys, Home and End move the selection, the focus and the hash', async ({ page }) => {
        await page.goto(booksApi)
        const tabs = page.getByRole('tab')
        await tabs.first().focus()

        await page.keyboard.press('ArrowRight')
        await expect(page.getByRole('tab', { name: 'Requests', exact: true })).toBeFocused()
        await expect(page.getByRole('tab', { name: 'Requests', exact: true })).toHaveAttribute('aria-selected', 'true')
        await expect(page).toHaveURL(/#tab-requests$/)

        await page.keyboard.press('End')
        await expect(tabs.last()).toBeFocused()
        await expect(tabs.last()).toHaveAttribute('aria-selected', 'true')
        await expect(page).toHaveURL(/#tab-configs$/)

        await page.keyboard.press('ArrowRight')
        await expect(tabs.first()).toBeFocused()
        await expect(page).toHaveURL(/#tab-paths$/)

        await page.keyboard.press('Home')
        await expect(tabs.first()).toBeFocused()
    })

    test('only the selected tab can be reached with Tab, the content follows it', async ({ page }) => {
        await page.goto(`${booksApi}#tab-servers`)

        await expect(page.getByRole('tab', { name: 'Servers', exact: true })).toHaveAttribute('tabindex', '0')
        await expect(page.getByRole('tab', { name: /^Paths/ })).toHaveAttribute('tabindex', '-1')
        await expect(page.getByRole('tabpanel')).toHaveAccessibleName('Servers')
        await expect(page.getByRole('table', { name: 'Servers' })).toBeVisible()
    })

    test('selecting a tab does not add a history entry', async ({ page }) => {
        await page.goto('/dashboard')
        await page.goto(booksApi)

        await page.getByRole('tab', { name: 'Configs', exact: true }).click()
        await expect(page).toHaveURL(/#tab-configs$/)
        await page.goBack()

        await expect(page).toHaveURL(/\/dashboard$/)
    })

    // A line of 2 px that the tab list cuts to 1 px is painted between the pixels and looks like a
    // hairline in the color of the text, so the whole line has to lie inside the list.
    test('the line of the selected tab is 2 px of the accent and is not cut off by the tab list', async ({ page }) => {
        await page.goto(booksApi)
        await expect(page.getByRole('tab', { name: /^Paths/ })).toHaveAttribute('aria-selected', 'true')

        const line = await page.getByRole('tab', { name: /^Paths/ }).evaluate(tab => {
            const list = tab.parentElement!
            const style = getComputedStyle(tab)
            const probe = document.createElement('span')
            probe.style.color = 'var(--layout-accent)'
            document.body.append(probe)
            const accent = getComputedStyle(probe).color
            probe.remove()
            const tabBox = tab.getBoundingClientRect()
            const listBox = list.getBoundingClientRect()
            return {
                color: style.borderBottomColor, accent, width: style.borderBottomWidth,
                // the list clips what lies beyond its padding box: its border would take part of the line
                listBorder: getComputedStyle(list).borderBottomWidth,
                below: Math.round((tabBox.bottom - listBox.bottom) * 100) / 100,
                scrolls: list.scrollHeight > list.clientHeight,
            }
        })

        expect(line).toMatchObject({ width: '2px', color: line.accent, listBorder: '0px', below: 0, scrolls: false })
    })
})
