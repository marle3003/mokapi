import dayjs from 'dayjs'
import { ref, watch } from 'vue'
import { useConnection } from './connection'
import { usePrettyHttp } from './http'
import { transformPath } from './site-base'

// The Override card of an HTTP operation: the form, its validation, the REST calls and the script
// of "Show as script".

const lowestStatusCode = 100
const highestStatusCode = 599

// What the user can pick as status: a response of the spec. `default` and ranges (`4XX`) need a
// concrete code, a range allows only codes of its hundreds (`range` is 4 for `4XX`).
export interface StatusOption {
    key: string
    label: string
    needsCode: boolean
    range?: number
}

// The values of the form as typed: `key` is the chosen option ('' for none), `code` the code field
export interface OverrideForm {
    key: string
    code: string
    delay: string
}

export interface FormErrors {
    code?: string
    delay?: string
    // neither a status nor a delay
    form?: string
}

export interface OverrideBody {
    statusCode?: number
    delay?: number
}

export interface OverrideScriptInput extends OverrideBody {
    api: string
    method: string
    path: string
    operationId?: string
}

type ResponseKey = { statusCode: number | string }

const rangePattern = /^([1-5])XX$/i

function isDefault(key: string): boolean {
    return key.toLowerCase() === 'default'
}

function rangeOf(key: string): number | undefined {
    const match = rangePattern.exec(key)
    return match ? Number(match[1]) : undefined
}

function optionOf(statusCode: number | string): StatusOption {
    const key = String(statusCode)
    if (isDefault(key)) {
        return { key: 'default', label: 'default', needsCode: true }
    }
    const range = rangeOf(key)
    if (range !== undefined) {
        return { key: key.toUpperCase(), label: key.toUpperCase(), needsCode: true, range }
    }
    return { key, label: usePrettyHttp().formatStatusCode(key), needsCode: false }
}

// exact codes, then ranges, then default
function rank(option: StatusOption): number {
    if (option.range !== undefined) {
        return 1
    }
    return option.needsCode ? 2 : 0
}

export function statusOptions(responses: ResponseKey[] | undefined): StatusOption[] {
    return (responses ?? [])
        .map(r => optionOf(r.statusCode))
        .sort((a, b) => rank(a) - rank(b) || a.key.localeCompare(b.key))
}

export function overrideBody(form: OverrideForm): OverrideBody {
    const body: OverrideBody = {}
    if (form.key) {
        body.statusCode = Number(rangeOf(form.key) !== undefined || isDefault(form.key) ? form.code : form.key)
    }
    const delay = form.delay.trim() === '' ? 0 : Number(form.delay)
    // a delay of 0 is no delay
    if (delay !== 0) {
        body.delay = delay
    }
    return body
}

function validateCode(form: OverrideForm): string | undefined {
    const range = rangeOf(form.key)
    if (range === undefined && !isDefault(form.key)) {
        return undefined
    }
    if (form.code.trim() === '') {
        return 'Enter a status code'
    }
    const code = Number(form.code)
    if (!Number.isInteger(code)) {
        return 'The code must be a whole number'
    }
    const [min, max] = range === undefined ? [lowestStatusCode, highestStatusCode] : [range * 100, range * 100 + 99]
    return code < min || code > max ? `The code must be between ${min} and ${max}` : undefined
}

function validateDelay(delay: string): string | undefined {
    if (delay.trim() === '') {
        return undefined
    }
    const value = Number(delay)
    return Number.isInteger(value) && value >= 0 ? undefined : 'The delay must be a whole number of milliseconds, 0 or more'
}

export function validateOverrideForm(form: OverrideForm): FormErrors {
    const errors: FormErrors = {}
    const code = validateCode(form)
    const delay = validateDelay(form.delay)
    if (code) {
        errors.code = code
    }
    if (delay) {
        errors.delay = delay
    }
    if (!code && !delay && Object.keys(overrideBody(form)).length === 0) {
        errors.form = 'Choose a status or enter a delay'
    }
    return errors
}

// The response that defines the code of an active override, in the order Mokapi looks it up:
// exact, range, default.
function responseKeyOf(statusCode: number, options: StatusOption[]): StatusOption | undefined {
    return options.find(o => o.key === String(statusCode))
        ?? options.find(o => o.range === Math.floor(statusCode / 100))
        ?? options.find(o => o.key === 'default')
}

export function formFromOverride(override: Pick<HttpOverride, 'statusCode' | 'delay'> | undefined, responses: ResponseKey[] | undefined): OverrideForm {
    const form: OverrideForm = { key: '', code: '', delay: override?.delay === undefined ? '' : String(override.delay) }
    if (override?.statusCode === undefined) {
        return form
    }
    const option = responseKeyOf(override.statusCode, statusOptions(responses))
    if (option) {
        form.key = option.key
        form.code = option.needsCode ? String(override.statusCode) : ''
    }
    return form
}

export function formatSince(since: string): string {
    return dayjs(since).format('HH:mm')
}

// The Override field of a request: what the override did to it
export function describeEventOverride(override: HttpEventOverride): string {
    if (override.skipped === 'stream') {
        return 'not applied: a handler started a stream'
    }
    const parts = []
    if (override.statusCode !== undefined) {
        parts.push(String(override.statusCode))
    }
    if (override.delay !== undefined) {
        parts.push(`after ${override.delay} ms`)
    }
    return parts.join(' ')
}

