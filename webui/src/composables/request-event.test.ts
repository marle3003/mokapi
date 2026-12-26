import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref, type Ref } from 'vue'
import { mount } from '@vue/test-utils'

const event = ref<unknown>(null)
const isLoading = ref(true)
const error = ref<string | null>(null)
const notFound = ref(false)
const refreshEvent = vi.fn()
const closeEvent = vi.fn()
const getEvent = vi.fn()

vi.mock('@/composables/dashboard', () => ({
    useDashboard: () => ({ dashboard: ref({ getEvent }) }),
}))

import { useRequestEvent } from './request-event'

type JoinGroupData = { header: { requestName: string } }

const recorded = { id: 'e1', time: '2025-02-13T09:50:00+01:00', traits: { name: 'Kafka World' }, data: { header: { requestName: 'JoinGroup' } } }

function mountUseRequestEvent(id: Ref<string | undefined>) {
    let result!: ReturnType<typeof useRequestEvent<JoinGroupData>>
    const wrapper = mount(defineComponent({
        setup() {
            result = useRequestEvent<JoinGroupData>(() => id.value)
            return () => null
        },
    }))
    return { result, wrapper }
}

describe('useRequestEvent', () => {
    beforeEach(() => {
        event.value = null
        isLoading.value = true
        error.value = null
        notFound.value = false
        vi.clearAllMocks()
        getEvent.mockImplementation(() => ({ event, isLoading, error, notFound, refresh: refreshEvent, close: closeEvent }))
    })

    it('loads the request by id and is loading until it arrives', () => {
        const { result } = mountUseRequestEvent(ref('e1'))

        expect(getEvent).toHaveBeenCalledWith('e1')
        expect(result.state.value).toEqual({ status: 'loading' })
        expect(result.event.value).toBeNull()
        expect(result.data.value).toBeUndefined()
    })

    it('exposes the event and its data', async () => {
        const { result } = mountUseRequestEvent(ref('e1'))

        event.value = recorded
        isLoading.value = false
        await nextTick()

        expect(result.event.value).toEqual(recorded)
        expect(result.data.value).toEqual(recorded.data)
        expect(result.state.value).toEqual({ status: 'ready' })
    })

    it('has no event and no data for an unknown id', async () => {
        const { result } = mountUseRequestEvent(ref('gone'))

        notFound.value = true
        isLoading.value = false
        await nextTick()

        expect(result.event.value).toBeNull()
        expect(result.data.value).toBeUndefined()
    })

    it('loads again when the id changes and closes the previous request', async () => {
        const id = ref('e1')
        mountUseRequestEvent(id)

        id.value = 'e2'
        await nextTick()

        expect(getEvent).toHaveBeenLastCalledWith('e2')
        expect(closeEvent).toHaveBeenCalledOnce()
    })

    it('loads nothing without an id, a view that has the event already gives none', async () => {
        const id = ref<string | undefined>(undefined)
        const { result } = mountUseRequestEvent(id)

        expect(getEvent).not.toHaveBeenCalled()
        expect(result.event.value).toBeUndefined()

        id.value = 'e1'
        await nextTick()
        expect(getEvent).toHaveBeenCalledWith('e1')

        id.value = undefined
        await nextTick()
        expect(closeEvent).toHaveBeenCalledOnce()
        expect(result.event.value).toBeUndefined()
    })

    it('closes the request when the view is removed', () => {
        const { wrapper } = mountUseRequestEvent(ref('e1'))

        wrapper.unmount()

        expect(closeEvent).toHaveBeenCalledOnce()
    })

    describe('load state', () => {
        it('is loading until the request arrives', () => {
            const { result } = mountUseRequestEvent(ref('e1'))

            expect(result.state.value).toEqual({ status: 'loading' })
        })

        it('is ready once the request is there', async () => {
            const { result } = mountUseRequestEvent(ref('e1'))

            event.value = recorded
            isLoading.value = false
            await nextTick()

            expect(result.state.value).toEqual({ status: 'ready' })
        })

        it('is not found once Mokapi says there is no such request', async () => {
            const { result } = mountUseRequestEvent(ref('e1'))

            notFound.value = true
            isLoading.value = false
            await nextTick()

            expect(result.state.value).toEqual({ status: 'notFound' })
        })

        it('is failed with the reason when the request failed, and not found stays out of it', async () => {
            const { result } = mountUseRequestEvent(ref('e1'))

            error.value = 'Internal Server Error: boom'
            isLoading.value = false
            await nextTick()

            expect(result.state.value).toEqual({ status: 'failed', reason: 'Internal Server Error: boom' })
        })

        it('stays failed while Try again loads, so the view does not flicker to not found', async () => {
            const { result } = mountUseRequestEvent(ref('e1'))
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
            const { result } = mountUseRequestEvent(ref('e1'))
            event.value = recorded
            isLoading.value = false
            await nextTick()

            error.value = 'Internal Server Error: boom'
            await nextTick()

            expect(result.state.value).toEqual({ status: 'failed', reason: 'Internal Server Error: boom' })
            expect(result.event.value).toEqual(recorded)
            expect(result.data.value).toEqual(recorded.data)
        })

        it('never shows the request of the previous id for another one', async () => {
            const id = ref('e1')
            const { result } = mountUseRequestEvent(id)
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
            expect(result.data.value).toBeUndefined()
            expect(result.state.value.status).toBe('failed')
        })
    })
})
