import { test, expect } from '../models/fixture-dashboard'
import { layoutLocators } from '../models/layout'

test.describe('Dashboard layout: activity bar', () => {
    test('shows an icon with a label for every section', async ({ page }) => {
        const { activityBar } = layoutLocators(page)
        await page.goto('/dashboard')

        await expect(activityBar.getByRole('button', { name: 'Services' })).toBeVisible()
        await expect(activityBar.getByRole('button', { name: 'Search' })).toBeVisible()
        await expect(activityBar.getByRole('link', { name: 'Jobs' })).toBeVisible()
        await expect(activityBar.getByRole('link', { name: 'Configs' })).toBeVisible()
        await expect(activityBar.getByRole('link', { name: 'Faker' })).toBeVisible()
    })

    test('opens the section of an icon', async ({ page }) => {
        const { activityBar } = layoutLocators(page)
        await page.goto('/dashboard')

        await activityBar.getByRole('link', { name: 'Configs' }).click()

        await expect(page).toHaveURL(/\/dashboard\/configs/)
        await expect(page.getByRole('region', { name: 'Configs' })).toBeVisible()
    })

    test('hides Search when search is not enabled', async ({ page }) => {
        const { activityBar } = layoutLocators(page)
        await page.route('**/api/info', route => route.fulfill({
            json: { version: '0.11.0', activeServices: ['http'], search: { enabled: false } }
        }))
        await page.goto('/dashboard')

        await expect(activityBar.getByRole('link', { name: 'Configs' })).toBeVisible()
        await expect(activityBar.getByRole('button', { name: 'Search' })).toHaveCount(0)
    })

    test('shows Jobs when no job ran', async ({ page }) => {
        const { activityBar } = layoutLocators(page)
        await page.route('**/api/metrics/app', route => route.fulfill({ json: [] }))
        await page.goto('/dashboard')

        await expect(activityBar.getByRole('link', { name: 'Configs' })).toBeVisible()
        await expect(activityBar.getByRole('link', { name: 'Jobs' })).toBeVisible()
    })
})

