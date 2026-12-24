import dayjs from 'dayjs'
import { useTable } from '../../components/table'
import { badgeLineCount, isSingleLine } from '../../helpers/table'
import { formatTimestamp } from '../../helpers/format'
import type { Page } from '@playwright/test'
import { test, expect } from '../../models/fixture-dashboard'
import { HttpRequestLogModel } from '../../models/http'

// Mock timestamp of the only Petstore request, POST /pet (e2e/mocks/metrics.ts)
const lastPetRequest = 1652235690
const paths = ['Operations', 'Path', 'Summary', 'Last', 'Req / Err']

test.describe('Visit Swagger Petstore', () => {
    test.use({ colorScheme: 'dark' })

    test('Verify sorted paths, methods, parameters and responses', async ({ dashboard, page }) => {
        await dashboard.open()
        await page.getByRole('link', { name: 'Swagger Petstore' }).click()
        await page.getByRole('tab', { name: 'Paths' }).click()

        await test.step('Verify paths are sorted', async () => {
            const table = useTable(page.getByRole('table', { name: 'Paths' }), paths)
            await expect(table.getRow(1).getCellByName('Path')).toHaveText('/pet deprecated')
            await expect(table.getRow(2).getCellByName('Path')).toHaveText('/pet/{petId}')
            await expect(table.getRow(3).getCellByName('Path')).toHaveText('/pet/findByStatus')
            await expect(table.getRow(4).getCellByName('Path')).toContainText('/Zorem/ipsum')
        })

        await test.step('Verify there is no Warning column', async () => {
            await expect(page.getByRole('table', { name: 'Paths' }).getByRole('columnheader')).toHaveText(paths)
        })

        await test.step('Verify three methods of /pet/{petId} are on one line', async () => {
            // at the default viewport the cell is too narrow for GET POST DELETE beside the sidebar
            await page.setViewportSize({ width: 1920, height: 900 })
            const table = useTable(page.getByRole('table', { name: 'Paths' }), paths)
            const operations = table.getRow(2).getCellByName('Operations')
            await expect(operations).toHaveText('GET POST DELETE')
            expect(await badgeLineCount(operations)).toBe(1)
        })

        await test.step('Verify only the deprecated path is struck through', async () => {
            const table = page.getByRole('table', { name: 'Paths' })
            const deprecated = table.getByRole('link', { name: '/pet deprecated', exact: true })
            await expect(deprecated).toHaveCSS('text-decoration-line', 'line-through')
            await expect(deprecated).toHaveAttribute('title', 'deprecated')
            await expect(table.getByRole('link', { name: '/pet/{petId}', exact: true })).toHaveCSS('text-decoration-line', 'none')
        })

        await test.step('Verify methods and parameters of /pet/{petId}', async () => {
            await page.getByRole('link', { name: '/pet/{petId}' }).click()

            const methods = useTable(page.getByRole('table', { name: 'Methods' }), ['Method'])
            await expect(methods.getRow(1).getCellByName('Method')).toHaveText('DELETE')
            await expect(methods.getRow(2).getCellByName('Method')).toHaveText('GET')
            await expect(methods.getRow(3).getCellByName('Method')).toHaveText('POST')

            await page.getByRole('link', { name: 'POST', exact: true }).click()

            const parameters = useTable(page.getByRole('table', { name: 'Parameters' }), ['Name', 'Location'])
            await expect(parameters.getRow(1).getCellByName('Name')).toHaveText('petId')
            await expect(parameters.getRow(1).getCellByName('Location')).toHaveText('path')
            await expect(parameters.getRow(2).getCellByName('Name')).toHaveText('name')
            await expect(parameters.getRow(2).getCellByName('Location')).toHaveText('formData')
            await expect(parameters.getRow(3).getCellByName('Name')).toHaveText('status')
            await expect(parameters.getRow(3).getCellByName('Location')).toHaveText('formData')
        })

        await test.step('Verify responses of a long path, default last', async () => {
            await page.goBack()
            await page.goBack()
            await page.getByRole('link', { name: '/Zorem/ipsum', exact: false }).click()
            await page.getByRole('link', { name: 'POST', exact: true }).click()

            const response = page.getByRole('region', { name: 'Response' })
            const codes = response.getByRole('tab').filter({ hasText: /^(200|400|default)/ })
            await expect(codes).toHaveCount(3)
            await expect(codes.nth(0)).toContainText('200')
            await expect(codes.nth(1)).toContainText('400')
            await expect(codes.nth(2)).toContainText('default')
            await expect(response.getByRole('tab').first()).toHaveAttribute('aria-selected', 'true')
            await expect(response.getByRole('tabpanel', { name: 'OK' }).getByLabel('Response body description')).toHaveText('Successful operation')
        })
    })

    test.describe('Last', () => {
        test('explains the header with a tooltip', async ({ page }) => {
            const table = await openPaths(page, new Date(2022, 5, 1, 12, 0, 0))

            await expect(table.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last request')
        })

        async function openPaths(page: Page, now: Date) {
            await page.clock.setFixedTime(now)
            await page.goto('/dashboard/http/services/Swagger%20Petstore')
            await page.getByRole('tab', { name: 'Paths' }).click()
            return useTable(page.getByRole('table', { name: 'Paths' }), paths)
        }

        test('shows only the time for a request today, the full timestamp as tooltip', async ({ page }) => {
            const table = await openPaths(page, dayjs.unix(lastPetRequest).endOf('day').toDate())

            const cell = table.getRow(1).getCellByName('Last')
            await expect(cell).toHaveText(dayjs.unix(lastPetRequest).format('HH:mm:ss'))
            await expect(cell).toHaveAttribute('title', formatTimestamp(lastPetRequest))
            await expect(table.getRow(2).getCellByName('Last')).toHaveText('-')
            await expect(table.getRow(2).getCellByName('Last')).not.toHaveAttribute('title', /.+/)
        })

        test('shows month, day and time without seconds for an earlier day of this year', async ({ page }) => {
            const table = await openPaths(page, new Date(2022, 5, 1, 12, 0, 0))

            const cell = table.getRow(1).getCellByName('Last')
            await expect(cell).toHaveText(dayjs.unix(lastPetRequest).format('MM-DD HH:mm'))
            await expect(cell).toHaveAttribute('title', formatTimestamp(lastPetRequest))
        })

        test('shows only the date for an earlier year', async ({ page }) => {
            const table = await openPaths(page, new Date(2023, 5, 1, 12, 0, 0))

            await expect(table.getRow(1).getCellByName('Last')).toHaveText(dayjs.unix(lastPetRequest).format('YYYY-MM-DD'))
        })

        test('does not wrap at a narrow viewport', async ({ page }) => {
            await page.setViewportSize({ width: 900, height: 900 })
            const table = await openPaths(page, new Date(2022, 5, 1, 12, 0, 0))

            const row = table.getRow(1)
            expect(await isSingleLine(row.getCellByName('Last'), row.getCellByName('Req / Err'))).toBe(true)
        })

        test('the Methods table shows the short format as well', async ({ page }) => {
            await page.clock.setFixedTime(dayjs.unix(lastPetRequest).endOf('day').toDate())
            await page.goto('/dashboard/http/services/Swagger%20Petstore/paths/pet')

            const methods = useTable(page.getByRole('table', { name: 'Methods' }), ['Method', 'Operation ID', 'Summary', 'Last'])
            await expect(methods.getByRole('columnheader', { name: 'Last', exact: true })).toHaveAttribute('title', 'Time of the last request')
            const cell = methods.getRow(1).getCellByName('Last')
            await expect(cell).toHaveText(dayjs.unix(lastPetRequest).format('HH:mm:ss'))
            await expect(cell).toHaveAttribute('title', formatTimestamp(lastPetRequest))
        })
    })

    test.describe('URLs from before paths moved below /paths', () => {
        test('a path redirects to /paths/', async ({ page }) => {
            await page.goto('/dashboard/http/services/Swagger%20Petstore/pet/%7BpetId%7D')

            await expect(page).toHaveURL(/\/dashboard\/http\/services\/Swagger%20Petstore\/paths\/pet\/%7BpetId%7D$/)
            await expect(page.getByRole('table', { name: 'Methods' })).toBeVisible()
        })

        test('an operation redirects to /paths/', async ({ page }) => {
            await page.goto('/dashboard/http/services/Swagger%20Petstore/pet/%7BpetId%7D/post')

            await expect(page).toHaveURL(/\/dashboard\/http\/services\/Swagger%20Petstore\/paths\/pet\/%7BpetId%7D\/post$/)
            await expect(page.getByRole('table', { name: 'Parameters' })).toBeVisible()
        })

        test('keeps the query and the hash', async ({ page }) => {
            await page.goto('/dashboard/http/services/Swagger%20Petstore/pet/%7BpetId%7D/get?foo=bar#baz')

            await expect(page).toHaveURL(/\/paths\/pet\/%7BpetId%7D\/get\?foo=bar#baz$/)
        })
    })

    test('Verify sorted parameters of a request event', async ({ dashboard, page }) => {
        await dashboard.open()
        await page.getByRole('link', { name: 'HTTP', exact: true }).click()

        const log = new HttpRequestLogModel(page)
        await log.rows.filter({ hasText: 'requestWithParams' }).first().click()
        await log.panel.fullDetails.click()

        const table = page.getByRole('table').filter({ hasText: 'OpenAPI Defined' })
        const parameters = useTable(table, ['Switcher', 'Type', 'Name', 'Value', 'OpenAPI Defined'])
        await test.step('Verify parameters defined in OpenAPI come first, sorted by name', async () => {
            await expect(parameters.getRow(1).getCellByName('Name')).toHaveText('debug')
            await expect(parameters.getRow(1).getCellByName('OpenAPI Defined')).toHaveText('true')
            await expect(parameters.getRow(2).getCellByName('Name')).toHaveText('foo')
            await expect(parameters.getRow(2).getCellByName('OpenAPI Defined')).toHaveText('true')
            await expect(parameters.getRow(3).getCellByName('Name')).toHaveText('noSpec')
            await expect(parameters.getRow(3).getCellByName('OpenAPI Defined')).toHaveText('false')
        })
    })
})
