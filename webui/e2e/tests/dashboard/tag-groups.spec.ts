import type { Locator, Page } from '@playwright/test'
import { test, expect } from '../models/fixture-dashboard'
import { EntryListModel, type Noun } from '../models/entry-list'

// Each list of a service with tags (HTTP paths, Kafka and MQTT topics, Websocket channels) can show
// its entries A-Z or grouped by tag. The choice is saved per service as `<protocol>-<service>-group`.

interface List {
    protocol: string
    service: string
    path: string
    noun: Noun
    az: string[]
    // the title of a group is its tag, the description is its tooltip
    groups: { heading: string, description?: string, rows: string[] }[]
}

const lists: List[] = [
    {
        protocol: 'http',
        service: 'Books API',
        path: '/dashboard/http/services/Books%20API',
        noun: 'paths',
        az: ['/books', '/books/{id}', '/users'],
        groups: [
            { heading: 'books', description: 'Manage the books of the library', rows: ['/books'] },
            { heading: 'Untagged', rows: ['/books/{id}', '/users'] },
        ],
    },
    {
        protocol: 'kafka',
        service: 'Kafka World',
        path: '/dashboard/kafka/service/Kafka%20World',
        noun: 'topics',
        az: ['mokapi.shop.avro', 'mokapi.shop.products', 'mokapi.shop.userSignedUp', 'orders.{region}.{eventType}'],
        groups: [
            { heading: 'shop', description: 'Events of the web shop', rows: ['mokapi.shop.products', 'mokapi.shop.userSignedUp'] },
            { heading: 'users', description: 'Everything about user accounts', rows: ['mokapi.shop.userSignedUp'] },
            { heading: 'Untagged', rows: ['mokapi.shop.avro', 'orders.{region}.{eventType}'] },
        ],
    },
    {
        protocol: 'mqtt',
        service: 'MQTT Temperature Sensor API',
        path: '/dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API',
        noun: 'topics',
        az: ['home/livingroom/temperature', 'sensors/{sensorId}/data'],
        groups: [
            { heading: 'home', description: 'Rooms of the house', rows: ['home/livingroom/temperature'] },
            { heading: 'sensors', description: 'Measurements of the temperature sensors', rows: ['home/livingroom/temperature', 'sensors/{sensorId}/data'] },
        ],
    },
    {
        protocol: 'websocket',
        service: 'WebSocket Chat API',
        path: '/dashboard/websocket/service/WebSocket%20Chat%20API',
        noun: 'channels',
        az: ['/chat', '/chats/{chatId}'],
        groups: [
            { heading: 'broadcast', description: 'Messages for every connected client', rows: ['/chat'] },
            { heading: 'chat', description: 'Chat messages between users', rows: ['/chat', '/chats/{chatId}'] },
        ],
    },
]

function useList(page: Page, list: Pick<List, 'noun'> & Partial<List>) {
    const entries = new EntryListModel(page, list.noun)
    const switchGroup = page.getByRole('group', { name: 'Group rows' })
    return {
        entries,
        az: switchGroup.getByRole('button', { name: 'A-Z' }),
        byTag: switchGroup.getByRole('button', { name: 'By tag' }),
        headings: entries.region.getByRole('heading', { level: 3 }),
        names: entries.region.locator('.entry-name'),
        groupNames: (i: number) => entries.region.locator('ul.entry-rows').nth(i).locator('.entry-name'),
        storageKey: `${list.protocol}-${list.service}-group`,
    }
}

