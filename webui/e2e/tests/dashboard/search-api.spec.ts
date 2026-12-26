import { test, expect } from '../models/fixture-dashboard'

// The mock of the dashboard API is a copy of api/handler_search.go and api/handler_ldap.go. The logic
// of the search is tested in src/test-support/search-mock.test.ts, here the answers go through
// Mokapi: OpenAPI schema and status codes.

const search = (page: { request: { get: (url: string) => Promise<import('@playwright/test').APIResponse> } }, query: string) =>
    page.request.get(`/api/search/query?${query}`)

test.describe('Mock of the search API', () => {
    test('answers a recorded result with its event', async ({ page }) => {
        const response = await search(page, 'q=findByStatus&group=recorded')

        expect(response.status()).toBe(200)
        const { results, total, facets } = await response.json()
        expect(total).toBe(3)
        const failedRequest = results.find((x: { event: { failure?: unknown } }) => x.event.failure)
        expect(failedRequest).toMatchObject({
            type: 'Event',
            title: 'http://127.0.0.1:18080/pet/findByStatus',
            time: '2023-02-13T08:49:25Z',
            fragments: ['/pet/<mark>findByStatus</mark>', 'http://127.0.0.1:18080/pet/<mark>findByStatus</mark>'],
            params: { type: 'event', 'traits.namespace': 'http', 'traits.name': 'Swagger Petstore' },
            event: { failure: { status: 'Script error', reason: 'An example script error message' } },
        })
        const event = await (await page.request.get(`/api/events/${failedRequest.params.id}`)).json()
        expect(failedRequest.event).toEqual(event)
        expect(facets.group).toEqual([
            { value: 'recorded', count: 3 }, { value: 'defined', count: 2 }, { value: 'files', count: 0 }])
    })

    test('lists the recorded results newest first', async ({ page }) => {
        const { results } = await (await search(page, 'q=&group=recorded&limit=100')).json()

        const times = results.map((x: { time: string }) => Date.parse(x.time))
        expect(times.length).toBeGreaterThan(20)
        expect(times).toEqual([...times].sort((a, b) => b - a))
    })

    test('answers an operation once, without a status', async ({ page }) => {
        const { results } = await (await search(page, 'q=findByStatus&group=defined')).json()

        expect(results.map((x: { params: object }) => x.params)).toEqual([
            { type: 'http', service: 'Swagger Petstore', path: '/pet/findByStatus', methods: 'get' },
            { type: 'http', service: 'Swagger Petstore', path: '/pet/findByStatus', method: 'GET' },
        ])
    })

    test('answers null and the numbers when nothing is found', async ({ page }) => {
        const body = await (await search(page, 'q=nothing-like-this&group=recorded')).json()

        expect(body.results).toBeNull()
        expect(body.total).toBe(0)
        expect(body.facets.group.map((x: { count: number }) => x.count)).toEqual([0, 0, 0])
    })

    test('ignores the old parameter type and has no facet type, like the API', async ({ page }) => {
        const plain = await (await search(page, 'q=pet&group=defined')).json()
        const withType = await (await search(page, 'q=pet&group=defined&type=Kafka')).json()

        expect(withType.total).toBe(plain.total)
        // Mokapi writes the keys in no fixed order
        expect(Object.keys(plain.facets).sort()).toEqual(['group', 'protocol'])
    })

    for (const [query, status, message] of [
        ['q=%22open&group=recorded', 400, "the query can't be read: parse error: unterminated quote"],
        ['q=name%3A&group=recorded', 400, "the query can't be read: syntax error"],
        ['q=pet&group=foo', 400, 'unknown group "foo"'],
        ['q=crash&group=recorded', 500, 'index closed'],
    ] as const) {
        test(`answers ${query} with ${status} and the message`, async ({ page }) => {
            const response = await search(page, query)

            expect(response.status()).toBe(status)
            expect(await response.json()).toEqual({ message })
        })
    }
})

test.describe('Mock of the LDAP entry API', () => {
    const entry = (page: { request: { get: (url: string) => Promise<import('@playwright/test').APIResponse> } }, service: string, query: string) =>
        page.request.get(`/api/services/ldap/${encodeURIComponent(service)}/entry${query}`)

    test('answers an entry with the password masked', async ({ page }) => {
        const response = await entry(page, 'LDAP Testserver', `?dn=${encodeURIComponent('CN=Alice, CN=Users,dc=mokapi,dc=io')}`)

        expect(response.status()).toBe(200)
        expect(await response.json()).toEqual({
            dn: 'cn=alice,cn=users,dc=mokapi,dc=io',
            attributes: {
                objectClass: ['top', 'person', 'inetOrgPerson'],
                cn: ['alice'],
                sn: ['Liddell'],
                mail: ['alice@mokapi.io'],
                userPassword: ['********'],
            },
        })
    })

    test('answers the root entry for an empty dn', async ({ page }) => {
        const response = await entry(page, 'LDAP Testserver', '?dn=')

        expect(response.status()).toBe(200)
        expect((await response.json()).dn).toBe('')
    })

    test('answers 404 without a body for an unknown service or entry', async ({ page }) => {
        for (const response of [
            await entry(page, 'Unknown', '?dn=cn%3Dalice'),
            await entry(page, 'LDAP Testserver', '?dn=cn%3Dnobody'),
        ]) {
            expect(response.status()).toBe(404)
            expect(await response.text()).toBe('')
        }
    })

    test('answers 400 for a missing dn', async ({ page }) => {
        const response = await entry(page, 'LDAP Testserver', '')

        expect(response.status()).toBe(400)
        expect(await response.json()).toEqual({ message: "missing query parameter 'dn'" })
    })
})
