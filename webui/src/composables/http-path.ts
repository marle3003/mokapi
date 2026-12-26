import { computed, ref, watch } from 'vue'
import { operationOrderValue } from '@/composables/http'

// The methods of a path in the order of its buttons and of the table of the service: reading
// methods first, other methods last in the order of the specification.
export function orderedMethods(operations: { method: string }[] | undefined): string[] {
    return [...operations ?? []]
        .sort((o1, o2) => operationOrderValue(o1) - operationOrderValue(o2))
        .map(o => o.method)
}

export type EndpointResolution =
    | { path: HttpPath, method?: string }
    | { notFound: string }

// What the segments of the URL below `paths/` point to: a path, or a method of a path. A path wins
// when the specification has one that ends in a method name (`/pet/post`). `notFound` names what is missing.
export function resolveEndpoint(paths: HttpPath[] | undefined, segments: string[]): EndpointResolution | undefined {
    if (segments.length === 0) {
        return undefined
    }

    const endpoint = segments.join('/')
    const whole = paths?.find(p => p.path.substring(1) === endpoint)
    if (whole) {
        return { path: whole }
    }

    const method = segments[segments.length - 1]!
    const parent = segments.slice(0, -1).join('/')
    const path = paths?.find(p => p.path.substring(1) === parent)
    if (!path) {
        return { notFound: `Path '${endpoint}'` }
    }
    if (!path.operations?.some(o => o.method === method)) {
        return { notFound: `Endpoint '${method.toUpperCase()} ${path.path}'` }
    }
    return { path, method }
}

// The method a path view shows: the one of the URL, else the first one. The first one is
// remembered, so that a reload of the specification that adds an earlier method doesn't switch the
// user away from what they look at (and back in the browser returns to it). It is replaced only
// when its method is gone. A method of the URL that the path doesn't have selects nothing. A view that stays
// for another path says which one it shows (`path`), the first method is not kept for it.
export function useSelectedMethod(operations: () => { method: string }[] | undefined, requested: () => string | undefined, path?: () => string | undefined) {
    const methods = computed(() => orderedMethods(operations()))

    const first = ref<string>()
    watch(() => path?.(), () => { first.value = undefined }, { flush: 'sync' })
    watch(methods, current => {
        if (!first.value || !current.includes(first.value)) {
            first.value = current[0]
        }
    }, { immediate: true })

    const selected = computed(() => {
        const wanted = requested()
        if (wanted === undefined) {
            return first.value
        }
        return methods.value.includes(wanted) ? wanted : undefined
    })
    return { methods, selected }
}

// What a button of a method shows. A path has all of it, a webhook only its method, summary and deprecated mark.
export interface MethodOperation {
    method: string
    summary?: string
    deprecated: boolean
    status?: string
    errors?: { message: string }[]
    override?: unknown
    metrics?: { requests_errors_total: number }
}

// The class of the badge of a method: its color, or the error outline for an invalid operation. A webhook
// operation has no status, the specification has no errors for it to show.
export function operationBadgeClass(operation: { method: string, status?: string }): string {
    return operation.status === undefined || operation.status === 'valid' ? operation.method : 'border border-danger text-danger bg-transparent'
}

// What the badge of a method tells on hover: why it is invalid, otherwise its summary.
export function operationTitle(operation: { summary?: string, errors?: { message: string }[] }): string {
    if (operation.errors && operation.errors.length > 0) {
        return operation.errors.map(x => x.message).join(' ')
    }
    return operation.summary ?? ''
}

// The errors of the specification of a path: its own and those of every method.
export function pathErrors(path: HttpPath): Error[] {
    const errors: Error[] = []
    if (path.status !== 'valid' && path.errors) {
        errors.push(...path.errors)
    }
    for (const op of path.operations ?? []) {
        if (op.status !== 'valid' && op.errors) {
            errors.push(...op.errors)
        }
    }
    return errors
}

// The errors of the specification of a service, shown in its overview: those of its paths and their methods.
export function serviceErrors(paths: HttpPath[] | undefined): Error[] {
    return (paths ?? []).flatMap(pathErrors)
}