for (const list of lists) {
    test.describe(`Dashboard A-Z / By tag: ${list.protocol} ${list.service}`, () => {
        test('shows the entries A-Z by default', async ({ page }) => {
            const { az, byTag, headings, names } = useList(page, list)
            await page.goto(list.path)

            await expect(az).toHaveAttribute('aria-pressed', 'true')
            await expect(byTag).toHaveAttribute('aria-pressed', 'false')
            await expect(headings).toHaveCount(0)
            await expect(names).toHaveText(list.az)
        })

        test('By tag shows a heading per tag, its description is the tooltip, and the entries below', async ({ page }) => {
            const { az, byTag, headings, groupNames } = useList(page, list)
            await page.goto(list.path)

            await byTag.click()

            await expect(byTag).toHaveAttribute('aria-pressed', 'true')
            await expect(az).toHaveAttribute('aria-pressed', 'false')
            await expect(headings).toHaveText(list.groups.map(g => g.heading))
            for (const [i, group] of list.groups.entries()) {
                if (group.description) {
                    await expect(headings.nth(i)).toHaveAttribute('title', group.description)
                } else {
                    await expect(headings.nth(i)).not.toHaveAttribute('title')
                }
                await expect(groupNames(i)).toHaveText(group.rows)
            }
        })

        test('A-Z shows the single list again', async ({ page }) => {
            const { az, byTag, headings, names } = useList(page, list)
            await page.goto(list.path)
            await byTag.click()

            await az.click()

            await expect(headings).toHaveCount(0)
            await expect(names).toHaveText(list.az)
        })

        test('saves the choice for this service and restores it after a reload', async ({ page }) => {
            const { byTag, headings, storageKey } = useList(page, list)
            await page.goto(list.path)

            await byTag.click()

            expect(await page.evaluate(key => localStorage.getItem(key), storageKey)).toBe('"tag"')
            await page.reload()
            await expect(byTag).toHaveAttribute('aria-pressed', 'true')
            await expect(headings).toHaveText(list.groups.map(g => g.heading))
        })
    })
}

test.describe('Dashboard A-Z / By tag: HTTP', () => {
    test('a path with operations of several tags appears in each group, sorted', async ({ page }) => {
        await page.goto('/dashboard/http/services/Swagger%20Petstore')
        const { byTag, headings, groupNames } = useList(page, { noun: 'paths' })

        await byTag.click()

        await expect(headings).toHaveText(['custom', 'pet', 'post'])
        await expect(groupNames(0)).toHaveText(['/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'])
        await expect(groupNames(1)).toHaveText(['/pet deprecated', '/pet/{petId}', '/pet/findByStatus'])
        await expect(groupNames(2)).toHaveText(['/pet deprecated', '/pet/{petId}', '/Zorem/ipsum/dolor/sit/amet/consetetur/sadipscing/elitr/sed/diam/nonumy/eirmod'])
    })

    test('the selected path is marked in each group that holds it', async ({ page }) => {
        await page.goto('/dashboard/http/services/Swagger%20Petstore/paths/pet/%7BpetId%7D')
        const { byTag, entries } = useList(page, { noun: 'paths' })

        await byTag.click()

        await expect(entries.links.filter({ hasText: '/pet/{petId}' })).toHaveCount(2)
        await expect(entries.region.locator('a[aria-current="page"]')).toHaveCount(2)
    })
})

test.describe('Dashboard A-Z / By tag: saved per service', () => {
    test('another service keeps its own setting', async ({ page }) => {
        const kafka = lists[1]!
        const mqtt = lists[2]!
        await page.goto(kafka.path)
        await page.getByRole('button', { name: 'By tag' }).click()

        await page.goto(mqtt.path)
        await expect(page.getByRole('button', { name: 'A-Z' })).toHaveAttribute('aria-pressed', 'true')
        await expect(useList(page, mqtt).headings).toHaveCount(0)

        await page.goto(kafka.path)
        await expect(page.getByRole('button', { name: 'By tag' })).toHaveAttribute('aria-pressed', 'true')
        expect(await page.evaluate(() => localStorage.getItem('mqtt-MQTT Temperature Sensor API-group'))).toBeNull()
    })
})