test.describe('Dashboard layout: sidebar', () => {
    test('starts with Overview and has one group per active protocol in a fixed order', async ({ page }) => {
        const { sidebar } = layoutLocators(page)
        await page.goto('/dashboard')

        await expect(sidebar.getByRole('link').first()).toHaveText('Overview')
        await expect(sidebar.locator('.sidebar-group-title')).toHaveText(['HTTP', 'Kafka', 'MQTT', 'Websocket', 'Mail', 'LDAP'])
    })

    test('lists the services of a protocol sorted by name', async ({ page }) => {
        const { sidebar } = layoutLocators(page)
        await page.goto('/dashboard')

        const services = sidebar.getByRole('list', { name: 'HTTP services' }).getByRole('listitem')
        await expect(services).toHaveCount(3)
        await expect(services.nth(0).getByRole('link')).toContainText('Books API')
        await expect(services.nth(1).getByRole('link')).toContainText('Chat API')
        await expect(services.nth(2).getByRole('link')).toContainText('Swagger Petstore')
    })

    test('shows the request count and the failed requests of HTTP services', async ({ page }) => {
        const { sidebar } = layoutLocators(page)
        await page.goto('/dashboard')

        const services = sidebar.getByRole('list', { name: 'HTTP services' }).getByRole('listitem')
        await expect(services.nth(0).locator('.sidebar-count')).toHaveText('0')
        await expect(services.nth(0)).not.toContainText('failed')
        await expect(services.nth(1).locator('.sidebar-count')).toHaveText('0')
        await expect(services.nth(2).locator('.sidebar-count')).toHaveText('4')
        await expect(services.nth(2).locator('.sidebar-failed')).toHaveText('1 failed')
    })

    test('shows the failed messages of a Websocket service before its count', async ({ page }) => {
        const { sidebar } = layoutLocators(page)
        await page.goto('/dashboard')

        const service = sidebar.getByRole('list', { name: 'Websocket services' }).getByRole('listitem')
        await expect(service.locator('.sidebar-failed')).toHaveText('3 failed')
        await expect(service.locator('.sidebar-entry')).toHaveText(/WebSocket Chat API\s*3 failed\s*\d+/)
    })

    test('shows the message count of a Kafka cluster without failures', async ({ page }) => {
        const { sidebar } = layoutLocators(page)
        await page.goto('/dashboard')

        const service = sidebar.getByRole('list', { name: 'Kafka services' }).getByRole('listitem')
        await expect(service.getByRole('link')).toContainText('Kafka World')
        await expect(service.locator('.sidebar-count')).toHaveText('12')
        await expect(service).not.toContainText('failed')
    })

    test('opens the service view with a click on a service', async ({ page }) => {
        const { sidebar } = layoutLocators(page)
        await page.goto('/dashboard')

        await sidebar.getByRole('link', { name: /Books API/ }).click()

        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Books%20API/)
        await expect(page.getByRole('region', { name: 'Service header' }).getByTestId('service-name')).toHaveText('Books API')
    })

    test('opens the protocol page with a click on the group heading', async ({ page }) => {
        const { sidebar } = layoutLocators(page)
        await page.goto('/dashboard')

        await sidebar.getByRole('link', { name: 'HTTP', exact: true }).click()

        await expect(page).toHaveURL(/\/dashboard\/http$/)
        await expect(page.getByRole('table', { name: 'HTTP APIs' })).toBeVisible()
    })

    test('collapses and expands a group with the chevron and keeps it after a reload', async ({ page }) => {
        const { sidebar } = layoutLocators(page)
        await page.goto('/dashboard')
        const services = sidebar.getByRole('list', { name: 'HTTP services' })
        await expect(services).toBeVisible()

        await sidebar.getByRole('button', { name: 'Collapse HTTP' }).click()

        await expect(services).toBeHidden()
        await expect(sidebar.getByRole('link', { name: 'HTTP', exact: true })).toBeVisible()
        await expect(page).toHaveURL(/\/dashboard$/)
        await expect(sidebar.getByRole('list', { name: 'Kafka services' })).toBeVisible()

        await page.reload()

        await expect(sidebar.getByRole('button', { name: 'Expand HTTP' })).toBeVisible()
        await expect(services).toBeHidden()

        await sidebar.getByRole('button', { name: 'Expand HTTP' }).click()

        await expect(services).toBeVisible()
    })

    test('collapses and expands with the active Services icon', async ({ page }) => {
        const { activityBar, sidebar } = layoutLocators(page)
        await page.goto('/dashboard')
        await expect(sidebar).toBeVisible()

        await activityBar.getByRole('button', { name: 'Services' }).click()
        await expect(sidebar).toBeHidden()

        await activityBar.getByRole('button', { name: 'Services' }).click()
        await expect(sidebar).toBeVisible()
    })
})

test.describe('Dashboard layout: stored value of an older version', () => {
    for (const [name, width] of [['wide', 1280], ['narrow', 600]] as const) {
        test(`opens with activity bar and tabs when an older version stored another layout (${name})`, async ({ page }) => {
            const { activityBar, sidebar, tabBar } = layoutLocators(page)
            const errors: string[] = []
            page.on('pageerror', error => errors.push(error.message))
            page.on('console', msg => msg.type() === 'error' && errors.push(msg.text()))
            await page.addInitScript(() => localStorage.setItem('dashboard-layout', JSON.stringify('classic')))
            await page.setViewportSize({ width, height: 800 })
            await page.goto('/dashboard')

            await expect(activityBar).toBeVisible()
            await expect(tabBar).toBeVisible()
            if (name === 'wide') {
                await expect(sidebar).toBeVisible()
            }
            await expect(page.getByRole('banner').getByRole('button', { name: /classic|new view/i })).toHaveCount(0)
            expect(errors).toEqual([])
        })
    }
})

test.describe('Dashboard layout: narrow window', () => {
    test.use({ viewport: { width: 600, height: 800 } })

    test('starts with a collapsed sidebar that opens as overlay and closes after a click on an entry', async ({ page }) => {
        const { activityBar, sidebar } = layoutLocators(page)
        await page.goto('/dashboard')
        await expect(activityBar).toBeVisible()
        await expect(sidebar).toBeHidden()

        await activityBar.getByRole('button', { name: 'Services' }).click()
        await expect(sidebar).toBeVisible()

        await sidebar.getByRole('link', { name: /Books API/ }).click()

        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Books%20API/)
        await expect(sidebar).toBeHidden()
    })
})