// Methods that have their own function on the router of the script API
const routerMethods = ['get', 'post', 'put', 'patch', 'delete', 'head', 'options', 'trace', 'query']

export function quote(value: string): string {
    return `'${value.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}'`
}

function summary({ method, path, statusCode, delay }: OverrideScriptInput): string {
    const what = statusCode === undefined ? 'responds' : `returns ${statusCode}`
    const when = delay === undefined ? '' : ` after ${delay} ms`
    return `${method.toUpperCase()} ${path} ${what}${when}.`
}

// The statements of the handler
function handlerBody({ statusCode, delay }: OverrideScriptInput): string[] {
    const lines = []
    if (delay !== undefined) {
        lines.push(`await delay(${delay})`)
    }
    if (statusCode !== undefined) {
        lines.push(`response.rebuild(${statusCode})`)
    }
    return lines
}

const handlerIndent = ' '.repeat(12)

// Where a handler of a script is registered: an operation of an HTTP API
export interface HandlerTarget {
    method: string
    path: string
    operationId?: string
}

// The handler to register: `params` is the parameter list with parentheses, `options` the
// optional last argument of the registration (e.g. `{ priority: -100 }`), `body` the statements.
export interface HandlerSource {
    async: boolean
    params: string
    body: string[]
    options?: string
}

// The registration of the handler, indented for the chain after `app.api(...).http()`.
// Without a target the handler is a middleware for all requests of the API.
export function registerHandler(target: HandlerTarget | undefined, handler: HandlerSource): string[] {
    const header = `${handler.async ? 'async ' : ''}${handler.params} => {`
    const body = handler.body.map(line => handlerIndent + line)
    const end = `        }${handler.options ? `, ${handler.options}` : ''})`
    if (!target) {
        return [`        .use(${header}`, ...body, end]
    }
    const method = target.method.toLowerCase()
    if (target.operationId) {
        return [`        .operation(${quote(target.operationId)}, ${header}`, ...body, end]
    }
    if (routerMethods.includes(method)) {
        return [`        .${method}(${quote(target.path)}, ${header}`, ...body, end]
    }
    // a route reaches all methods of the path, so the handler checks the method itself
    return [
        `        .route(${quote(target.path)})`,
        `        .use(${header}`,
        `            if (request.method !== ${quote(target.method.toUpperCase())}) {`,
        '                return',
        '            }',
        ...body,
        end,
    ]
}

// The Mokapi script that behaves like the override ("Show as script")
export function overrideScript(input: OverrideScriptInput): string {
    const imports = input.delay === undefined ? 'app' : 'app, delay'
    return [
        `import { ${imports} } from 'mokapi'`,
        '',
        'export default function() {',
        `    // Override created in the dashboard: ${summary(input)}`,
        '    // priority -100 runs this handler after the others. Unlike the dashboard override,',
        '    // a handler that calls stopPropagation() stops it.',
        `    app.api(${quote(input.api)}).http()`,
        ...registerHandler(input, {
            async: input.delay !== undefined,
            params: '(request, response)',
            body: handlerBody(input),
            options: '{ priority: -100 }',
        }),
        '}',
        '',
    ].join('\n')
}

export function overrideFileName({ operationId, method, path }: { operationId?: string, method: string, path: string }): string {
    const name = operationId || `${method.toLowerCase()}/${path}`
    return `override-${name.replace(/[^A-Za-z0-9_.]+/g, '-').replace(/^-|-$/g, '')}.js`
}

function overrideUrl(api: string, method: string, path: string): string {
    const query = new URLSearchParams({ method: method.toLowerCase(), path })
    return transformPath(`/api/services/http/${encodeURIComponent(api)}/override?${query}`)
}

// Mokapi explains a rejected override as { message }
export async function requestFailure(res: Response): Promise<Error> {
    const isJson = res.headers.get('content-type')?.includes('application/json')
    const message = isJson ? (await res.json())?.message : undefined
    return new Error(message || `${res.status} ${res.statusText}`)
}

export async function applyOverride(api: string, method: string, path: string, body: OverrideBody): Promise<void> {
    const res = await useConnection().monitoredFetch(overrideUrl(api, method, path), {
        method: 'PUT',
        body: JSON.stringify(body),
        headers: { 'Content-Type': 'application/json' },
    })
    if (!res.ok) {
        throw await requestFailure(res)
    }
}

export async function removeOverride(api: string, method: string, path: string): Promise<void> {
    const res = await useConnection().monitoredFetch(overrideUrl(api, method, path), { method: 'DELETE' })
    if (!res.ok) {
        throw await requestFailure(res)
    }
}

// Whether the form of the override is open: open while an override is active, and opened when one
// becomes active. Nothing but the user closes it, so a live update can't take the form away
// from under them.
export function useOverrideDisclosure(active: () => boolean) {
    const open = ref(active())
    watch(active, isActive => {
        if (isActive) {
            open.value = true
        }
    })
    return { open, toggle: () => { open.value = !open.value } }
}