// The tag filter is a button Tags that opens the boxes. The selected tags are a chip below the row.
test.describe('Dashboard A-Z / By tag: tag filter', () => {
    const kafka = lists[1]!
    const tags = (page: Page) => page.getByRole('button', { name: 'Tags' })
    const chip = (page: Page) => page.locator('.tag-chip')

    test('the boxes filter the entries in A-Z as before', async ({ page }) => {
        const { names } = useList(page, kafka)
        await page.goto(kafka.path)
        await tags(page).click()

        await page.getByRole('checkbox', { name: 'users' }).uncheck()
        await expect(names).toHaveText(['mokapi.shop.products', 'mokapi.shop.userSignedUp'])

        await page.getByRole('checkbox', { name: 'shop' }).uncheck()
        await expect(names).toHaveCount(0)

        await page.getByRole('checkbox', { name: 'All' }).check()
        await expect(names).toHaveText(kafka.az)
    })

    test('says what the selection leaves, and Clear filter brings the entries back', async ({ page }) => {
        const { entries } = useList(page, kafka)
        await page.goto(kafka.path)
        await tags(page).click()

        await page.getByRole('checkbox', { name: 'users' }).uncheck()
        await expect(chip(page)).toHaveText('Tags: shop')

        await page.getByRole('checkbox', { name: 'shop' }).uncheck()
        await expect(chip(page)).toHaveText('Tags: none')
        await expect(entries.region.getByText('No match for the selected tags')).toBeVisible()

        await entries.region.getByRole('button', { name: 'Clear filter' }).click()

        await expect(entries.links).toHaveCount(4)
        await expect(chip(page)).toHaveCount(0)
    })

    test('the chip removes the filter with its ×', async ({ page }) => {
        const { entries } = useList(page, kafka)
        await page.goto(kafka.path)
        await tags(page).click()
        await page.getByRole('checkbox', { name: 'users' }).uncheck()
        await expect(entries.links).toHaveCount(2)

        await page.getByRole('button', { name: 'Remove the tag filter' }).click()

        await expect(entries.links).toHaveCount(4)
        await expect(chip(page)).toHaveCount(0)
    })

    test('By tag shows only the groups of the selected tags', async ({ page }) => {
        const { headings, groupNames } = useList(page, kafka)
        await page.goto(kafka.path)
        await page.getByRole('button', { name: 'By tag' }).click()
        await tags(page).click()

        await page.getByRole('checkbox', { name: 'shop' }).uncheck()

        await expect(headings).toHaveText(['users'])
        await expect(groupNames(0)).toHaveText(['mokapi.shop.userSignedUp'])

        await page.getByRole('checkbox', { name: 'All' }).check()
        await expect(headings).toHaveCount(3)
    })

    test('a click on an entry in a group opens it on the right and marks it in each group', async ({ page }) => {
        const { entries } = useList(page, kafka)
        await page.goto(kafka.path)
        await page.getByRole('button', { name: 'By tag' }).click()

        await entries.links.filter({ hasText: 'mokapi.shop.userSignedUp' }).first().click()

        await expect(page).toHaveURL(/\/dashboard\/kafka\/service\/Kafka%20World\/topics\/mokapi\.shop\.userSignedUp/)
        await expect(entries.region.locator('a[aria-current="page"]')).toHaveCount(2)
    })
})

