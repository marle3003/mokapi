import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, reactive, ref, type Ref } from 'vue'
import { mount } from '@vue/test-utils'

const getEvents = vi.fn()
const route = reactive<{ query: Record<string, unknown> }>({ query: { refresh: '20' } })

vi.mock('vue-router', () => ({ useRoute: () => route }))

vi.mock('@/composables/dashboard', () => ({
    useDashboard: () => ({ dashboard: ref({ getEvents }), getMode: () => 'live' }),
}))

import { useLiveEvents } from './use-live-events'

interface Request {
    data: Ref<unknown>
    isLoading: Ref<boolean>
    hasData: Ref<boolean>
    error: Ref<string | null>
    refresh: ReturnType<typeof vi.fn>
    close: ReturnType<typeof vi.fn>
}

// every call of the API answers with its own request, newest last
let requests: Request[]

function newest() {
    return requests[requests.length - 1]
}

function mountLiveEvents(labels = ref<Label[]>([])) {
    let events!: ReturnType<typeof useLiveEvents>
    mount(defineComponent({
        setup() {
            events = useLiveEvents(() => ({ labels: labels.value, page: 1, size: 25 }))
            return () => null
        },
    }))
    return { events, labels }
}

describe('useLiveEvents', () => {
    beforeEach(() => {
        requests = []
        getEvents.mockReset()
        getEvents.mockImplementation(() => {
            const request: Request = {
                data: ref({ items: [], total: 0 }), isLoading: ref(true), hasData: ref(false),
                error: ref(null), refresh: vi.fn(), close: vi.fn(),
            }
            requests.push(request)
            return request
        })
    })

    it('has the error of the request and forgets it with a new one', async () => {
        const { events, labels } = mountLiveEvents()

        newest().error.value = 'boom'
        newest().isLoading.value = false
        await nextTick()
        expect(events.error.value).toBe('boom')

        labels.value = [{ name: 'name', value: 'Petstore' }]
        await nextTick()
        expect(events.error.value).toBeNull()
    })

    it('loads again on retry', async () => {
        const { events } = mountLiveEvents()
        await nextTick()

        events.retry()

        expect(newest().refresh).toHaveBeenCalledOnce()
        expect(requests).toHaveLength(1)
    })

    it('ends the pause on retry', async () => {
        const { events } = mountLiveEvents()
        events.togglePause()
        await nextTick()

        events.retry()
        await nextTick()

        expect(events.paused.value).toBe(false)
        expect(requests).toHaveLength(2)
        expect(requests[0].refresh).not.toHaveBeenCalled()
    })
})
