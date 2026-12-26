import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, reactive, ref } from 'vue'
import { mount } from '@vue/test-utils'

const data = ref<unknown>(null)
const isLoading = ref(true)
const close = vi.fn()
const getEvents = vi.fn()
let mode = 'live'
const route = reactive<{ query: Record<string, unknown>, hash: string }>({ query: {}, hash: '' })
let historyState: unknown = {}

// the history state as the browser keeps it, the address of a location is its query
const fakeRouter = {
    options: { history: { get state() { return historyState } } },
    resolve: (to: string | { query: Record<string, string> }) => ({
        fullPath: typeof to === 'string' ? to : `/log?${new URLSearchParams(to.query).toString()}`,
    }),
}

vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => fakeRouter }))

vi.mock('@/composables/dashboard', () => ({
    useDashboard: () => ({ dashboard: ref({ getEvents }), getMode: () => mode }),
}))

import { useEventLog } from './use-event-log'
import { provideLogRole, type LogRole } from './log-role'

function mountUseEventLog(labels = ref<Label[]>([{ name: 'namespace', value: 'kafka' }])) {
    let result!: ReturnType<typeof useEventLog>
    const wrapper = mount(defineComponent({
        setup() {
            result = useEventLog(() => ({ labels: labels.value }))
            return () => null
        },
    }))
    return { result, labels, wrapper }
}

function mountWithRole(role: LogRole | undefined) {
    let result!: ReturnType<typeof useEventLog>
    mount(defineComponent({
        setup() {
            if (role) {
                provideLogRole(role)
            }
            return () => h(defineComponent({
                setup() {
                    result = useEventLog(() => ({ labels: [] }))
                    return () => null
                },
            }))
        },
    }))
    return result
}

function mountUseEventLogWith(query: () => { labels: Label[], http?: object, failed?: boolean }) {
    mount(defineComponent({
        setup() {
            useEventLog(query)
            return () => null
        },
    }))
}

