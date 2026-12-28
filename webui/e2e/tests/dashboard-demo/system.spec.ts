import { test, expect } from '../models/fixture-website'
import { SystemModel } from '../models/system'

test.use({ colorScheme: 'light' })
test.use({ viewport: { width: 1400, height: 800 } })
// reset storage state
test.use({ storageState: { cookies: [], origins: [] } })

// The recording of /api/system/memory and /api/system/config. demo-configs/mokapi.yaml sets log.level, the size of the event stores
// and the size of their streams. The CI also sets the config file and a default size by an environment variable, which the
// recording shows as the value that replaced the one of the file. `e2e.sh demo` starts Mokapi without them, so the test doesn't rely on that.
test.describe('System view in the demo dashboard', () => {
    let dashboardPath: string

    test.beforeEach(({ baseURL }) => {
        dashboardPath = baseURL !== 'http://localhost:8080' ? '/dashboard-demo' : '/dashboard'
    })

    test('shows the memory with an API of the shop and how its event store size can be changed', async ({ page }) => {
        const system = new SystemModel(page)
        await page.goto(`${dashboardPath}/system`)

        await expect(system.entry('overview')).toBeVisible()
        await system.entry('http/Swagger Petstore').click()

        await expect(system.heading('Swagger Petstore')).toBeVisible()
        await expect(system.changeSize).toBeVisible()
        await expect(system.snippet).toContainText('event')
    })

    test('shows how Mokapi was started without a directory of the recording machine', async ({ page }) => {
        await page.goto(`${dashboardPath}/system/startup`)

        const config = page.locator('.system-startup')
        await expect(config.locator('.startup-file code')).toHaveText('/etc/mokapi/mokapi.yaml')
        const streamSize = config.getByRole('row', { name: /event\.store\.default\.streamSize/ })
        await expect(streamSize).toContainText('2000')
        await expect(config.getByRole('row', { name: /log\.level/ })).toContainText('info')
        await expect(config).not.toContainText(/\/Users\/|\/home\/(?!mokapi)|\/private\/|C:\\/)
    })
})