// The text filter, Tags and the A-Z / By tag switch share one row above the list: filter left, switch right.
test.describe('Dashboard A-Z / By tag: toolbar', () => {
    const kafka = lists[1]!
    const petstore = '/dashboard/http/services/Swagger%20Petstore'

    async function box(locator: Locator) {
        const b = await locator.boundingBox()
        expect(b, 'element is rendered').not.toBeNull()
        return b!
    }

    function useToolbar(page: Page, noun: Noun) {
        const entries = new EntryListModel(page, noun)
        return {
            entries,
            filter: entries.filter,
            tags: entries.region.getByRole('button', { name: 'Tags' }),
            switchGroup: page.getByRole('group', { name: 'Group rows' }),
            help: page.locator('#tag-help'),
        }
    }

    async function expectOneRowInTheList(page: Page, noun: Noun) {
        const { entries, filter, tags, switchGroup } = useToolbar(page, noun)
        await expect(filter).toBeVisible()
        await expect(tags).toBeVisible()
        await expect(switchGroup).toBeVisible()

        const [f, t, s, area] = [await box(filter), await box(tags), await box(switchGroup), await box(entries.region)]

        expect(s.y, 'switch starts above the end of the filter').toBeLessThan(f.y + f.height)
        expect(f.y, 'filter starts above the end of the switch').toBeLessThan(s.y + s.height)
        expect(f.x + f.width, 'filter is left of Tags').toBeLessThanOrEqual(t.x)
        expect(t.x + t.width, 'Tags is left of the switch').toBeLessThanOrEqual(s.x)
        expect(Math.abs(s.x + s.width - (area.x + area.width)), 'switch ends at the right edge of the list').toBeLessThanOrEqual(2)
    }

    test('filter, Tags and switch are in one row, the switch on the right', async ({ page }) => {
        await page.goto(kafka.path)

        await expectOneRowInTheList(page, 'topics')
    })

    // the row doesn't wrap, the filter gives way
    test('stay in one row on a narrow width, the switch still on the right', async ({ page }) => {
        await page.setViewportSize({ width: 360, height: 800 })
        await page.goto(petstore)

        await expectOneRowInTheList(page, 'paths')
    })

    test('with one tag there is no button Tags, the filter and the switch are shown, the switch on the right', async ({ page }) => {
        const list = lists[0]!
        await page.goto(list.path)
        const { entries, filter, tags, switchGroup } = useToolbar(page, list.noun)

        await expect(switchGroup).toBeVisible()
        await expect(filter).toBeVisible()
        await expect(tags).toHaveCount(0)
        const [s, area] = [await box(switchGroup), await box(entries.region)]
        expect(Math.abs(s.x + s.width - (area.x + area.width)), 'switch ends at the right edge of the list').toBeLessThanOrEqual(2)
    })

    // the toolbar looks like the other small controls of the dashboard: a compact switch, one centered
    // line, directly above its list
    const proportions = [
        { name: 'several tags', path: petstore, noun: 'paths' as const, withTags: true },
        { name: 'one tag', path: lists[0]!.path, noun: 'paths' as const, withTags: false },
    ]
    for (const { name, path, noun, withTags } of proportions) {
        test(`${name}: compact switch, centered, balanced spacing`, async ({ page }) => {
            await page.goto(path)
            const { entries, tags, switchGroup } = useToolbar(page, noun)
            await expect(switchGroup).toBeVisible()

            const s = await box(switchGroup)
            const toolbar = await box(switchGroup.locator('xpath=../..'))
            const list = await box(entries.scroller)
            const buttonFontSize = await switchGroup.getByRole('button', { name: 'A-Z' })
                .evaluate(el => parseFloat(getComputedStyle(el).fontSize))

            expect.soft(s.height, 'switch is as small as the other small controls').toBeLessThanOrEqual(26)
            expect.soft(buttonFontSize, 'switch uses the small dashboard font').toBeLessThanOrEqual(12)

            if (withTags) {
                const t = await box(tags)
                expect.soft(Math.abs((t.y + t.height / 2) - (s.y + s.height / 2)),
                    'Tags and switch are centered on one line').toBeLessThanOrEqual(2)
            }

            const below = list.y - (toolbar.y + toolbar.height)
            expect.soft(below, `space toolbar to list (${below}) is small`).toBeLessThanOrEqual(16)
        })
    }

    test('without tags neither Tags nor the switch is shown, the filter stays', async ({ page }) => {
        // the mock has no service without tags: remove them from the topics of Kafka World
        await page.route(/\/api\/services\/kafka\/Kafka%20World$/, async route => {
            const response = await route.fetch()
            const service = await response.json()
            for (const topic of service.topics) {
                delete topic.tags
            }
            await route.fulfill({ response, json: service })
        })
        await page.goto(kafka.path)
        const { entries, tags, switchGroup } = useToolbar(page, 'topics')

        await expect(entries.links).toHaveCount(4)
        await expect(entries.filter).toBeVisible()
        await expect(switchGroup).toHaveCount(0)
        await expect(tags).toHaveCount(0)
    })

    const texts = [
        { name: 'HTTP', path: petstore, noun: 'paths' as const },
        { name: 'Kafka', path: kafka.path, noun: 'topics' as const },
        { name: 'MQTT', path: lists[2]!.path, noun: 'topics' as const },
        { name: 'Websocket', path: lists[3]!.path, noun: 'channels' as const },
    ]
    for (const { name, path, noun } of texts) {
        test(`${name}: legend and help text name the ${noun}, "All" has straight quotes`, async ({ page }) => {
            await page.goto(path)
            const { tags, help } = useToolbar(page, noun)

            await tags.click()

            await expect(page.getByRole('group', { name: `Filter ${noun} by tags` })).toHaveCount(1)
            await expect(help).toHaveText(`Select one or more tags to filter the ${noun}. Selecting "All" enables all tags.`)
        })
    }
})