const newTab = { modifiers: ['ControlOrMeta' as const] }
// the full view of a request of the Books API: its breadcrumb leads to the service
const booksRequest = '/dashboard/http/requests/dd000012-0000-4000-8000-000000000012'

test.describe('Dashboard layout: breadcrumb', () => {
    test('is gone on the Kafka, MQTT, WebSocket, Mail and LDAP services and their entries', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)

        for (const path of [
            '/dashboard/kafka/service/Kafka%20World', '/dashboard/kafka/service/Kafka%20World/topics/mokapi.shop.products',
            '/dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API', '/dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API/topics/home%2Flivingroom%2Ftemperature',
            '/dashboard/websocket/service/WebSocket%20Chat%20API', '/dashboard/websocket/service/WebSocket%20Chat%20API/channels/%2Fchat',
            '/dashboard/mail/service/Mail%20Testserver', '/dashboard/mail/service/Mail%20Testserver/maiboxes/bob@mokapi.io',
            '/dashboard/ldap/service/LDAP%20Testserver',
        ]) {
            await page.goto(path)
            await expect(page.getByTestId('service-name')).toBeVisible()
            await expect(breadcrumb).toHaveCount(0)
        }
    })

    // the service is beside the path, so the HTTP service and its paths have none
    test('is gone on the HTTP service and its paths', async ({ page }) => {
        const { breadcrumb } = layoutLocators(page)

        for (const path of ['/dashboard/http/services/Books%20API', '/dashboard/http/services/Books%20API/paths/books']) {
            await page.goto(path)
            await expect(page.getByTestId('service-name')).toBeVisible()
            await expect(breadcrumb).toHaveCount(0)
        }
    })

    for (const path of ['/dashboard', '/dashboard/http', '/dashboard/kafka', '/dashboard/jobs', '/dashboard/configs', '/dashboard/faker', '/dashboard/search']) {
        test(`${path} has only one level and shows no breadcrumb`, async ({ page }) => {
            const { breadcrumb } = layoutLocators(page)
            await page.goto(path)

            await expect(page.getByRole('main')).toBeVisible()
            await expect(breadcrumb).toHaveCount(0)
        })
    }

    test('a click on a link replaces the active tab', async ({ page }) => {
        const { breadcrumb, tabs } = layoutLocators(page)
        await page.goto(booksRequest)
        await expect(tabs).toHaveCount(1)

        await breadcrumb.getByRole('link', { name: 'Books API' }).click()

        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Books%20API$/)
        await expect(tabs).toHaveText(['Books API'])
    })

    test('a click on a link activates the tab of a target that is already open', async ({ page }) => {
        const { breadcrumb, tabs, activeTab, sidebar } = layoutLocators(page)
        await page.goto(booksRequest)
        await sidebar.getByRole('link', { name: /Books API/ }).click(newTab)
        await expect(tabs).toHaveCount(2)
        await expect(activeTab).toHaveText('Books API')
        await tabs.first().getByRole('link').click()
        await expect(page).toHaveURL(/\/requests\//)

        await breadcrumb.getByRole('link', { name: 'Books API' }).click()

        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Books%20API$/)
        await expect(tabs).toHaveCount(2)
        await expect(activeTab).toHaveText('Books API')
    })

    test('Ctrl/Cmd+click on a link opens a new tab', async ({ page }) => {
        const { breadcrumb, tabs, activeTab } = layoutLocators(page)
        await page.goto(booksRequest)

        await breadcrumb.getByRole('link', { name: 'Books API' }).click(newTab)

        await expect(tabs).toHaveCount(2)
        await expect(activeTab).toHaveText('Books API')
        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Books%20API$/)
    })

    test('a middle click on a link opens a new tab', async ({ page }) => {
        const { breadcrumb, tabs, activeTab } = layoutLocators(page)
        await page.goto(booksRequest)

        await breadcrumb.getByRole('link', { name: 'Books API' }).click({ button: 'middle' })

        await expect(tabs).toHaveCount(2)
        await expect(activeTab).toHaveText('Books API')
        await expect(page).toHaveURL(/\/dashboard\/http\/services\/Books%20API$/)
    })
})