describe('useEventLog', () => {
    beforeEach(() => {
        localStorage.clear()
        data.value = null
        isLoading.value = true
        mode = 'live'
        route.query = { refresh: '20' }
        vi.clearAllMocks()
        getEvents.mockImplementation(() => ({ data, isLoading, close }))
    })

    it('asks for the first page of the query and exposes the items', async () => {
        const { result } = mountUseEventLog()

        expect(getEvents).toHaveBeenCalledWith({ page: 1, size: 25, labels: [{ name: 'namespace', value: 'kafka' }] })
        expect(result.isLoading.value).toBe(true)

        data.value = { items: [{ id: 'a' }], total: 1 }
        isLoading.value = false
        await nextTick()

        expect(result.events.value).toEqual([{ id: 'a' }])
        expect(result.isLoading.value).toBe(false)
    })

    it('asks again and closes the previous request when the page changes', async () => {
        const { result } = mountUseEventLog()

        result.paging.current = 2
        await nextTick()

        expect(getEvents).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2 }))
        expect(close).toHaveBeenCalledOnce()
    })

    it('stops asking while paused, keeps the shown events and asks again on resume', async () => {
        const { result } = mountUseEventLog()
        data.value = { items: [{ id: 'a' }], total: 1 }
        await nextTick()

        result.togglePause()
        await nextTick()

        expect(close).toHaveBeenCalledOnce()
        expect(result.events.value).toEqual([{ id: 'a' }])
        const calls = getEvents.mock.calls.length

        result.togglePause()
        await nextTick()

        expect(getEvents.mock.calls.length).toBe(calls + 1)
    })

    it('ends the pause when the query changes', async () => {
        const { result, labels } = mountUseEventLog()
        result.togglePause()
        await nextTick()

        labels.value = [{ name: 'namespace', value: 'http' }]
        await nextTick()

        expect(result.paused.value).toBe(false)
        expect(getEvents).toHaveBeenLastCalledWith(expect.objectContaining({ labels: [{ name: 'namespace', value: 'http' }] }))
    })

    it('stays paused when the query is rebuilt with the same content', async () => {
        // e.g. the service of the log is a new object after every poll of the parent
        const rebuilt = ref(0)
        let result!: ReturnType<typeof useEventLog>
        mount(defineComponent({
            setup() {
                result = useEventLog(() => {
                    void rebuilt.value
                    return { labels: [{ name: 'namespace', value: 'kafka' }] }
                })
                return () => null
            },
        }))
        result.togglePause()
        await nextTick()
        const calls = getEvents.mock.calls.length

        rebuilt.value++
        await nextTick()

        expect(result.paused.value).toBe(true)
        expect(getEvents.mock.calls.length).toBe(calls)
    })

    it('asks again when a value inside the query was edited in place', async () => {
        // the query shares the (reactive) rows of the filter editor, which are edited while typing
        const row = reactive({ name: 'Set-Cookie', value: 'a' })
        mountUseEventLogWith(() => ({ labels: [], http: { responseHeaders: [row] } }))

        row.value = 'b'
        await nextTick()

        expect(getEvents).toHaveBeenLastCalledWith(expect.objectContaining({ http: { responseHeaders: [{ name: 'Set-Cookie', value: 'b' }] } }))
        expect(getEvents).toHaveBeenCalledTimes(2)
    })

    it('goes back to the first page with a single request when the query changes', async () => {
        const { result, labels } = mountUseEventLog()
        result.paging.current = 3
        await nextTick()
        getEvents.mockClear()

        labels.value = [{ name: 'namespace', value: 'http' }]
        await nextTick()

        expect(result.paging.current).toBe(1)
        expect(getEvents).toHaveBeenCalledOnce()
        expect(getEvents).toHaveBeenCalledWith({ page: 1, size: 25, labels: [{ name: 'namespace', value: 'http' }] })
    })

    it.each([
        ['http filter', { http: { method: 'GET' } }, { http: { method: 'POST' } }],
        ['order', { order: 'newest' }, { order: 'oldest' }],
    ])('goes back to the first page with a single request when only the %s changes', async (_, before, after) => {
        const extra = ref<object>(before)
        let result!: ReturnType<typeof useEventLog>
        mount(defineComponent({
            setup() {
                result = useEventLog(() => ({ labels: [], ...extra.value }))
                return () => null
            },
        }))
        result.paging.current = 3
        await nextTick()
        getEvents.mockClear()

        extra.value = after
        await nextTick()

        expect(result.paging.current).toBe(1)
        expect(getEvents).toHaveBeenCalledOnce()
        expect(getEvents).toHaveBeenCalledWith({ page: 1, size: 25, labels: [], ...after })
    })

    it('ends the pause and asks once for the first page when the query changes on a later page', async () => {
        const { result, labels } = mountUseEventLog()
        result.paging.current = 3
        await nextTick()
        result.togglePause()
        await nextTick()
        getEvents.mockClear()

        labels.value = [{ name: 'namespace', value: 'http' }]
        await nextTick()

        expect(result.paused.value).toBe(false)
        expect(getEvents).toHaveBeenCalledOnce()
        expect(getEvents).toHaveBeenCalledWith(expect.objectContaining({ page: 1 }))
    })

    it('keeps the page when the query is rebuilt with the same content', async () => {
        const rebuilt = ref(0)
        let result!: ReturnType<typeof useEventLog>
        mount(defineComponent({
            setup() {
                result = useEventLog(() => {
                    void rebuilt.value
                    return { labels: [{ name: 'namespace', value: 'kafka' }] }
                })
                return () => null
            },
        }))
        result.paging.current = 3
        await nextTick()
        getEvents.mockClear()

        rebuilt.value++
        await nextTick()

        expect(result.paging.current).toBe(3)
        expect(getEvents).not.toHaveBeenCalled()
    })

    describe('canPause', () => {
        it.each([
            ['20', true],
            ['0.5', true],
            [undefined, false],
            ['', false],
            ['0', false],
            ['abc', false],
            ['-5', false],
            ['Infinity', false],
            [['5', '10'], false],
        ])('in the live dashboard with refresh=%j is %s', (refresh, expected) => {
            route.query = refresh === undefined ? {} : { refresh }

            expect(mountUseEventLog().result.canPause.value).toBe(expected)
        })

        it('is false in the demo dashboard, even with refresh', () => {
            mode = 'demo'

            expect(mountUseEventLog().result.canPause.value).toBe(false)
        })

        it('follows the refresh of the current route', async () => {
            route.query = {}
            const { result } = mountUseEventLog()
            expect(result.canPause.value).toBe(false)

            route.query = { refresh: '20' }
            await nextTick()
            expect(result.canPause.value).toBe(true)

            route.query = {}
            await nextTick()
            expect(result.canPause.value).toBe(false)
        })
    })

    it('hands on whether the events arrived, the error of the request and a retry', async () => {
        const error = ref<string | null>(null)
        const hasData = ref(false)
        const refresh = vi.fn()
        getEvents.mockImplementation(() => ({ data, isLoading, error, hasData, refresh, close }))
        const { result } = mountUseEventLog()
        expect(result.hasData.value).toBe(false)
        expect(result.error.value).toBeNull()

        error.value = 'boom'
        await nextTick()
        expect(result.error.value).toBe('boom')
        result.retry()
        expect(refresh).toHaveBeenCalledOnce()

        error.value = null
        hasData.value = true
        data.value = { items: [], total: 0 }
        await nextTick()
        expect(result.error.value).toBeNull()
        expect(result.hasData.value).toBe(true)
    })

    it('asks for failed events only if the log does', () => {
        mountUseEventLogWith(() => ({ labels: [], failed: true }))

        expect(getEvents).toHaveBeenCalledWith({ page: 1, size: 25, labels: [], failed: true })
    })

    it('closes the request when the log is removed', () => {
        const { wrapper } = mountUseEventLog()

        wrapper.unmount()

        expect(close).toHaveBeenCalledOnce()
    })

    describe('the page of the log that owns the selection', () => {
        beforeEach(() => {
            route.query = { request: 'a', refresh: '5' }
            // the click in the log of the entry came from the entry and was on page 3
            historyState = { back: '/log?refresh=5', logPage: 3 }
        })

        it('starts on the page that the click passed in the history state', () => {
            const result = mountWithRole('owner')

            expect(result.paging.current).toBe(3)
            expect(getEvents).toHaveBeenCalledWith(expect.objectContaining({ page: 3 }))
        })

        it('starts on page 1 once the address shows another place than the one the user came from', () => {
            historyState = { back: '/other', logPage: 3 }

            expect(mountWithRole('owner').paging.current).toBe(1)
        })

        it.each([['a log that only opens', 'opener'], ['a log without a role', undefined]] as const)('starts %s on page 1', (_, role) => {
            expect(mountWithRole(role).paging.current).toBe(1)
        })
    })
})
