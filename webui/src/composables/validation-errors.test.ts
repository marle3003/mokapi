import { describe, expect, it } from 'vitest'
import {
    errorCountText, firstViolationReason, mismatchSummary, notRecordedCount, summarizedFailure, errorTabCounts, unplacedMessage, validationGroups, validationTitle,
} from './validation-errors'

const error = (path: string, location?: string, more: Partial<ValidationError> = {}): ValidationError =>
    ({ location, path, keyword: 'type', message: `invalid ${path}`, ...more })
const plain = (message: string, location?: string): ValidationError => ({ location, message })

describe('errorCountText', () => {
    it.each([[1, '1 validation error'], [2, '2 validation errors'], [4998, '4998 validation errors']])('names %d', (count, text) => {
        expect(errorCountText(count)).toBe(text)
    })
})

describe('validationGroups', () => {
    it('lists nested reasons as rows below their violation, one level deeper', () => {
        const reason = error('/contact/mail', undefined, { errors: [error('/contact/mail/host')] })
        const [group] = validationGroups([error('/contact', 'request.body', { errors: [reason] }), error('/color', 'request.body')])

        expect(group.rows.map(row => row.kind === 'error' && [row.depth, row.path])).toEqual([
            [0, '/contact'], [1, '/contact/mail'], [2, '/contact/mail/host'], [0, '/color'],
        ])
    })

    it('calls the root of a body, or of a value without location, the whole document', () => {
        for (const location of ['request.body', 'response.body', undefined]) {
            const [group] = validationGroups([error('', location)])

            expect(group.rows[0]).toMatchObject({ path: '/', note: 'whole document' })
        }
    })

    it.each(['request.query.limit', 'request.path', 'message.key', 'message.header.traceId'])('calls the root of %s the whole value', location => {
        const [group] = validationGroups([error('', location)])

        expect(group.rows[0]).toMatchObject({ note: 'whole value' })
        expect(group.rows[0]).not.toHaveProperty('path', '/')
    })

    it('says "none" for an error without a position', () => {
        const [group] = validationGroups([plain('unexpected end of JSON input', 'request.body')])

        expect(group.rows[0]).toMatchObject({ note: 'none', message: 'unexpected end of JSON input' })
        expect(group.rows[0]).not.toHaveProperty('path')
    })

    it('keeps a nested root below a parameter a whole value', () => {
        const [group] = validationGroups([error('', 'request.query.limit', { errors: [error('')] })])

        expect(group.rows[1]).toMatchObject({ depth: 1, note: 'whole value' })
    })

    it('adds how many nested reasons are not recorded below the recorded ones', () => {
        const [group] = validationGroups([error('/a', undefined, { errors: [error('/a/b')], errorCount: 36 }), error('/c')])

        expect(group.rows[2]).toEqual({ kind: 'missing', depth: 1, count: 35 })
        expect(group.rows).toHaveLength(4)
    })

    it.each([
        ['request.body', 'Request body'],
        ['response.body', 'Response body'],
        ['request.query.limit', 'Query parameter limit'],
        ['request.path.petId', 'Path parameter petId'],
        ['request.header.X-Trace', 'Header parameter X-Trace'],
        ['request.cookie.a.b', 'Cookie parameter a.b'],
        ['request.path', 'Path parameter'],
        ['message.key', 'Key'],
        ['message.header.traceId', 'Header traceId'],
        [undefined, undefined],
    ])('has the heading for %s', (location, heading) => {
        const [group] = validationGroups([error('/a', location)])

        expect(group.heading).toBe(heading)
    })

    it('has a group per location in their order, each with its number of violations', () => {
        const groups = validationGroups([
            error('', 'request.query.status'),
            error('', 'request.query.limit', { errors: [error('')] }),
            error('/1', 'request.query.status'),
        ])

        expect(groups.map(g => [g.heading, g.count])).toEqual([['Query parameter status', 2], ['Query parameter limit', 1]])
    })

    it('counts all violations of a single location, also the ones that are not recorded', () => {
        const [group] = validationGroups([error('/0', 'request.body')], 5000)

        expect(group.count).toBe(5000)
    })
})

describe('notRecordedCount', () => {
    it('is the number of violations of a cut list that are missing', () => {
        expect(notRecordedCount([error('/0'), error('/1')], 5000)).toBe(4998)
    })

    it('is 0 for a list that was not cut', () => {
        expect(notRecordedCount([error('/0')])).toBe(0)
    })
})

describe('unplacedMessage', () => {
    it('is the message of a single error without a position', () => {
        expect(unplacedMessage([plain('parameter is required')])).toBe('parameter is required')
    })

    it.each([
        ['a violation with a path', [error('')]],
        ['several errors', [plain('a'), plain('b')]],
    ])('is undefined for %s', (_, errors) => {
        expect(unplacedMessage(errors)).toBeUndefined()
    })
})

