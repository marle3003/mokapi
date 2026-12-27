import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref, type Ref } from 'vue'
import { mount } from '@vue/test-utils'
import type { EventQuery } from '@/types/dashboard'

const getEvents = vi.fn()

vi.mock('vue-router', async importOriginal => ({ ...await importOriginal<typeof import('vue-router')>(), useRoute: () => ({ query: { refresh: '20' } }) }))
vi.mock('@/composables/dashboard', async importOriginal => ({
  ...await importOriginal<typeof import('@/composables/dashboard')>(),
  useDashboard: () => ({ dashboard: ref({ getEvents }), getMode: () => 'live' }),
}))

import { failedLastLog, failedLastSize, failedLastState, failedLastTarget, statusOfFailure, useFailedLast } from './failed-last'

const types: ServiceType[] = ['http', 'kafka', 'mqtt', 'websocket', 'mail', 'ldap']

describe('failedLastLog', () => {
  it.each(types)('asks for the events of the service %s only', type => {
    const { labels } = failedLastLog(type, 'Orders')

    expect(labels).toContainEqual({ name: 'namespace', value: type === 'mail' ? 'mail' : type })
    expect(labels).toContainEqual({ name: 'name', value: 'Orders' })
  })

  it('asks for the requests of an HTTP service, without the calls of its webhooks and the messages of its streams', () => {
    const log = failedLastLog('http', 'Petstore')

    expect(log.labels).toEqual([
      { name: 'namespace', value: 'http' }, { name: 'type', value: 'request' }, { name: 'name', value: 'Petstore' },
    ])
    expect(log.http).toEqual({ webhook: false })
  })

  it.each(['kafka', 'mqtt', 'websocket'] as const)('asks for the messages of a %s service, not for its requests', type => {
    const log = failedLastLog(type, 'Orders')

    expect(log.labels).toContainEqual({ name: 'type', value: 'message' })
    expect(log.http).toBeUndefined()
  })

  it('asks for the requests of an LDAP service and the mails of a mail service', () => {
    expect(failedLastLog('ldap', 'Directory').labels).toEqual([{ name: 'namespace', value: 'ldap' }, { name: 'name', value: 'Directory' }])
    expect(failedLastLog('mail', 'Mailserver').labels).toEqual([{ name: 'namespace', value: 'mail' }, { name: 'name', value: 'Mailserver' }])
  })

  it('names what the log shows, as the tab of the log does', () => {
    expect(types.map(type => failedLastLog(type, 'x').noun)).toEqual(['requests', 'messages', 'messages', 'messages', 'mails', 'requests'])
  })
})

describe('failedLastLog of jobs', () => {
  it('asks for the runs of all jobs, and names them runs', () => {
    const log = failedLastLog('job')

    expect(log.labels).toEqual([{ name: 'namespace', value: 'job' }])
    expect(log.http).toBeUndefined()
    expect(log.noun).toBe('runs')
  })

  it('says "No run failed." and for the services "Nothing failed."', () => {
    expect(failedLastLog('job').nothingFailed).toBe('No run failed.')
    expect(types.map(type => failedLastLog(type, 'x').nothingFailed)).toEqual(Array(types.length).fill('Nothing failed.'))
  })
})

describe('failedLastTarget', () => {
  it('opens the failed run of a job on the Jobs page, the runs of all jobs beside it', () => {
    expect(failedLastTarget('job', '', 'run-1')).toEqual({ name: 'jobs', query: { job: 'run-1' }, hash: '' })
  })

  it.each([
    ['http', 'requests', 'request'],
    ['ldap', 'requests', 'request'],
    ['kafka', 'messages', 'message'],
    ['mqtt', 'messages', 'message'],
    ['websocket', 'messages', 'message'],
    ['mail', 'mails', 'message'],
  ] as const)('opens a failure of %s in the tab %s with the selection ?%s', (type, tab, key) => {
    expect(failedLastTarget(type, 'Some Service', 'event-1')).toEqual({
      name: `${type}Service`,
      params: { service: 'Some Service' },
      query: { [key]: 'event-1' },
      hash: `#tab-${tab}`,
    })
  })
})

