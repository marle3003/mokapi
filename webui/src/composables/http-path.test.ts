import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { operationBadgeClass, operationTitle, orderedMethods, resolveEndpoint, useSelectedMethod } from './http-path'

function path(p: string, ...methods: string[]): HttpPath {
    return { path: p, summary: '', description: '', status: 'valid', operations: methods.map(method => ({ method }) as HttpOperationInfo) }
}

describe('orderedMethods', () => {
    it('lists the methods like the table of the service', () => {
        const operations = ['trace', 'options', 'head', 'delete', 'patch', 'put', 'post', 'get'].map(method => ({ method }))

        expect(orderedMethods(operations)).toEqual(['get', 'post', 'put', 'patch', 'delete', 'head', 'options', 'trace'])
    })

    it('puts other methods last, in the order of the specification', () => {
        expect(orderedMethods([{ method: 'query' }, { method: 'copy' }, { method: 'get' }])).toEqual(['get', 'query', 'copy'])
    })

    it('has no methods for a path without operations', () => {
        expect(orderedMethods(undefined)).toEqual([])
        expect(orderedMethods([])).toEqual([])
    })
})

describe('resolveEndpoint', () => {
    const paths = [path('/pet', 'get', 'post'), path('/pet/{petId}', 'get')]

    it('finds a path without a method', () => {
        expect(resolveEndpoint(paths, ['pet'])).toEqual({ path: paths[0] })
    })

    it('finds a method of a path', () => {
        expect(resolveEndpoint(paths, ['pet', 'post'])).toEqual({ path: paths[0], method: 'post' })
        expect(resolveEndpoint(paths, ['pet', '{petId}', 'get'])).toEqual({ path: paths[1], method: 'get' })
    })

    it('reads a last segment that is a method name as a path when the specification has that path', () => {
        const withPostPath = [path('/pet/post', 'get'), path('/pet', 'post')]

        expect(resolveEndpoint(withPostPath, ['pet', 'post'])).toEqual({ path: withPostPath[0] })
    })

    it('names a method that the path does not have', () => {
        expect(resolveEndpoint(paths, ['pet', 'delete'])).toEqual({ notFound: "Endpoint 'DELETE /pet'" })
    })

    it('names a path that does not exist', () => {
        expect(resolveEndpoint(paths, ['store', 'order'])).toEqual({ notFound: "Path 'store/order'" })
    })

    it('shows nothing without a path in the URL or without paths', () => {
        expect(resolveEndpoint(paths, [])).toBeUndefined()
        expect(resolveEndpoint(undefined, ['pet'])).toEqual({ notFound: "Path 'pet'" })
    })
})

describe('useSelectedMethod', () => {
    it('is the method of the URL', () => {
        const { selected } = useSelectedMethod(() => path('/pet', 'get', 'post').operations, () => 'post')

        expect(selected.value).toBe('post')
    })

    it('is the first method in the order of the buttons without a method in the URL', () => {
        const { selected, methods } = useSelectedMethod(() => path('/pet', 'delete', 'post', 'get').operations, () => undefined)

        expect(methods.value).toEqual(['get', 'post', 'delete'])
        expect(selected.value).toBe('get')
    })

    it('is nothing for a method that the path does not have', () => {
        const { selected } = useSelectedMethod(() => path('/pet', 'get').operations, () => 'post')

        expect(selected.value).toBeUndefined()
    })

    it('is nothing for a path without operations', () => {
        const { selected, methods } = useSelectedMethod(() => undefined, () => undefined)

        expect(methods.value).toEqual([])
        expect(selected.value).toBeUndefined()
    })

    it('keeps the first method of the opening when a reload of the specification adds an earlier one', async () => {
        const operations = ref<HttpOperationInfo[] | undefined>(path('/pet', 'post').operations)
        const { selected } = useSelectedMethod(() => operations.value, () => undefined)
        expect(selected.value).toBe('post')

        operations.value = path('/pet', 'post', 'get').operations
        await nextTick()

        expect(selected.value).toBe('post')
    })

    it('falls back to the first method when the one shown is removed', async () => {
        const operations = ref<HttpOperationInfo[] | undefined>(path('/pet', 'get', 'post').operations)
        const { selected } = useSelectedMethod(() => operations.value, () => undefined)
        expect(selected.value).toBe('get')

        operations.value = path('/pet', 'put').operations
        await nextTick()

        expect(selected.value).toBe('put')
    })

    it('shows the remembered method again after a method of the URL was shown (browser back)', async () => {
        const requested = ref<string | undefined>(undefined)
        const { selected } = useSelectedMethod(() => path('/pet', 'get', 'post').operations, () => requested.value)
        expect(selected.value).toBe('get')

        requested.value = 'post'
        await nextTick()
        expect(selected.value).toBe('post')

        requested.value = undefined
        await nextTick()
        expect(selected.value).toBe('get')
    })

    it('starts with the first method of another path, also if the path before was left on a method that this one has too', async () => {
        const current = ref(path('/user', 'post'))
        const { selected } = useSelectedMethod(() => current.value.operations, () => undefined, () => current.value.path)
        expect(selected.value).toBe('post')

        current.value = path('/store', 'post', 'get')
        await nextTick()

        expect(selected.value).toBe('get')
    })

    it('starts with the first method when the view opens on a method of the URL and then goes back to the path', async () => {
        const requested = ref<string | undefined>('post')
        const { selected } = useSelectedMethod(() => path('/pet', 'get', 'post').operations, () => requested.value)
        expect(selected.value).toBe('post')

        requested.value = undefined
        await nextTick()

        expect(selected.value).toBe('get')
    })
})

describe('operationBadgeClass', () => {
    it('is the method for a valid operation, so the badge has its color', () => {
        expect(operationBadgeClass({ method: 'post', status: 'valid' })).toBe('post')
    })

    it('is the method for an operation that has no status, like the one of a webhook', () => {
        expect(operationBadgeClass({ method: 'put' })).toBe('put')
    })

    it('is an outline in the error color for an invalid operation', () => {
        expect(operationBadgeClass({ method: 'post', status: 'invalid' })).toBe('border border-danger text-danger bg-transparent')
    })
})

describe('operationTitle', () => {
    it('lists the errors of the operation', () => {
        expect(operationTitle({ summary: 'Add', errors: [{ message: 'no schema' }, { message: 'no response' }] })).toBe('no schema no response')
    })

    it('is the summary without errors', () => {
        expect(operationTitle({ summary: 'Add a pet', errors: [] })).toBe('Add a pet')
        expect(operationTitle({ summary: 'Add a pet' })).toBe('Add a pet')
    })

    it('is empty without errors and summary', () => {
        expect(operationTitle({ summary: '' })).toBe('')
        expect(operationTitle({})).toBe('')
    })
})
