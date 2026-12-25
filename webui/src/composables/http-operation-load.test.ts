import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { useOperationLoad } from './http-operation-load'

const op = (method: string) => ({ method }) as HttpOperation

function load(operations: HttpOperation[] | null, error: string | null = null, method: string | null = 'get') {
    const result = { operations: ref(operations), error: ref(error), isLoading: ref(false), refresh: () => {}, close: () => {} }
    return { result, ...useOperationLoad(result, () => method ?? undefined) }
}

describe('useOperationLoad', () => {
    it('is loading until the operations arrive', () => {
        const { state, operation, missing } = load(null)

        expect(state.value).toEqual({ status: 'loading' })
        expect(operation.value).toBeUndefined()
        expect(missing.value).toBe(false)
    })

    it('is ready with the operation of the method', () => {
        const { state, operation, missing } = load([op('post'), op('get')])

        expect(state.value).toEqual({ status: 'ready' })
        expect(operation.value?.method).toBe('get')
        expect(missing.value).toBe(false)
    })

    it('is failed with the reason when the request failed', () => {
        const { state, operation } = load(null, 'Error: Internal Server Error: boom')

        expect(state.value).toEqual({ status: 'failed', reason: 'Error: Internal Server Error: boom' })
        expect(operation.value).toBeUndefined()
    })

    it('keeps the operation of an earlier load when a reload failed', () => {
        const { state, operation, hasData, missing } = load([op('get')], 'boom')

        expect(state.value).toEqual({ status: 'failed', reason: 'boom' })
        expect(operation.value?.method).toBe('get')
        expect(hasData.value).toBe(true)
        expect(missing.value).toBe(false)
    })

    it('has no data before the first answer', () => {
        expect(load(null, 'boom').hasData.value).toBe(false)
    })

    it('is missing when the answer has no operation for the method', () => {
        const { state, operation, missing } = load([op('post')])

        expect(state.value).toEqual({ status: 'ready' })
        expect(operation.value).toBeUndefined()
        expect(missing.value).toBe(true)
    })

    it('is missing for an empty answer', () => {
        expect(load([]).missing.value).toBe(true)
    })

    it('is not missing without a method, a path without operations shows its own text', () => {
        expect(load([], null, null).missing.value).toBe(false)
    })

    it('follows the operations that arrive', () => {
        const { result, state, operation } = load(null)

        result.operations.value = [op('get')]

        expect(state.value).toEqual({ status: 'ready' })
        expect(operation.value?.method).toBe('get')
    })

    it('is ready again when a request succeeds after a failure', () => {
        const { result, state } = load([op('get')], 'boom')

        result.error.value = null

        expect(state.value).toEqual({ status: 'ready' })
    })

    it('asks again with retry', () => {
        let calls = 0
        const result = { operations: ref(null), error: ref('boom'), isLoading: ref(false), refresh: () => { calls++ }, close: () => {} }

        useOperationLoad(result, () => 'get').retry()

        expect(calls).toBe(1)
    })
})