describe('statusOfFailure', () => {
  it('keeps the code of an HTTP status, its phrase follows from the code', () => {
    expect(statusOfFailure('500 Internal Server Error')).toBe('500')
    expect(statusOfFailure('404 Not Found')).toBe('404')
  })

  it('keeps the words of a status that is no HTTP status', () => {
    expect(statusOfFailure('Script error')).toBe('Script error')
    expect(statusOfFailure('Rejected')).toBe('Rejected')
    expect(statusOfFailure('Not delivered')).toBe('Not delivered')
  })
})

describe('failedLastState', () => {
  it('is failed when the request failed and nothing has arrived', () => {
    expect(failedLastState({ loadFailed: true })).toBe('failed')
  })

  it('is loading until the failures have arrived', () => {
    expect(failedLastState({ loadFailed: false })).toBe('loading')
  })

  it('is the list while there are failures, whatever else was asked', () => {
    expect(failedLastState({ loadFailed: false, failures: 2 })).toBe('list')
    expect(failedLastState({ loadFailed: false, failures: 2, events: 0 })).toBe('list')
  })

  it('is loading until the answer to "is there anything at all?" has arrived', () => {
    expect(failedLastState({ loadFailed: false, failures: 0 })).toBe('loading')
  })

  it('says nothing failed when there are events but no failure', () => {
    expect(failedLastState({ loadFailed: false, failures: 0, events: 12 })).toBe('nothing-failed')
  })

  it('says there are no requests yet when there is no event at all', () => {
    expect(failedLastState({ loadFailed: false, failures: 0, events: 0 })).toBe('no-requests')
  })
})

interface Request {
  query: EventQuery
  data: Ref<unknown>
  isLoading: Ref<boolean>
  hasData: Ref<boolean>
  error: Ref<string | null>
  refresh: ReturnType<typeof vi.fn>
  close: ReturnType<typeof vi.fn>
}

let requests: Request[]

// the newest request that asked for failed events, or for all events
const failuresRequest = () => [...requests].reverse().find(r => r.query.failed)!
const allEventsRequest = () => [...requests].reverse().find(r => !r.query.failed)

function answer(request: Request | undefined, total: number, items: unknown[] = []) {
  request!.data.value = { items, total, page: 1, size: 5 }
  request!.isLoading.value = false
  request!.hasData.value = true
}

function mountFailedLast(name = ref('Petstore'), type: ServiceType = 'http') {
  let failedLast!: ReturnType<typeof useFailedLast>
  mount(defineComponent({
    setup() {
      failedLast = useFailedLast(type, () => name.value)
      return () => null
    },
  }))
  return { failedLast, name }
}

