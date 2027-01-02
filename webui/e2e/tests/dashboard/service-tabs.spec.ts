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
        // not /dashboard: loaded again by goBack(), the start URL shows the last active tab, which is the Books API
        await page.goto('/dashboard/configs')
        await page.goto(booksApi)

        await page.getByRole('tab', { name: 'Configs', exact: true }).click()
        await expect(page).toHaveURL(/#tab-configs$/)
        await page.goBack()

        await expect(page).toHaveURL(/\/dashboard\/configs$/)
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

    // Mail and LDAP have no Export button, whose height the row of the header takes otherwise. LDAP shows its facts
    // between the header and the tabs, so only its header is compared.
    test('the header and the tab row have the same height and place in every service', async ({ page }) => {
        // a name that wraps in a narrow list makes its header taller, which isn't what is compared here
        await page.setViewportSize({ width: 1920, height: 1000 })
        const services = [
            booksApi, '/dashboard/kafka/service/Kafka%20World', '/dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API',
            '/dashboard/websocket/service/WebSocket%20Chat%20API', '/dashboard/mail/service/Mail%20Testserver',
        ]
        const boxes: Record<string, { header: number, tabsTop: number, tabsHeight: number }> = {}

        for (const service of services) {
            await page.goto(service)
            const header = (await page.getByRole('region', { name: 'Service header' }).boundingBox())!
            const tabs = (await page.getByRole('tablist').first().boundingBox())!
            boxes[service] = { header: header.height, tabsTop: tabs.y - header.y, tabsHeight: tabs.height }
        }

        for (const service of services) {
            expect(boxes[service], service).toEqual(boxes[booksApi])
        }

        await page.goto('/dashboard/ldap/service/LDAP%20Testserver')
        expect((await page.getByRole('region', { name: 'Service header' }).boundingBox())!.height).toBe(boxes[booksApi]!.header)
    })

    // At 1400 px the left side of a Kafka service has about 356 px: its last tab is out of view. A fade alone doesn't tell,
    // because the tab before it can end just in front of the edge.
    test('a row that is too narrow has an arrow at its cut edge that scrolls to the tabs out of view', async ({ page }) => {
        await page.setViewportSize({ width: 1400, height: 900 })
        await page.goto('/dashboard/kafka/service/Kafka%20World')
        const more = page.getByRole('button', { name: 'Show more tabs' })
        const earlier = page.getByRole('button', { name: 'Show earlier tabs' })
        const configs = page.getByRole('tab', { name: 'Configs' })
        const inView = () => configs.evaluate(tab => {
            const row = tab.parentElement!.getBoundingClientRect()
            const box = tab.getBoundingClientRect()
            return box.left >= row.left && box.right <= row.right
        })
        await expect(more).toBeVisible()
        await expect(earlier).toHaveCount(0)
        expect(await inView()).toBe(false)

        await more.click()

        await expect.poll(inView).toBe(true)
        await expect(more).toHaveCount(0)
        await expect(earlier).toBeVisible()

        await earlier.click()

        await expect(page.getByRole('tab', { name: /^Topics/ })).toBeInViewport({ ratio: 1 })
        await expect(earlier).toHaveCount(0)
    })

    test('a row that fits has no arrows', async ({ page }) => {
        await page.setViewportSize({ width: 1920, height: 1000 })
        await page.goto('/dashboard/kafka/service/Kafka%20World')

        await expect(page.getByRole('tab', { name: 'Configs' })).toBeVisible()
        await expect(page.getByRole('button', { name: /Show (more|earlier) tabs/ })).toHaveCount(0)
    })
})
