import { describe, expect, it } from 'vitest'
import { orderedResponses, pickByKey, statusKey } from './http-operation'

const response = (statusCode: number | string) => ({ statusCode }) as HttpResponse

describe('orderedResponses', () => {
    it('lists the status codes ascending and the others (default, 4XX) last', () => {
        const ordered = orderedResponses([response('default'), response(404), response('4XX'), response(200)])

        expect(ordered.map(r => r.statusCode)).toEqual([200, 404, 'default', '4XX'])
    })

    it('keeps the order of the others', () => {
        expect(orderedResponses([response('default'), response('4XX'), response(200)]).map(r => r.statusCode)).toEqual([200, 'default', '4XX'])
        expect(orderedResponses([response('4XX'), response('default')]).map(r => r.statusCode)).toEqual(['4XX', 'default'])
    })

    it('does not change the response of the operation', () => {
        const responses = [response(404), response(200)]

        orderedResponses(responses)

        expect(responses.map(r => r.statusCode)).toEqual([404, 200])
    })

    it('has no responses for an operation without', () => {
        expect(orderedResponses(undefined)).toEqual([])
    })
})

describe('statusKey', () => {
    it('is the status code as text, the same for a number and a string', () => {
        expect(statusKey(response(200))).toBe('200')
        expect(statusKey(response('default'))).toBe('default')
    })
})

describe('pickByKey', () => {
    const items = [{ type: 'application/json' }, { type: 'application/xml' }]
    const type = (i: { type: string }) => i.type

    it('is the picked item', () => {
        expect(pickByKey(items, type, 'application/xml')).toBe(items[1])
    })

    it('is the first item as long as nothing was picked', () => {
        expect(pickByKey(items, type, undefined)).toBe(items[0])
    })

    it('falls back to the first item when the picked one is gone', () => {
        expect(pickByKey(items, type, 'application/yaml')).toBe(items[0])
    })

    it('finds the picked item in the new object after a reload, as the pick is a key', () => {
        const reloaded = [{ type: 'application/json' }, { type: 'application/xml' }]

        expect(pickByKey(reloaded, type, 'application/xml')).toBe(reloaded[1])
    })

    it('is nothing without items', () => {
        expect(pickByKey(undefined, type, 'a')).toBeUndefined()
        expect(pickByKey([], type, 'a')).toBeUndefined()
    })
})
