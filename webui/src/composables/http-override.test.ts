import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import {
    applyOverride,
    describeEventOverride,
    formFromOverride,
    formatSince,
    overrideBody,
    overrideFileName,
    overrideScript,
    removeOverride,
    statusOptions,
    useOverrideDisclosure,
    validateOverrideForm,
    type OverrideScriptInput
} from './http-override'

// The file is the one the acceptance suite runs (acceptance/http_override_test.go)
const golden = import.meta.glob('../../../acceptance/http-override/override-getPetById.js', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

const petById: OverrideScriptInput = { api: 'Petstore', method: 'get', path: '/pets/{petId}', operationId: 'getPetById', statusCode: 503, delay: 500 }

describe('statusOptions', () => {
    it('lists exact codes, then ranges, then default', () => {
        const options = statusOptions([{ statusCode: 'default' }, { statusCode: '4XX' }, { statusCode: 404 }, { statusCode: 200 }])

        expect(options.map(o => o.key)).toEqual(['200', '404', '4XX', 'default'])
    })

    it('labels an exact code with its reason phrase and needs no code field', () => {
        const [option] = statusOptions([{ statusCode: 503 }])

        expect(option).toEqual({ key: '503', label: '503 Service Unavailable', needsCode: false })
    })

    it('asks for a code for a range and for default', () => {
        const [range, fallback] = statusOptions([{ statusCode: '4xx' }, { statusCode: 'default' }])

        expect(range).toEqual({ key: '4XX', label: '4XX', needsCode: true, range: 4 })
        expect(fallback).toEqual({ key: 'default', label: 'default', needsCode: true })
    })

    it('is empty without responses', () => {
        expect(statusOptions(undefined)).toEqual([])
    })
})

describe('overrideBody', () => {
    it.each([
        { name: 'exact status', form: { key: '503', code: '', delay: '' }, body: { statusCode: 503 } },
        { name: 'range with code', form: { key: '4XX', code: '418', delay: '' }, body: { statusCode: 418 } },
        { name: 'default with code', form: { key: 'default', code: '599', delay: '' }, body: { statusCode: 599 } },
        { name: 'delay only', form: { key: '', code: '', delay: '2000' }, body: { delay: 2000 } },
        { name: 'both', form: { key: '503', code: '', delay: '300' }, body: { statusCode: 503, delay: 300 } },
        { name: 'a delay of 0 is no delay', form: { key: '503', code: '', delay: '0' }, body: { statusCode: 503 } },
        { name: 'nothing', form: { key: '', code: '', delay: '' }, body: {} },
    ])('$name', ({ form, body }) => {
        expect(overrideBody(form)).toEqual(body)
    })
})

describe('validateOverrideForm', () => {
    it.each([
        { name: 'exact status', form: { key: '404', code: '', delay: '' }, errors: {} },
        { name: 'delay only', form: { key: '', code: '', delay: '10' }, errors: {} },
        { name: 'code inside a range', form: { key: '4XX', code: '418', delay: '' }, errors: {} },
        { name: 'any code for default', form: { key: 'default', code: '599', delay: '' }, errors: {} },
        { name: 'nothing set', form: { key: '', code: '', delay: '' }, errors: { form: 'Choose a status or enter a delay' } },
        { name: 'a delay of 0 alone', form: { key: '', code: '', delay: '0' }, errors: { form: 'Choose a status or enter a delay' } },
        { name: 'range without code', form: { key: '4XX', code: '', delay: '' }, errors: { code: 'Enter a status code' } },
        { name: 'default without code', form: { key: 'default', code: '', delay: '' }, errors: { code: 'Enter a status code' } },
        { name: 'code outside the range', form: { key: '4XX', code: '503', delay: '' }, errors: { code: 'The code must be between 400 and 499' } },
        { name: 'code below 100', form: { key: 'default', code: '99', delay: '' }, errors: { code: 'The code must be between 100 and 599' } },
        { name: 'code above 599', form: { key: 'default', code: '600', delay: '' }, errors: { code: 'The code must be between 100 and 599' } },
        { name: 'code is not a whole number', form: { key: 'default', code: '40.5', delay: '' }, errors: { code: 'The code must be a whole number' } },
        { name: 'code is not a number', form: { key: 'default', code: 'abc', delay: '' }, errors: { code: 'The code must be a whole number' } },
        { name: 'negative delay', form: { key: '200', code: '', delay: '-1' }, errors: { delay: 'The delay must be a whole number of milliseconds, 0 or more' } },
        { name: 'fractional delay', form: { key: '200', code: '', delay: '1.5' }, errors: { delay: 'The delay must be a whole number of milliseconds, 0 or more' } },
        { name: 'delay is not a number', form: { key: '', code: '', delay: 'soon' }, errors: { delay: 'The delay must be a whole number of milliseconds, 0 or more' } },
    ])('$name', ({ form, errors }) => {
        expect(validateOverrideForm(form)).toEqual(errors)
    })

    it('ignores a typed code once an exact status is chosen', () => {
        expect(validateOverrideForm({ key: '200', code: 'abc', delay: '' })).toEqual({})
    })
})

describe('formFromOverride', () => {
    const responses = [{ statusCode: 200 }, { statusCode: '4XX' }, { statusCode: 'default' }]

    it('is empty without an override', () => {
        expect(formFromOverride(undefined, responses)).toEqual({ key: '', code: '', delay: '' })
    })

    it('maps a code to its response, exact first', () => {
        expect(formFromOverride({ statusCode: 200, delay: 500 }, responses)).toEqual({ key: '200', code: '', delay: '500' })
    })

    it('maps a code to its range', () => {
        expect(formFromOverride({ statusCode: 418 }, responses)).toEqual({ key: '4XX', code: '418', delay: '' })
    })

    it('maps any other code to default', () => {
        expect(formFromOverride({ statusCode: 503 }, responses)).toEqual({ key: 'default', code: '503', delay: '' })
    })

    it('leaves the status empty when no response defines the code anymore', () => {
        expect(formFromOverride({ statusCode: 503, delay: 20 }, [{ statusCode: 200 }])).toEqual({ key: '', code: '', delay: '20' })
    })

    it('shows a delay alone', () => {
        expect(formFromOverride({ delay: 2000 }, responses)).toEqual({ key: '', code: '', delay: '2000' })
    })
})

describe('formatSince', () => {
    it('shows the local time as HH:mm', () => {
        const since = '2023-02-14T10:30:00+01:00'

        expect(formatSince(since)).toMatch(/^\d{2}:\d{2}$/)
        expect(formatSince(since)).toBe(new Date(since).toTimeString().slice(0, 5))
    })
})

describe('describeEventOverride', () => {
    it.each([
        { name: 'status and delay', override: { statusCode: 503, delay: 2000 }, text: '503 after 2000 ms' },
        { name: 'status only', override: { statusCode: 503 }, text: '503' },
        { name: 'delay only', override: { delay: 2000 }, text: 'after 2000 ms' },
        { name: 'skipped', override: { statusCode: 503, delay: 2000, skipped: 'stream' as const }, text: 'not applied: a handler started a stream' },
    ])('$name', ({ override, text }) => {
        expect(describeEventOverride(override)).toBe(text)
    })
})

describe('overrideScript', () => {
    it('equals the golden file of the acceptance test', () => {
        const [file] = Object.values(golden)

        expect(file).toBeDefined()
        expect(overrideScript(petById)).toBe(file)
    })

    it('registers the handler with the operation id', () => {
        const script = overrideScript(petById)

        expect(script).toContain(".operation('getPetById', async (request, response) => {")
        expect(script).not.toContain(".get('")
    })

    it('uses the router of the method without an operation id', () => {
        const script = overrideScript({ ...petById, operationId: undefined, method: 'DELETE' })

        expect(script).toContain(".delete('/pets/{petId}', async (request, response) => {")
        expect(script).toContain('DELETE /pets/{petId} returns 503 after 500 ms.')
    })

    it.each(['get', 'post', 'put', 'patch', 'delete', 'head', 'options', 'trace', 'query'])('has a router method for %s', (method) => {
        expect(overrideScript({ ...petById, operationId: '', method })).toContain(`.${method}('/pets/{petId}'`)
    })

    it('checks request.method on a route for a method without a router method', () => {
        const script = overrideScript({ ...petById, operationId: undefined, method: 'purge' })

        expect(script).toBe(`import { app, delay } from 'mokapi'

export default function() {
    // Override created in the dashboard: PURGE /pets/{petId} returns 503 after 500 ms.
    // priority -100 runs this handler after the others. Unlike the dashboard override,
    // a handler that calls stopPropagation() stops it.
    app.api('Petstore').http()
        .route('/pets/{petId}')
        .use(async (request, response) => {
            if (request.method !== 'PURGE') {
                return
            }
            await delay(500)
            response.rebuild(503)
        }, { priority: -100 })
}
`)
    })

    it('has no delay without a delay', () => {
        const script = overrideScript({ ...petById, delay: undefined })

        expect(script).toContain("import { app } from 'mokapi'")
        expect(script).not.toContain('delay')
        expect(script).not.toContain('async')
        expect(script).toContain('returns 503.')
        expect(script).toContain('response.rebuild(503)')
    })

    it('has no rebuild without a status', () => {
        const script = overrideScript({ ...petById, statusCode: undefined, delay: 2000 })

        expect(script).not.toContain('rebuild')
        expect(script).toContain('await delay(2000)')
        expect(script).toContain('GET /pets/{petId} responds after 2000 ms.')
        expect(script).toContain('async (request, response) => {')
    })

    it('escapes quotes and backslashes in strings', () => {
        const script = overrideScript({ ...petById, api: "Pet's \\ Store", operationId: "it's", path: "/it's" })

        expect(script).toContain("app.api('Pet\\'s \\\\ Store')")
        expect(script).toContain(".operation('it\\'s'")
        expect(overrideScript({ ...petById, operationId: undefined, path: "/it's" })).toContain(".get('/it\\'s'")
    })
})

describe('overrideFileName', () => {
    it('uses the operation id', () => {
        expect(overrideFileName({ operationId: 'getPetById', method: 'get', path: '/pets/{petId}' })).toBe('override-getPetById.js')
    })

    it('is built from method and path without an operation id', () => {
        expect(overrideFileName({ method: 'GET', path: '/pets/{petId}' })).toBe('override-get-pets-petId.js')
        expect(overrideFileName({ operationId: '', method: 'post', path: '/pet/findByStatus' })).toBe('override-post-pet-findByStatus.js')
    })

    it('is just the method for the root path', () => {
        expect(overrideFileName({ method: 'get', path: '/' })).toBe('override-get.js')
    })

    it('replaces characters that are bad in a file name', () => {
        expect(overrideFileName({ operationId: 'a b/c', method: 'get', path: '/x' })).toBe('override-a-b-c.js')
    })
})

describe('applyOverride and removeOverride', () => {
    afterEach(() => {
        vi.unstubAllGlobals()
    })

    function stubFetch(response: Response) {
        const fetchStub = vi.fn().mockResolvedValue(response)
        vi.stubGlobal('fetch', fetchStub)
        return fetchStub
    }

    it('PUTs the body to the override of the operation', async () => {
        const fetchStub = stubFetch(new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } }))

        await applyOverride('Swagger Petstore', 'GET', '/pet/{petId}', { statusCode: 503, delay: 2000 })

        const [url, init] = fetchStub.mock.calls[0]!
        expect(url).toBe('/api/services/http/Swagger%20Petstore/override?method=get&path=%2Fpet%2F%7BpetId%7D')
        expect(init.method).toBe('PUT')
        expect(JSON.parse(init.body)).toEqual({ statusCode: 503, delay: 2000 })
        expect(init.headers).toEqual({ 'Content-Type': 'application/json' })
    })

    it('throws the message of the API', async () => {
        stubFetch(new Response('{"message":"status code 400 is not defined for GET /pet"}', { status: 400, headers: { 'Content-Type': 'application/json' } }))

        await expect(applyOverride('Petstore', 'get', '/pet', { statusCode: 400 })).rejects.toThrow('status code 400 is not defined for GET /pet')
    })

    it('throws the status when the answer has no message', async () => {
        stubFetch(new Response('', { status: 404, statusText: 'Not Found' }))

        await expect(applyOverride('Petstore', 'get', '/pet', { delay: 5 })).rejects.toThrow('404 Not Found')
    })

    it('DELETEs the override', async () => {
        const fetchStub = stubFetch(new Response(null, { status: 204 }))

        await removeOverride('Petstore', 'get', '/pets')

        const [url, init] = fetchStub.mock.calls[0]!
        expect(url).toBe('/api/services/http/Petstore/override?method=get&path=%2Fpets')
        expect(init.method).toBe('DELETE')
    })

    it('throws when removing fails', async () => {
        stubFetch(new Response('{"message":"operation GET /dogs not found"}', { status: 404, headers: { 'Content-Type': 'application/json' } }))

        await expect(removeOverride('Petstore', 'get', '/dogs')).rejects.toThrow('operation GET /dogs not found')
    })
})

