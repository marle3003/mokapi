import { formatParameter } from '@/composables/action-parameter'
import { describeEventOverride } from '@/composables/http-override'
import { collapseUnchanged, diffLines, type DiffRow } from '@/composables/line-diff'
import { formatScriptName, isPlaygroundScript } from '@/composables/playground-script'
import type { RequestTab } from '@/composables/use-http-request-log'
import { validationSummary } from '@/composables/validation-errors'

// The wording of the trace of an HTTP request. Mokapi sends reason codes (providers/openapi/trace.go),
// the texts belong to the dashboard.

const titles: Record<HttpTraceStep['kind'], string> = {
    operation: 'Operation',
    request: 'Request',
    status: 'Status',
    contentType: 'Content type',
    data: 'Data',
    handler: 'Handler',
    override: 'Override',
    response: 'Response',
}

export function traceStepTitle(step: HttpTraceStep): string {
    return titles[step.kind]
}

// The name of an event handler: the file name of its script and its `name` tag. A handler without a
// name tag is named after its file URL by Mokapi, which would only repeat the file. A playground
// script is shown with its URL, it has no directory.
export function handlerName(step: HttpTraceHandlerStep): string {
    const { file, name } = step.tags ?? {}
    const fileName = file && isPlaygroundScript(file) ? formatScriptName(file) : file?.split(/[/\\]/).pop()
    return [fileName, name && name !== file ? `"${name}"` : undefined].filter(Boolean).join(' · ')
}

// What a step says after its title, in the order the parts are shown (joined with " · ").
// The failure of a step is not part of it, see traceStepError. The request step summarizes the
// `request` of the event, it has no values of its own.
export function traceStepParts(step: HttpTraceStep, request?: HttpEventRequest): string[] {
    switch (step.kind) {
        case 'operation':
            return step.operationId ? [`operationId ${step.operationId}`] : []
        case 'request':
            return step.error ? [] : ['valid', ...requestParts(request)]
        case 'status':
            return step.statusCode ? [String(step.statusCode), statusReason(step)] : []
        case 'contentType':
            return [step.contentType, contentTypeReason(step)].filter(isPresent)
        case 'data':
            return dataParts(step)
        case 'handler':
            return handlerParts(step)
        case 'override':
            return overrideParts(step)
        case 'response':
            return responseParts(step)
    }
}

// The message of a failing step, the step is always the last one of the trace. The violations of the
// request or response are listed by their own table, the step only says how many there are.
export function traceStepError(step: HttpTraceStep, { validationErrors, validationErrorCount }: ValidationDetails = {}): string | undefined {
    if (!step.error) {
        return undefined
    }
    const error = validationErrors ? validationSummary(validationErrors, validationErrorCount) : step.error
    return step.kind === 'request' ? `invalid: ${error}` : error
}

// The old and new value of a change, as it is shown after its path.
export function changeText(change: HttpTraceChange): string {
    switch (change.kind) {
        case 'added':
            return `+ ${change.new}`
        case 'set':
            return `set ${change.new}`
        case 'changed':
            return `${change.old} → ${change.new}`
        case 'removed':
            return 'removed'
        case 'replaced':
            return 'replaced'
    }
}

export function moreChangesText(count: number): string {
    return `… and ${count} more`
}

// The steps that change the response and list what they changed
type ChangingStep = HttpTraceHandlerStep | HttpTraceOverrideStep