describe('summarizedFailure', () => {
    const failure = { status: '500 Internal Server Error', reason: 'read request body failed: 2 validation errors:\n\t- ...' }
    const event = (data: object) => ({ traits: { namespace: 'http' }, data, failure }) as unknown as ServiceEvent
    const reason = (errors: ValidationError[], total?: number) =>
        summarizedFailure(event({ validationErrors: errors, validationErrorCount: total }))!.reason

    it('says how many errors are in the request body', () => {
        expect(reason([error('/a', 'request.body'), error('', 'request.body')])).toBe('2 validation errors in the request body')
    })

    it('names the one parameter that is invalid', () => {
        expect(reason([error('', 'request.query.limit')])).toBe('1 validation error in the query parameter limit')
    })

    it('names the response body', () => {
        expect(reason([error('/a', 'response.body')])).toBe('1 validation error in the response body')
    })

    it('says only the number for several locations', () => {
        expect(reason([error('', 'request.query.status'), error('', 'request.query.limit')])).toBe('2 validation errors')
    })

    it('says only the number for the parts of a message', () => {
        expect(reason([error('', 'message.key')])).toBe('1 validation error')
    })

    it('uses the full number of a cut list, without thousands separator', () => {
        expect(reason([error('/0', 'request.body')], 5000)).toBe('5000 validation errors in the request body')
    })

    it('says the message of an error without a position', () => {
        expect(reason([plain('unexpected end of JSON input', 'request.body')])).toBe('unexpected end of JSON input')
    })

    it('keeps the failure without violations, and the status with them', () => {
        expect(summarizedFailure(event({}))).toBe(failure)
        expect(summarizedFailure(event({ validationErrors: [error('')] }))!.status).toBe('500 Internal Server Error')
    })
})

describe('mismatchSummary', () => {
    it('counts the messages of the channel that the data matches none of', () => {
        expect(mismatchSummary({ Chat: [error('')], Typing: [error('/a'), error('/b')] }, '/chats/{chatId}'))
            .toBe('Matches none of the 2 messages of /chats/{chatId}')
    })

    it('names the one message of a channel', () => {
        expect(mismatchSummary({ Chat: [error('')] }, '/chat')).toBe('Does not match the message of /chat')
    })

    it('says the message of an error without a position that all messages have', () => {
        const json = [plain('invalid json format: unexpected p')]
        expect(mismatchSummary({ Chat: json, Typing: json }, '/chat')).toBe('invalid json format: unexpected p')
    })

    it('does not pick one of different errors without a position', () => {
        expect(mismatchSummary({ Chat: [plain('a')], Typing: [plain('b')] }, '/chat')).toBe('Matches none of the 2 messages of /chat')
    })
})

describe('firstViolationReason', () => {
    const price = { location: 'request.body', path: '/items/2/price', keyword: 'type', message: 'invalid type' }

    it('is the path and the message of the only violation', () => {
        expect(firstViolationReason({ validationErrors: [price] })).toBe('/items/2/price: invalid type')
    })

    it('says how many other violations there are', () => {
        expect(firstViolationReason({ validationErrors: [price, error('/a')] })).toBe('/items/2/price: invalid type (+1 more)')
    })

    it('counts the others from the full number of a cut list, without thousands separator', () => {
        expect(firstViolationReason({ validationErrors: [price, error('/a')], validationErrorCount: 4998 }))
            .toBe('/items/2/price: invalid type (+4997 more)')
    })

    it.each(['request.body', undefined])('has no path in front of a violation of the whole document (%s)', location => {
        expect(firstViolationReason({ validationErrors: [{ location, path: '', message: 'required properties are missing: a' }] }))
            .toBe('required properties are missing: a')
    })

    it.each([
        ['request.query.limit', '', 'query parameter limit: invalid type'],
        ['request.query.filter', '/age', 'query parameter filter: /age: invalid type'],
        ['response.body', '/a', 'response body: /a: invalid type'],
        ['message.key', '', 'key: invalid type'],
        ['message.header.traceId', '', 'header traceId: invalid type'],
    ])('names %s', (location, path, text) => {
        expect(firstViolationReason({ validationErrors: [{ location, path, message: 'invalid type' }] })).toBe(text)
    })

    it('is the message of an error without a position, of a parameter with its name', () => {
        expect(firstViolationReason({ validationErrors: [plain('unexpected end of JSON input', 'request.body')] })).toBe('unexpected end of JSON input')
        expect(firstViolationReason({ validationErrors: [plain('parameter is required', 'request.query.limit')] }))
            .toBe('query parameter limit: parameter is required')
    })

    it('is the first violation of the first message id of a WebSocket message, without a number', () => {
        const validationErrors = { ChatMessage: [error('/text'), error('/a')], Typing: [error('/b')] }

        expect(firstViolationReason({ validationErrors, validationErrorCount: { ChatMessage: 30 } })).toBe('ChatMessage: /text: invalid /text')
    })
})

describe('validationTitle', () => {
    it('is the number of violations, the full one of a cut list', () => {
        expect(validationTitle([error('/a')], 'Error')).toBe('1 validation error')
        expect(validationTitle([error('/a')], 'Error', 21)).toBe('21 validation errors')
    })

    it('is the given title for an error without a position', () => {
        expect(validationTitle([plain('unexpected end of JSON input')], 'Validation failed')).toBe('Validation failed')
    })
})

describe('errorTabCounts', () => {
    it.each([
        [2, undefined, '2'],
        [20, 5000, '99+'],
        [20, 99, '99'],
        [20, 100, '99+'],
    ])('shows %d recorded of %s as %s', (recorded, total, text) => {
        const validationErrors = Array.from({ length: recorded }, () => error('/a'))
        expect(errorTabCounts({ validationErrors, validationErrorCount: total })).toEqual({ Errors: text })
    })

    it('has no number without validation errors', () => {
        expect(errorTabCounts({})).toBeUndefined()
        expect(errorTabCounts(undefined)).toBeUndefined()
    })
})
