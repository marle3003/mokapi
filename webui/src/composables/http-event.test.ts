import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref, type Ref } from 'vue'
import { mount } from '@vue/test-utils'

const event = ref<unknown>(null)
const isLoading = ref(true)
const error = ref<string | null>(null)
const notFound = ref(false)
const refreshEvent = vi.fn()
const operations = ref<unknown[] | null>(null)
const closeEvent = vi.fn()
const closeOperations = vi.fn()
const getEvent = vi.fn()
const getHttpOperations = vi.fn()
const getHttpWebhooks = vi.fn()

vi.mock('@/composables/dashboard', () => ({
    useDashboard: () => ({ dashboard: ref({ getEvent, getHttpOperations, getHttpWebhooks }) }),
}))

import { useHttpEvent } from './http-event'

const recorded = {
    id: 'e1',
    traits: { name: 'Books API', path: '/books', method: 'GET' },
    data: { response: { headers: { 'Content-Type': 'application/json' } } },
}

function mountUseHttpEvent(id: Ref<string>) {
    let result!: ReturnType<typeof useHttpEvent>
    const wrapper = mount(defineComponent({
        setup() {
            result = useHttpEvent(() => id.value)
            return () => null
        },
    }))
    return { result, wrapper }
}

describe('useHttpEvent', () => {
    beforeEach(() => {
        event.value = null
        isLoading.value = true
        error.value = null
        notFound.value = false
        operations.value = null
        vi.clearAllMocks()
        getEvent.mockImplementation(() => ({ event, isLoading, error, notFound, refresh: refreshEvent, close: closeEvent }))
        getHttpOperations.mockImplementation(() => ({ operations, close: closeOperations }))
        getHttpWebhooks.mockImplementation(() => ({ operations, close: closeOperations }))
    })

    it('loads the request by id and is loading until it arrives', () => {
        const { result } = mountUseHttpEvent(ref('e1'))

        expect(getEvent).toHaveBeenCalledWith('e1')
        expect(result.state.value).toEqual({ status: 'loading' })
        expect(result.event.value).toBeNull()
        expect(result.eventData.value).toBeUndefined()
    })

    it('exposes the data and the content type of the response', async () => {
        const { result } = mountUseHttpEvent(ref('e1'))

        event.value = recorded
        isLoading.value = false
        await nextTick()

        expect(result.eventData.value).toEqual(recorded.data)
        expect(result.responseContentType.value).toBe('application/json')
        expect(result.state.value).toEqual({ status: 'ready' })
    })

    it('has an empty content type without a request or without the header', async () => {
        const { result } = mountUseHttpEvent(ref('e1'))
        expect(result.responseContentType.value).toBe('')

        event.value = { ...recorded, data: { response: {} } }
        await nextTick()

        expect(result.responseContentType.value).toBe('')
    })

    it('looks up the operation that handled the request, with a lowercase method', async () => {
        const { result } = mountUseHttpEvent(ref('e1'))
        expect(getHttpOperations).not.toHaveBeenCalled()

        event.value = recorded
        await nextTick()
        operations.value = [{ operationId: 'listBooks' }]

        expect(getHttpOperations).toHaveBeenCalledWith('Books API', '/books', 'get')
        expect(result.operation.value).toEqual({ operationId: 'listBooks' })
    })

    it('looks up the webhook operation of a webhook call instead of a path operation', async () => {
        const { result } = mountUseHttpEvent(ref('e1'))

        event.value = { id: 'e1', traits: { name: 'Books API', webhook: 'newBook', method: 'POST' }, data: {} }
        await nextTick()
        operations.value = [{ operationId: 'newBook' }]

        expect(getHttpWebhooks).toHaveBeenCalledWith('Books API', 'newBook', 'post')
        expect(getHttpOperations).not.toHaveBeenCalled()
        expect(result.operation.value).toEqual({ operationId: 'newBook' })
    })

    it('has no response content type for a webhook call without response', async () => {
        const { result } = mountUseHttpEvent(ref('e1'))

        event.value = { id: 'e1', traits: { name: 'Books API', webhook: 'newBook', method: 'POST' }, data: { error: 'connection refused' } }
        await nextTick()

        expect(result.responseContentType.value).toBe('')
    })

    it('has no operation for a request that is not known', () => {
        const { result } = mountUseHttpEvent(ref('e1'))

        expect(result.operation.value).toBeUndefined()
    })

    it('loads again when the id changes and closes the previous request', async () => {
        const id = ref('e1')
        mountUseHttpEvent(id)

        id.value = 'e2'
        await nextTick()

        expect(getEvent).toHaveBeenLastCalledWith('e2')
        expect(closeEvent).toHaveBeenCalledOnce()
    })

    it('closes the request and its operation when the view is removed', async () => {
        const { wrapper } = mountUseHttpEvent(ref('e1'))
        event.value = recorded
        await nextTick()

        wrapper.unmount()

        expect(closeEvent).toHaveBeenCalledOnce()
        expect(closeOperations).toHaveBeenCalledOnce()
    })

    describe('load state', () => {
        it('is not found once Mokapi says there is no such request', async () => {
            const { result } = mountUseHttpEvent(ref('e1'))

            notFound.value = true
            isLoading.value = false
            await nextTick()

            expect(result.state.value).toEqual({ status: 'notFound' })
        })

        it('is failed with the reason when the request failed, and not found stays out of it', async () => {
            const { result } = mountUseHttpEvent(ref('e1'))

            error.value = 'Internal Server Error: boom'
            isLoading.value = false
            await nextTick()

            expect(result.state.value).toEqual({ status: 'failed', reason: 'Internal Server Error: boom' })
        })

        it('stays failed while Try again loads, so the view does not flicker to not found', async () => {
            const { result } = mountUseHttpEvent(ref('e1'))
            error.value = 'Internal Server Error: boom'
            isLoading.value = false
            await nextTick()

            result.retry()
            isLoading.value = true
            await nextTick()

            expect(refreshEvent).toHaveBeenCalledOnce()
            expect(result.state.value.status).toBe('failed')
        })

        it('keeps the request that is shown when a reload failed, beside the failure', async () => {
            const { result } = mountUseHttpEvent(ref('e1'))
            event.value = recorded
            isLoading.value = false
            await nextTick()

            error.value = 'Internal Server Error: boom'
            await nextTick()

            expect(result.state.value).toEqual({ status: 'failed', reason: 'Internal Server Error: boom' })
            expect(result.event.value).toEqual(recorded)
        })

        it('never shows the request of the previous id for another one', async () => {
            const id = ref('e1')
            const { result } = mountUseHttpEvent(id)
            event.value = recorded
            isLoading.value = false
            await nextTick()
            getEvent.mockImplementationOnce(() => ({
                event: ref(null), isLoading: ref(false), error: ref('Internal Server Error: boom'), notFound: ref(false),
                refresh: refreshEvent, close: closeEvent,
            }))

            id.value = 'e2'
            await nextTick()

            expect(result.event.value).toBeNull()
            expect(result.eventData.value).toBeUndefined()
            expect(result.state.value.status).toBe('failed')
        })
    })
})