describe('useOverrideDisclosure', () => {
    it('is closed without an override', () => {
        expect(useOverrideDisclosure(() => false).open.value).toBe(false)
    })

    it('is open while an override is active', () => {
        expect(useOverrideDisclosure(() => true).open.value).toBe(true)
    })

    it('opens and closes with toggle', () => {
        const { open, toggle } = useOverrideDisclosure(() => false)

        toggle()
        expect(open.value).toBe(true)
        toggle()
        expect(open.value).toBe(false)
    })

    it('opens when an override becomes active', async () => {
        const active = ref(false)
        const { open } = useOverrideDisclosure(() => active.value)

        active.value = true
        await nextTick()

        expect(open.value).toBe(true)
    })

    it('stays open when the override goes, a form is not closed under the user', async () => {
        const active = ref(true)
        const { open } = useOverrideDisclosure(() => active.value)

        active.value = false
        await nextTick()

        expect(open.value).toBe(true)
    })

    it('does not close an open form with a live update that changes nothing', async () => {
        const active = ref(false)
        const { open, toggle } = useOverrideDisclosure(() => active.value)
        toggle()

        active.value = false
        await nextTick()

        expect(open.value).toBe(true)
    })

    it('stays closed when the user closed it and the override stays active', async () => {
        const active = ref(true)
        const { open, toggle } = useOverrideDisclosure(() => active.value)
        toggle()

        active.value = true
        await nextTick()

        expect(open.value).toBe(false)
    })
})
