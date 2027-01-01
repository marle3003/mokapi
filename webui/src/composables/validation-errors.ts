// How the dashboard shows the violations of a schema validation (`validationErrors` of an event, the answer of
// the Validate dialog), for every protocol.

type ValidationRow =
    // `path` is missing for a whole value and for an error without a position, `note` says which
    | { kind: 'error', depth: number, path?: string, note?: 'whole document' | 'whole value' | 'none', keyword?: string, message: string }
    // nested reasons that the event doesn't keep
    | { kind: 'missing', depth: number, count: number }

// The violations of one checked part, e.g. of the request body or of a query parameter
interface ValidationGroup {
    // missing if the errors have no location
    heading?: string
    count: number
    rows: ValidationRow[]
}

// The data of an event with its violations, if any: a list, for a WebSocket message a list per message id
export type EventValidation = ValidationDetails | WebsocketValidationDetails

export function errorCountText(count: number): string {
    return `${count} validation ${count === 1 ? 'error' : 'errors'}`
}

// `request.query.limit` is the "query parameter limit", `message.header.id` the "header id"
function locationName(location: string): string {
    const [source, part, ...rest] = location.split('.')
    const name = rest.join('.')
    if (source === 'message') {
        return [part, name].filter(Boolean).join(' ')
    }
    if (part === 'body') {
        return `${source} body`
    }
    return [part, 'parameter', name].filter(Boolean).join(' ')
}

const capitalized = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)

// The root of a body is the whole document, the root of a parameter, key or header is its value
function position(path: string | undefined, location: string | undefined): Pick<Extract<ValidationRow, { kind: 'error' }>, 'path' | 'note'> {
    if (path === undefined) {
        return { note: 'none' }
    }
    if (path !== '') {
        return { path }
    }
    return !location || location.endsWith('.body') ? { path: '/', note: 'whole document' } : { note: 'whole value' }
}

// A violation and its nested reasons, which have no location of their own
function rowsOf(error: ValidationError, location: string | undefined, depth = 0): ValidationRow[] {
    const nested = error.errors ?? []
    const rows: ValidationRow[] = [
        { kind: 'error', depth, ...position(error.path, location), keyword: error.keyword, message: error.message },
        ...nested.flatMap(reason => rowsOf(reason, location, depth + 1)),
    ]
    if (error.errorCount) {
        rows.push({ kind: 'missing', depth: depth + 1, count: error.errorCount - nested.length })
    }
    return rows
}

// How many violations of a cut list are missing. `total` is set only if the list was cut.
export function notRecordedCount(errors: ValidationError[], total?: number): number {
    return total ? total - errors.length : 0
}

export function validationGroups(errors: ValidationError[], total?: number): ValidationGroup[] {
    const locations = new Map<string | undefined, ValidationError[]>()
    for (const error of errors) {
        locations.set(error.location, [...locations.get(error.location) ?? [], error])
    }
    return [...locations].map(([location, group]) => ({
        heading: location ? capitalized(locationName(location)) : undefined,
        // the full number of a cut list can't be split up between several locations
        count: locations.size === 1 && total ? total : group.length,
        rows: group.flatMap(error => rowsOf(error, location)),
    }))
}

// The message of a single error that has no position in the data, e.g. malformed JSON: it says more than a number
export function unplacedMessage(errors: ValidationError[]): string | undefined {
    return errors.length === 1 && errors[0].path === undefined ? errors[0].message : undefined
}

// What is wrong, in a few words: the number of violations
export function validationSummary(errors: ValidationError[], total?: number): string {
    return unplacedMessage(errors) ?? errorCountText(total ?? errors.length)
}

export function validationTitle(errors: ValidationError[], unplacedTitle: string, total?: number): string {
    return unplacedMessage(errors) === undefined ? validationSummary(errors, total) : unplacedTitle
}

// Where all errors are, only for a request or response: a message is named by the box already
function inOneLocation(errors: ValidationError[]): string {
    const [location, ...others] = new Set(errors.map(error => error.location))
    return others.length === 0 && location && !location.startsWith('message.') ? ` in the ${locationName(location)}` : ''
}

// A WebSocket message is checked against every message of its channel, and is invalid if it matches none
export function mismatchSummary(errors: Record<string, ValidationError[]>, channel: string): string {
    const messages = Object.values(errors).map(unplacedMessage)
    // e.g. malformed JSON, which no message can read
    if (messages[0] !== undefined && messages.every(message => message === messages[0])) {
        return messages[0]
    }
    return messages.length === 1
        ? `Does not match the message of ${channel}`
        : `Matches none of the ${messages.length} messages of ${channel}`
}

// A violation in one line. The path is left out for the whole of the data, and a request body needs no name.
function violationText({ location, path, message }: ValidationError): string {
    const name = location && location !== 'request.body' ? locationName(location) : undefined
    return [name, path, message].filter(Boolean).join(': ')
}

// The reason of a row: the first violation and how many more there are, because the text of the error is cut
// off before its useful part. A WebSocket message has a list per message id and gets no number.
export function firstViolationReason(data: EventValidation): string {
    const { validationErrors } = data
    if (!Array.isArray(validationErrors)) {
        const [messageId, [first]] = Object.entries(validationErrors!)[0]
        return `${messageId}: ${violationText(first)}`
    }
    const others = ((data as ValidationDetails).validationErrorCount ?? validationErrors.length) - 1
    return violationText(validationErrors[0]) + (others > 0 ? ` (+${others} more)` : '')
}

// The failure as its box shows it: the violations have their own table, the box only says how many there are
export function summarizedFailure(event: ServiceEvent): EventFailure | undefined {
    const { failure } = event
    const data = event.data as EventValidation
    const { validationErrors } = data
    if (!failure || !validationErrors) {
        return failure
    }
    if (!Array.isArray(validationErrors)) {
        return { ...failure, reason: mismatchSummary(validationErrors, event.traits.channel) }
    }
    const { validationErrorCount } = data as ValidationDetails
    const where = unplacedMessage(validationErrors) === undefined ? inOneLocation(validationErrors) : ''
    return { ...failure, reason: validationSummary(validationErrors, validationErrorCount) + where }
}

// The number that `LogTabs` shows in the tab of the errors
export function errorTabCounts({ validationErrors, validationErrorCount }: ValidationDetails = {}): { Errors: string } | undefined {
    if (!validationErrors) {
        return undefined
    }
    const count = validationErrorCount ?? validationErrors.length
    return { Errors: count > 99 ? '99+' : String(count) }
}
