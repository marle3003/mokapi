import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest'
import { nextTick, ref, type Ref } from 'vue'
import type { LogState } from '@/composables/use-filtered-log'

// A request of a log composable whose answer the test gives, when it wants to.
export interface EventRequest {
    query: { page: number, size: number, failed?: boolean, labels: Label[] }
    data: Ref<unknown>
    isLoading: Ref<boolean>
    hasData: Ref<boolean>
    error: Ref<string | null>
    refresh: Mock
    close: Mock
}

// Takes the place of `getEvents` of the dashboard. A log asks for its rows and, to count the failed
// ones, for one event.
export function recordEventRequests(getEvents: Mock) {
    const requests: EventRequest[] = []
    getEvents.mockImplementation(query => {
        const request: EventRequest = {
            query, data: ref({ items: [], total: 0 }), isLoading: ref(true), hasData: ref(false),
            error: ref(null), refresh: vi.fn(), close: vi.fn(),
        }
        requests.push(request)
        return request
    })
    const rowRequests = () => requests.filter(r => r.query.size !== 1)
    const countRequests = () => requests.filter(r => r.query.size === 1)
    return {
        requests, rowRequests, countRequests,
        rows: () => rowRequests()[rowRequests().length - 1]!,
        count: () => countRequests()[countRequests().length - 1]!,
    }
}

export async function answer(request: EventRequest, ids: string[], total = ids.length) {
    request.data.value = { items: ids.map(id => ({ id })), total }
    request.hasData.value = true
    request.isLoading.value = false
    await nextTick()
}

// like the dashboard: a failed reload keeps the events that are there
export async function fail(request: EventRequest, message = 'Error: Bad Request: invalid filter') {
    request.error.value = message
    request.isLoading.value = false
    await nextTick()
}

interface LogWithOnlyFailed {
    filter: { failed: boolean }
    paging: { current: number }
    state: Ref<LogState>
    failedCount: Ref<number | undefined>
    togglePause: () => void
    clearFilter: () => void
}

// What every log with "Only failed" does, run by the test of its composable. `narrow` sets one of
// its other filters and returns the label that the log then asks for.
export function describeOnlyFailed<T extends LogWithOnlyFailed>(getEvents: Mock, { mountLog, narrow }: {
    mountLog: () => Promise<T>
    narrow: (log: T) => Label
}) {
    describe('Only failed', () => {
        let api: ReturnType<typeof recordEventRequests>

        beforeEach(() => {
            api = recordEventRequests(getEvents)
        })

        it('counts the failed entries of the other filters', async () => {
            const log = await mountLog()
            const label = narrow(log)
            await nextTick()

            expect(api.count().query).toMatchObject({ failed: true, page: 1, size: 1 })
            expect(api.count().query.labels).toEqual(api.rows().query.labels)
            expect(api.count().query.labels).toContainEqual(label)
            await answer(api.count(), ['x'], 5)
            expect(log.failedCount.value).toBe(5)
        })

        it('pauses the count together with the log', async () => {
            const log = await mountLog()
            const sent = api.requests.length

            log.togglePause()
            await nextTick()

            expect(api.rows().close).toHaveBeenCalledOnce()
            expect(api.count().close).toHaveBeenCalledOnce()
            expect(api.requests).toHaveLength(sent)
        })

        it('asks for failed entries only and sends no second request while it is on', async () => {
            const log = await mountLog()
            const counted = api.countRequests().length

            log.filter.failed = true
            await nextTick()

            expect(api.rows().query.failed).toBe(true)
            expect(api.countRequests()).toHaveLength(counted)
            await answer(api.rows(), ['a'], 7)
            expect(log.failedCount.value).toBe(7)
        })

        it('starts on page 1 after it is switched on or off', async () => {
            const log = await mountLog()

            for (const failed of [true, false]) {
                log.paging.current = 3
                await nextTick()
                log.filter.failed = failed
                await nextTick()
                expect(api.rows().query.page).toBe(1)
            }
        })

        it('tells nothing failed and no match apart, and clears every filter', async () => {
            const log = await mountLog()
            log.filter.failed = true
            await nextTick()
            await answer(api.rows(), [])
            expect(log.state.value).toBe('nothing-failed')

            const label = narrow(log)
            await nextTick()
            await answer(api.rows(), [])
            expect(log.state.value).toBe('no-match')

            log.clearFilter()
            await nextTick()
            expect(log.filter.failed).toBe(false)
            expect(api.rows().query.failed).toBeUndefined()
            expect(api.rows().query.labels).not.toContainEqual(label)
            await answer(api.rows(), [])
            expect(log.state.value).toBe('empty')
        })
    })
}