const isBodyChange = (change: HttpTraceChange) => change.path === 'body'
const isDataChange = (change: HttpTraceChange) => change.path === 'data' || /^data[.[]/.test(change.path)

// The changes of a handler or override that a narrow view shows one by one: status code and headers. The
// changes of body and data are summarized, see bodyChangesText.
export function listedChanges(step: ChangingStep): HttpTraceChange[] {
    return (step.changes ?? []).filter(c => !isBodyChange(c) && !isDataChange(c))
}

// The changes that are not listed (moreChanges) are data changes when the last listed change is
// one, because the changes are listed in the order status code, headers, body, data.
function moreChangesAreData(step: ChangingStep): boolean {
    const last = step.changes?.[step.changes.length - 1]
    return !!last && isDataChange(last)
}

// One line for all changes of body and data of a handler, without their values: `body changed`,
// `data: 7 changes` or `data replaced`. Undefined if the handler changed neither.
export function bodyChangesText(step: ChangingStep): string | undefined {
    const changes = step.changes ?? []
    const parts: string[] = []

    const body = changes.find(isBodyChange)
    if (body) {
        parts.push(body.kind === 'set' ? 'body set' : 'body changed')
    }

    const data = changes.filter(isDataChange)
    if (data.length > 0) {
        const count = data.length + (moreChangesAreData(step) ? step.moreChanges ?? 0 : 0)
        parts.push(data[0].kind === 'replaced' ? 'data replaced' : `data: ${count} ${count === 1 ? 'change' : 'changes'}`)
    }
    return parts.length > 0 ? parts.join(', ') : undefined
}

// The changes that neither listedChanges nor bodyChangesText account for.
export function unlistedChanges(step: ChangingStep): number {
    return moreChangesAreData(step) ? 0 : step.moreChanges ?? 0
}

// What a response diff compares of a response: the fields a handler can change. The schema and
// the context of the response are not part of it.
interface HandlerResponse { statusCode: number, headers?: object | null, body?: string, data?: unknown }

const responseView = (value: unknown) => {
    const response = value as HandlerResponse
    return {
        statusCode: response.statusCode,
        headers: response.headers ?? undefined,
        body: response.body || undefined,
        data: response.data ?? undefined,
    }
}

function responseText(raw: string): string | undefined {
    try {
        return formatParameter(raw, responseView)
    } catch {
        return undefined
    }
}

// The response before and after each handler and the override that changed it, as diff rows, by
// step index. The response before the first handler is stored in its step, the response after a
// handler is the second parameter of its action. A handler without action (`track: false`) has no
// response to show, so the diff of the next handler with an action includes its changes. The
// override step stores both responses itself. A step without diff has no entry.
export function responseDiffs(trace: HttpTraceStep[], actions: Action[]): Map<number, DiffRow[]> {
    const diffs = new Map<number, DiffRow[]>()
    let before: string | undefined
    trace.forEach((step, index) => {
        if (step.kind === 'override') {
            const diff = overrideDiff(step)
            if (diff) {
                diffs.set(index, diff)
            }
            return
        }
        if (step.kind !== 'handler') {
            return
        }
        if (step.before && before === undefined) {
            before = responseText(step.before)
        }
        const raw = handlerAction(step, actions)?.parameters?.[1]
        const after = raw === undefined ? undefined : responseText(raw)
        if (after === undefined) {
            return
        }
        if (before !== undefined && (step.changes?.length || step.moreChanges)) {
            diffs.set(index, collapseUnchanged(diffLines(before.split('\n'), after.split('\n'))))
        }
        before = after
    })
    return diffs
}

function overrideDiff(step: HttpTraceOverrideStep): DiffRow[] | undefined {
    const before = step.before === undefined ? undefined : responseText(step.before)
    const after = step.after === undefined ? undefined : responseText(step.after)
    if (before === undefined || after === undefined || !(step.changes?.length || step.moreChanges)) {
        return undefined
    }
    return collapseUnchanged(diffLines(before.split('\n'), after.split('\n')))
}

// The action of a handler step, missing for a handler without action (`track: false`) and for
// other steps.
export function handlerAction(step: HttpTraceStep, actions: Action[]): Action | undefined {
    return step.kind === 'handler' && step.action !== undefined ? actions[step.action] : undefined
}

export type TraceStepRow = { kind: 'step', index: number, step: HttpTraceStep }
export type TraceRow = TraceStepRow | { kind: 'unchangedHandlers', steps: TraceStepRow[] }

// A handler that did nothing at all. Logs and errors of a script are only in its action.
function isUnchangedHandler(step: HttpTraceStep, actions: Action[]): boolean {
    if (step.kind !== 'handler' || !changedNothing(step) || step.stoppedPropagation || step.error) {
        return false
    }
    const action = handlerAction(step, actions)
    return !action?.logs?.length && !action?.error
}

// The rows of a trace: a run of two or more handlers without changes is one row, every other step
// is a row of its own. The index of a step is its position in the trace.
export function traceRows(trace: HttpTraceStep[], actions: Action[]): TraceRow[] {
    const rows: TraceRow[] = []
    let run: TraceStepRow[] = []
    const endRun = () => {
        if (run.length === 1) {
            rows.push(run[0])
        } else if (run.length > 1) {
            rows.push({ kind: 'unchangedHandlers', steps: run })
        }
        run = []
    }
    trace.forEach((step, index) => {
        const row: TraceStepRow = { kind: 'step', index, step }
        if (isUnchangedHandler(step, actions)) {
            run.push(row)
        } else {
            endRun()
            rows.push(row)
        }
    })
    endRun()
    return rows
}

// The step number as shown (the position in the trace + 1), a group shows its range: "6-14".
export function traceRowNumber(row: TraceRow): string {
    if (row.kind === 'step') {
        return String(row.index + 1)
    }
    return `${row.steps[0].index + 1}-${row.steps[row.steps.length - 1].index + 1}`
}

export function unchangedHandlersText(count: number): string {
    return `${count} without changes`
}

function isPresent(value: string | undefined): value is string {
    return !!value
}

const maxValueLength = 30

// Path and query values, only the number of headers and cookies (a browser sends many, they can be
// long or secret), and whether there is a body, not the body itself.
function requestParts(request?: HttpEventRequest): string[] {
    if (!request) {
        return []
    }
    const named = (type: string) => (request.parameters ?? []).filter(p => p.type === type)
    const values = (type: string) => named(type).map(p => `${p.name}=${cut(p.raw)}`).join(', ') || '-'
    const count = (type: string, noun: string) => {
        const n = named(type).length
        return n > 0 ? `${n} ${noun}${n > 1 ? 's' : ''}` : undefined
    }
    return [
        `path ${values('path')}`,
        `query ${values('query')}`,
        count('header', 'header'),
        count('cookie', 'cookie'),
        request.body ? `body ${request.contentType || 'yes'}` : 'body -',
    ].filter(isPresent)
}

function cut(value: string): string {
    return value.length > maxValueLength ? `${value.slice(0, maxValueLength)}…` : value
}

function statusReason(step: HttpTraceStatusStep): string {
    return step.reason === 'default' ? 'no 2xx response in the spec, using default' : 'first 2xx response in the spec'
}

function contentTypeReason(step: HttpTraceContentTypeStep): string {
    switch (step.reason) {
        case 'noAccept':
            return 'no Accept header'
        case 'wildcard':
            return `Accept "${step.accept}", random type for "${step.matched}"`
        case 'accept':
            return `Accept "${step.accept}", matched "${step.matched}"`
    }
}

function dataParts(step: HttpTraceDataStep): string[] {
    const parts: string[] = []
    switch (step.source) {
        case 'examples':
            parts.push(step.example ? `example "${step.example}" (random, 1 of ${step.examples})` : 'example')
            break
        case 'example':
            parts.push('example')
            break
        case 'schema':
            parts.push('generated from schema')
            break
        case 'none':
            parts.push('no content defined')
            break
    }
    if (step.items) {
        parts.push(`${step.items} ${step.items === 1 ? 'item' : 'items'}`)
    }
    return parts
}

function changedNothing(step: HttpTraceHandlerStep): boolean {
    return !step.changes?.length && !step.moreChanges && !step.startedStream
}

function handlerParts(step: HttpTraceHandlerStep): string[] {
    const parts = [handlerName(step), `${step.duration ?? 0} ms`]
    if (step.startedStream) {
        parts.push('started a stream')
    }
    if (step.stoppedPropagation) {
        parts.push('stopped propagation')
    }
    if (changedNothing(step)) {
        parts.push('no changes')
    }
    return parts.filter(Boolean)
}

// Without `no changes` for a failed override: the failure is its outcome. Not applied is its own
// outcome too.
function overrideParts(step: HttpTraceOverrideStep): string[] {
    const parts = step.elapsed === undefined
        ? [describeEventOverride(step)]
        : [step.statusCode === undefined ? undefined : String(step.statusCode), `request ended after ${step.elapsed} of ${step.delay ?? 0} ms`]
    if (!step.skipped && !step.error && !step.changes?.length && !step.moreChanges) {
        parts.push('no changes')
    }
    return parts.filter(isPresent)
}

const contentTypeSources = { header: 'content type from Content-Type header', negotiated: 'content type negotiated' }
const bodySources = { data: 'body from data', body: 'body set by script', stream: 'body is a stream', none: 'no body' }

function responseParts(step: HttpTraceResponseStep): string[] {
    return [
        step.response ? `spec response "${step.response}"` : undefined,
        step.contentTypeSource ? contentTypeSources[step.contentTypeSource] : undefined,
        step.bodySource ? bodySources[step.bodySource] : undefined,
    ].filter(isPresent)
}

// The sentence of the detail panel on how the response of a request came about, for a request
// that did not fail. Nothing without a trace, like for a webhook call.
export function responseSentence(data: HttpEventData): string | undefined {
    const trace = data.trace
    if (!trace || trace.some(step => step.error)) {
        return undefined
    }
    const override = trace.find(step => step.kind === 'override')
    if (override?.elapsed !== undefined) {
        return `The request ended after ${override.elapsed} of ${override.delay ?? 0} ms, during the delay of the live override.`
    }
    if (override && !override.skipped && override.statusCode !== undefined) {
        const delay = override.delay ? ` and a delay of ${override.delay} ms come` : ' comes'
        return `Status ${override.statusCode}${delay} from the live override of this operation.`
    }
    const sentences = [originSentence(data, trace)]
    if (override?.skipped) {
        sentences.push('The live override of this operation was not applied to the stream.')
    } else if (override?.delay) {
        sentences.push(`A delay of ${override.delay} ms comes from the live override of this operation.`)
    }
    return sentences.filter(isPresent).join(' ') || undefined
}

// Where the response comes from, the most telling source first
function originSentence(data: HttpEventData, trace: HttpTraceStep[]): string | undefined {
    const handlers = trace.filter(step => step.kind === 'handler')
    const changing = (path: string) => handlers.filter(h => h.changes?.some(c => c.path === path))

    const streaming = handlers.find(h => h.startedStream)
    if (streaming) {
        return startOfSentence(`${scriptNames([streaming])} started a stream ${streamOutcome(data)}.`)
    }
    const statusSetter = changing('statusCode').pop()
    if (statusSetter) {
        return startOfSentence(`${scriptNames([statusSetter])} set the status ${data.response?.statusCode}.`)
    }
    const response = trace.find(step => step.kind === 'response')
    if (response?.bodySource === 'body') {
        return startOfSentence(`${scriptNames(changing('body'))} set the body.`)
    }
    const source = trace.find(step => step.kind === 'data')
    if (!source) {
        return undefined
    }
    if (source.source === 'none') {
        return 'The specification defines no content for this response.'
    }
    const changed = handlers.filter(h => !changedNothing(h))
    return dataOrigin(source)
        + (response?.bodySource === 'stream' ? ', sent as a stream' : '')
        + (changed.length ? `, then changed by ${scriptNames(changed)}` : '')
        + '.'
}

function dataOrigin(step: HttpTraceDataStep): string {
    if (step.source === 'schema') {
        return 'Data generated from the schema'
    }
    return `Data from the example ${step.example ? `"${step.example}" ` : ''}of the specification`
}

function streamOutcome(data: HttpEventData): string {
    if (data.open) {
        return 'that is still open'
    }
    const count = data.response?.eventCount ?? 0
    return `and sent ${count} ${count === 1 ? 'event' : 'events'}`
}

// `a.js`, `a.js and b.js` or `a.js, b.js and c.js`, each script once
function scriptNames(steps: HttpTraceHandlerStep[]): string {
    const names = [...new Set(steps.map(handlerName).filter(Boolean))]
    const last = names.pop()
    if (!last) {
        return 'a script'
    }
    return names.length ? `${names.join(', ')} and ${last}` : last
}

// file names keep their case
function startOfSentence(text: string): string {
    return text.replace(/^a script/, 'A script')
}

// The tab a request opens on: Errors for validation errors. Otherwise Request if Mokapi rejected the
// request itself and there is a body to look at. A request without a matching endpoint is not explained
// by its body.
export function initialRequestTab(data: HttpEventData): RequestTab {
    if (data.validationErrors) {
        return 'Errors'
    }
    const rejected = data.trace?.some(step => step.kind === 'request' && step.error)
    return rejected && data.request.body ? 'Request' : 'Response'
}