describe('useFailedLast', () => {
  beforeEach(() => {
    requests = []
    getEvents.mockReset()
    getEvents.mockImplementation((query: EventQuery) => {
      const request: Request = {
        query, data: ref(null), isLoading: ref(true), hasData: ref(false), error: ref(null), refresh: vi.fn(), close: vi.fn(),
      }
      requests.push(request)
      return request
    })
  })

  it('asks for the last failed events of the service, the first page of five', () => {
    mountFailedLast()

    expect(requests).toHaveLength(1)
    expect(requests[0].query).toEqual({
      labels: failedLastLog('http', 'Petstore').labels, http: { webhook: false }, failed: true, page: 1, size: failedLastSize,
    })
    expect(failedLastSize).toBe(5)
  })

  it('is loading until the failures have arrived', () => {
    const { failedLast } = mountFailedLast()

    expect(failedLast.state.value).toBe('loading')
  })

  it('shows the failures as they arrive, without asking for anything else', async () => {
    const { failedLast } = mountFailedLast()
    const event = { id: 'e1', failure: { status: '500', reason: 'boom' } }

    answer(failuresRequest(), 7, [event])
    await nextTick()

    expect(failedLast.state.value).toBe('list')
    expect(failedLast.events.value).toEqual([event])
    expect(requests).toHaveLength(1)
  })

  it('asks whether there are requests at all when none failed, and says "Nothing failed" if there are', async () => {
    const { failedLast } = mountFailedLast()

    answer(failuresRequest(), 0)
    await nextTick()

    expect(failedLast.state.value).toBe('loading')
    expect(allEventsRequest()!.query).toEqual({ labels: failedLastLog('http', 'Petstore').labels, http: { webhook: false }, page: 1, size: 1 })

    answer(allEventsRequest(), 12)
    await nextTick()

    expect(failedLast.state.value).toBe('nothing-failed')
    expect(failedLast.events.value).toEqual([])
  })

  it('says there are no requests yet when the service has no event at all', async () => {
    const { failedLast } = mountFailedLast()

    answer(failuresRequest(), 0)
    await nextTick()
    answer(allEventsRequest(), 0)
    await nextTick()

    expect(failedLast.state.value).toBe('no-requests')
  })

  it('changes with a live update, from nothing failed to a failure and back', async () => {
    const { failedLast } = mountFailedLast()
    answer(failuresRequest(), 0)
    await nextTick()
    answer(allEventsRequest(), 3)
    await nextTick()
    expect(failedLast.state.value).toBe('nothing-failed')

    answer(failuresRequest(), 1, [{ id: 'e9', failure: { status: '404 Not Found', reason: 'no path' } }])
    await nextTick()
    expect(failedLast.state.value).toBe('list')
    expect(failedLast.events.value).toHaveLength(1)

    answer(failuresRequest(), 0)
    await nextTick()
    answer(allEventsRequest(), 3)
    await nextTick()
    expect(failedLast.state.value).toBe('nothing-failed')
  })

  it('asks for the events of the service only once while nothing fails, however often the failures reload', async () => {
    mountFailedLast()
    answer(failuresRequest(), 0)
    await nextTick()
    answer(allEventsRequest(), 3)
    await nextTick()
    const asked = requests.length

    answer(failuresRequest(), 0)
    await nextTick()

    expect(requests).toHaveLength(asked)
  })

  it('asks again for another service', async () => {
    const { failedLast, name } = mountFailedLast()
    answer(failuresRequest(), 2, [{ id: 'e1' }])
    await nextTick()

    name.value = 'Books API'
    await nextTick()

    expect(failuresRequest().query.labels).toContainEqual({ name: 'name', value: 'Books API' })
    expect(requests[0].close).toHaveBeenCalled()
    expect(failedLast.state.value).toBe('loading')
  })

  it('asks for the messages of a message service', () => {
    mountFailedLast(ref('Orders'), 'kafka')

    expect(requests[0].query.labels).toContainEqual({ name: 'type', value: 'message' })
    expect(requests[0].query.http).toBeUndefined()
  })

  it('has the reason when the request failed, and asks again on retry', async () => {
    const { failedLast } = mountFailedLast()

    requests[0].error.value = 'Error: Internal Server Error: boom'
    requests[0].isLoading.value = false
    await nextTick()

    expect(failedLast.state.value).toBe('failed')
    expect(failedLast.error.value).toBe('Internal Server Error: boom')

    failedLast.retry()

    expect(requests[0].refresh).toHaveBeenCalledOnce()
  })

  it('keeps the failures that it has when a reload fails', async () => {
    const { failedLast } = mountFailedLast()
    answer(failuresRequest(), 1, [{ id: 'e1' }])
    await nextTick()

    requests[0].error.value = 'Error: boom'
    await nextTick()

    expect(failedLast.state.value).toBe('list')
    expect(failedLast.hasData.value).toBe(true)
  })
})
