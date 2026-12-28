import { describe, expect, it } from 'vitest'
import {
  estimateNewSize,
  apiNoun,
  findEntry,
  groupBytes,
  groupEvents,
  groupWhenFull,
  groupsOnDefaultSize,
  memoryBar,
  memoryTotals,
  memoryWarning,
  storeEntries,
  storeNoun,
  storeRows,
  storeWhenFull,
  storesWithoutEvents,
} from './system-memory'
import { api, KB, MB, memory, store, systemMemory, without } from '../test-support/system-dashboard-api'

describe('what an event store holds', () => {
  it('adds up the bytes and events of the stores of a group', () => {
    const group = api('http', 'Orders', [store(10, 4), store(20, 3), store(5, 0)])

    expect(groupBytes(group)).toBe(100)
    expect(groupEvents(group)).toBe(7)
  })

  it('has no bytes and no events for a group without stores', () => {
    expect(groupBytes(api('http', 'Orders', []))).toBe(0)
    expect(groupEvents(api('http', 'Orders', []))).toBe(0)
  })

  describe('when full', () => {
    it('is the average size of an event times the maximum', () => {
      // 4 events of 10 bytes, up to 100 events
      expect(storeWhenFull(store(10, 4, 100))).toBe(1000)
    })

    it('rounds to a byte', () => {
      expect(storeWhenFull({ kind: 'path', events: 3, max: 10, bytes: 10 })).toBe(33)
    })

    it('is unknown for a store without events', () => {
      expect(storeWhenFull(store(10, 0, 100))).toBeUndefined()
    })

    it('is a minimum over the stores that have events, stores without events add nothing', () => {
      const group = api('http', 'Orders', [store(10, 4, 100), store(2, 1, 50), store(99, 0, 100)])

      expect(groupWhenFull(group)).toBe(1000 + 100)
    })

    it('is unknown for a group without any event', () => {
      expect(groupWhenFull(api('http', 'Orders', [store(10, 0), store(10, 0)]))).toBeUndefined()
      expect(groupWhenFull(api('http', 'Orders', []))).toBeUndefined()
    })

    it('uses the maximum of the stream for its messages', () => {
      const group = api('http', 'Chat', [store(10, 4, 100), store(1, 10, 1000, 'stream')])

      expect(groupWhenFull(group)).toBe(1000 + 1000)
    })
  })

  describe('stores without events', () => {
    it('are the paths and topics that have none, a stream without messages does not count', () => {
      const empty = store(0, 0, 100, 'path', '/empty')
      const group = api('http', 'Orders', [store(10, 4), empty, store(0, 0, 1000, 'stream', '/events'), store(0, 0, 100, 'none', undefined)])

      expect(storesWithoutEvents(group).map(s => s.kind)).toEqual(['path', 'none'])
    })
  })
})

describe('the rows of an API', () => {
  it('has the stores with events largest first, the ones of the same size by name', () => {
    const group = api('http', 'Orders', [store(10, 1, 100, 'path', '/b'), store(10, 5, 100, 'path', '/c'), store(10, 1, 100, 'path', '/a'), store(1, 0, 100, 'path', '/z')])

    expect(storeRows(group).withEvents.map(s => s.name)).toEqual(['/c', '/a', '/b'])
  })

  it('has the stores without events by name, and keeps them out of the others', () => {
    const group = api('http', 'Orders', [store(10, 1, 100, 'path', '/b'), store(0, 0, 100, 'path', '/z'), store(0, 0, 100, 'path', '/a'), store(0, 0, 1000, 'stream', '/s')])

    expect(storeRows(group).withoutEvents.map(s => s.name)).toEqual(['/a', '/z'])
    expect(storeRows(group).withEvents.map(s => s.name)).toEqual(['/b'])
  })

  it('leaves the store of events without a path out of the ones without events, it is no path', () => {
    const group = api('http', 'Orders', [store(0, 0, 100, 'path', '/a'), store(0, 0, 100, 'none', undefined)])

    expect(storeRows(group).withoutEvents.map(s => s.kind)).toEqual(['path'])
  })

  it('does not change the stores of the group', () => {
    const stores = [store(10, 1, 100, 'path', '/b'), store(10, 5, 100, 'path', '/c')]

    storeRows(api('http', 'Orders', stores))

    expect(stores.map(s => s.name)).toEqual(['/b', '/c'])
  })
})

describe('the list of event stores', () => {
  const answer = () => memory([
    api('http', 'Small', [store(10, 2)]),
    api('kafka', 'Big', [store(100, 20)]),
    api('mqtt', 'Empty', [store(10, 0)]),
    without('job', [store(5, 10, 100, 'job', 'a')], 'a'),
    without('job', [store(5, 10, 100, 'job', 'b')], 'b'),
    without('log', [store(1, 100, 500, 'none', undefined)]),
    without('httpClient', [store(10, 1, 100, 'none', undefined)]),
    without('other', [store(0, 0, 100, 'none', 'http')]),
  ])

  it('has the APIs largest first', () => {
    expect(storeEntries(answer()).apis.map(e => e.label)).toEqual(['Big', 'Small', 'Empty'])
  })

  it('orders APIs of the same size by name, an API without events last', () => {
    const entries = storeEntries(memory([api('http', 'B', [store(1, 1)]), api('http', 'A', [store(1, 1)]), api('http', 'C', [store(9, 0)]), api('http', 'D', [store(1, 3)])]))

    expect(entries.apis.map(e => e.label)).toEqual(['D', 'A', 'B', 'C'])
  })

  it('has the stores without an API, all jobs as one entry, largest first', () => {
    const { withoutApi } = storeEntries(answer())

    expect(withoutApi.map(e => e.label)).toEqual(['Jobs', 'Logs', 'Outgoing HTTP requests', 'Events without an API'])
    expect(withoutApi[0]).toMatchObject({ bytes: 100, events: 20, selection: { kind: 'store', store: 'jobs' } })
    expect(withoutApi[0].groups.map(g => g.name)).toEqual(['a', 'b'])
  })

  it('selects an API by its type and name', () => {
    expect(storeEntries(answer()).apis[0]).toMatchObject({ type: 'kafka', selection: { kind: 'api', type: 'kafka', name: 'Big' }, bytes: 2000, events: 20 })
  })

  it('keeps two APIs of the same name in two protocols apart', () => {
    const entries = storeEntries(memory([api('http', 'Orders', [store(1, 1)]), api('kafka', 'Orders', [store(1, 2)])]))

    expect(entries.apis.map(e => e.selection)).toEqual([
      { kind: 'api', type: 'kafka', name: 'Orders' },
      { kind: 'api', type: 'http', name: 'Orders' },
    ])
  })

  it('leaves out the groups that the data does not have', () => {
    const entries = storeEntries(memory([api('http', 'Orders', [store(1, 1)])]))

    expect(entries.withoutApi).toEqual([])
  })

  it('has no API for the data of a Mokapi without one, and still the stores without one', () => {
    const entries = storeEntries(memory([without('log', [store(1, 5)])]))

    expect(entries.apis).toEqual([])
    expect(entries.withoutApi.map(e => e.label)).toEqual(['Logs'])
  })

  it('gives each entry its share of the largest one of both lists, none for an entry without events', () => {
    const { apis, withoutApi } = storeEntries(answer())

    expect(apis.map(e => e.share)).toEqual([1, 0.01, 0])
    expect(withoutApi.map(e => e.share)).toEqual([0.05, 0.05, 0.005, 0])
  })

  it('has a share of 0 for all entries when there is no event', () => {
    const { apis } = storeEntries(memory([api('http', 'Orders', [store(1, 0)])]))

    expect(apis.map(e => e.share)).toEqual([0])
  })
})

describe('finding an entry', () => {
  const entries = () => storeEntries(memory([
    api('http', 'Orders', [store(10, 1)]),
    api('kafka', 'Orders', [store(10, 2)]),
    without('job', [store(5, 10, 100, 'job', 'a')], 'a'),
    without('log', [store(1, 100, 500, 'none', undefined)]),
  ]))

  it('finds an API by its type and name, so that two APIs of the same name are told apart', () => {
    expect(findEntry(entries(), { kind: 'api', type: 'kafka', name: 'Orders' })?.events).toBe(2)
    expect(findEntry(entries(), { kind: 'api', type: 'http', name: 'Orders' })?.events).toBe(1)
  })

  it('finds the stores without an API', () => {
    expect(findEntry(entries(), { kind: 'store', store: 'jobs' })?.label).toBe('Jobs')
    expect(findEntry(entries(), { kind: 'store', store: 'logs' })?.label).toBe('Logs')
  })

  it('finds nothing for an API or stores that the data does not have, and nothing for the default size and the overview', () => {
    expect(findEntry(entries(), { kind: 'api', type: 'mqtt', name: 'Orders' })).toBeUndefined()
    expect(findEntry(entries(), { kind: 'store', store: 'http-client' })).toBeUndefined()
    expect(findEntry(entries(), { kind: 'store', store: 'default' })).toBeUndefined()
    expect(findEntry(entries(), { kind: 'overview' })).toBeUndefined()
    expect(findEntry(entries(), { kind: 'unknown' })).toBeUndefined()
  })
})

describe('what the stores of an entry are called', () => {
  const entryOf = (type: string, name = 'X') => storeEntries(memory([api(type, name, [store(1, 1)])])).apis[0]

  it.each([
    ['http', 'path'],
    ['kafka', 'topic'],
    ['mqtt', 'topic'],
    ['websocket', 'channel'],
  ])('is a %s: %s', (type, noun) => {
    expect(storeNoun(entryOf(type))).toBe(noun)
  })

  it.each(['mail', 'ldap'])('is nothing for %s, which has one store', type => {
    expect(storeNoun(entryOf(type))).toBeUndefined()
  })

  it('is a job for the jobs and nothing for the other stores without an API', () => {
    const { withoutApi } = storeEntries(memory([without('job', [store(1, 1, 100, 'job', 'a')], 'a'), without('log', [store(1, 1)])]))

    expect(withoutApi.map(entry => [entry.label, storeNoun(entry)])).toEqual([['Jobs', 'job'], ['Logs', undefined]])
  })
})

describe('what the stores of an API are called', () => {
  it.each([['http', 'path'], ['kafka', 'topic'], ['mqtt', 'topic'], ['websocket', 'channel'], ['mail', undefined], ['ldap', undefined], ['job', undefined]])('%s: %s', (type, noun) => {
    expect(apiNoun(type)).toBe(noun)
  })
})

describe('the totals of the event stores', () => {
  it('adds up the estimate over all groups, also the ones without an API', () => {
    const totals = memoryTotals(memory([api('http', 'Orders', [store(10, 4)]), without('log', [store(2, 5)])]))

    expect(totals.events).toBe(50)
  })

  it('has the size when full as a minimum over the stores with events, and what they can still grow by', () => {
    const totals = memoryTotals(memory([api('http', 'Orders', [store(10, 4, 100), store(5, 0, 100)]), without('log', [store(2, 5, 500)])]))

    expect(totals.whenFull).toBe(1000 + 1000)
    expect(totals.growth).toBe(2000 - 50)
  })

  it('has no size when full without an event, and no growth', () => {
    const totals = memoryTotals(memory([api('http', 'Orders', [store(10, 0)])]))

    expect(totals.whenFull).toBeUndefined()
    expect(totals.growth).toBe(0)
    expect(totals.events).toBe(0)
  })

  it('counts the stores without events', () => {
    const totals = memoryTotals(memory([
      api('http', 'Orders', [store(10, 4), store(0, 0), store(0, 0, 1000, 'stream')]),
      without('other', [store(0, 0, 100, 'none', 'http')]),
    ]))

    expect(totals.emptyStores).toBe(2)
  })

  it('is the rest of the heap that the estimate leaves, the specs, scripts, Kafka records, mails and search index', () => {
    const totals = memoryTotals(memory([api('http', 'Orders', [store(10, 4)])], 1000))

    expect(totals.rest).toBe(960)
  })

  it('has a rest of 0 if the estimate is above the heap (it is read after the heap)', () => {
    const totals = memoryTotals(memory([api('http', 'Orders', [store(10, 4)])], 30))

    expect(totals.rest).toBe(0)
    expect(totals.events).toBe(40)
  })

  it('is all 0 and unknown without an event store', () => {
    expect(memoryTotals(memory([], 100))).toEqual({ events: 0, whenFull: undefined, growth: 0, emptyStores: 0, rest: 100 })
  })
})

describe('the bar of the memory', () => {
  const stores = [api('http', 'Orders', [store(1000, 100)])]
  const ids = (bar: ReturnType<typeof memoryBar>) => bar.segments.map(s => s.id)
  const bytes = (bar: ReturnType<typeof memoryBar>, id: string) => bar.segments.find(s => s.id === id)!.bytes
  const shareSum = (bar: ReturnType<typeof memoryBar>) => bar.segments.reduce((sum, s) => sum + s.share, 0)

  it('splits the container: event stores, the rest of the heap, outside of the heap and free up to the limit', () => {
    const bar = memoryBar(memory(stores, 1000 * KB, { usage: 1500 * KB, limit: 2000 * KB }))

    expect(bar.segments.map(s => [s.id, s.bytes])).toEqual([
      ['events', 100000],
      ['rest', 1000 * KB - 100000],
      ['outside', 500 * KB],
      ['free', 500 * KB],
    ])
    expect(bar.total).toBe(2000 * KB)
    expect(shareSum(bar)).toBeCloseTo(1)
  })

  it('has the share of each part of the whole bar', () => {
    const bar = memoryBar(memory([], 1000, { usage: 2000, limit: 4000 }))

    expect(bar.segments.map(s => [s.id, s.share])).toEqual([['events', 0], ['rest', 0.25], ['outside', 0.25], ['free', 0.5]])
  })

  it('ends at the usage if the container has no limit, so nothing is free', () => {
    const bar = memoryBar(memory(stores, 1000 * KB, { usage: 1500 * KB }))

    expect(ids(bar)).toEqual(['events', 'rest', 'outside'])
    expect(bar.total).toBe(1500 * KB)
    expect(shareSum(bar)).toBeCloseTo(1)
  })

  it('splits only the Go heap without a container', () => {
    const bar = memoryBar(memory(stores, 1000 * KB))

    expect(ids(bar)).toEqual(['events', 'rest'])
    expect(bar.total).toBe(1000 * KB)
    expect(shareSum(bar)).toBeCloseTo(1)
  })

  it('ends at the usage and has nothing free if the container is above its limit', () => {
    const bar = memoryBar(memory(stores, 1000 * KB, { usage: 3000 * KB, limit: 2000 * KB }))

    expect(ids(bar)).toEqual(['events', 'rest', 'outside', 'free'])
    expect(bytes(bar, 'free')).toBe(0)
    expect(bar.total).toBe(3000 * KB)
    expect(shareSum(bar)).toBeCloseTo(1)
  })

  it('has nothing outside the heap if the usage is below it', () => {
    const bar = memoryBar(memory(stores, 1000 * KB, { usage: 900 * KB, limit: 2000 * KB }))

    expect(bytes(bar, 'outside')).toBe(0)
    expect(bytes(bar, 'free')).toBe(1000 * KB)
  })

  it('shows an estimate above the heap as the heap, so the rest is 0 and the parts keep adding up to the bar', () => {
    // 100 events of 1000 bytes in a heap of 60000 bytes
    const bar = memoryBar(memory(stores, 60000, { usage: 80000, limit: 150000 }))

    expect(bar.segments.map(s => [s.id, s.bytes])).toEqual([['events', 100000], ['rest', 0], ['outside', 0], ['free', 50000]])
    expect(bar.total).toBe(150000)
    expect(shareSum(bar)).toBeCloseTo(1)
  })

  it('has no share for a bar of nothing', () => {
    const bar = memoryBar(memory([], 0))

    expect(bar.total).toBe(0)
    expect(bar.segments.map(s => s.share)).toEqual([0, 0])
  })
})

describe('the warning', () => {
  // an API that has 10 events of 10 bytes and keeps 100, so it can grow by 900 bytes
  const growing = api('http', 'Growing', [store(10, 10, 100)])
  const warningOf = (usage: number, limit: number | undefined, groups = [growing]) =>
    memoryWarning(memory(groups, 1000, { usage, ...(limit === undefined ? {} : { limit }) }))

  it('is the container usage plus the growth the event stores can still have, above the limit', () => {
    expect(warningOf(1001, 1900)).toEqual({ needed: 1901, limit: 1900, growth: 900, top: { group: growing, growth: 900, whenFull: 1000 } })
  })

  it('is not there when the usage plus the growth just fits the limit', () => {
    expect(warningOf(1000, 1900)).toBeUndefined()
    expect(warningOf(1000, 1899)).toMatchObject({ needed: 1900, limit: 1899 })
  })

  it('is not there without a limit, however much the stores can grow', () => {
    expect(warningOf(1, undefined)).toBeUndefined()
  })

  it('is not there without a container', () => {
    expect(memoryWarning(memory([growing]))).toBeUndefined()
  })

  it('is not there for stores without events, nothing is known about what they would use', () => {
    expect(warningOf(1000, 1000, [api('http', 'Empty', [store(10, 0, 100000)])])).toBeUndefined()
  })

  it('counts the stores without an API in the growth, but names only an API', () => {
    const logs = without('log', [store(10, 10, 1000, 'none', undefined)])

    const warning = warningOf(1000, 2000, [growing, logs])

    expect(warning).toMatchObject({ needed: 1000 + 900 + 9900, growth: 900 + 9900 })
    expect(warning?.top?.group).toBe(growing)
  })

  it('names the API that grows the most, not the one that is the largest now', () => {
    const large = api('http', 'Large', [store(10, 90, 100)])
    const grows = api('kafka', 'Grows', [store(10, 10, 100000)])

    expect(warningOf(0, 1, [large, grows])?.top?.group).toBe(grows)
  })

  it('names the first of two APIs that grow the same by name', () => {
    const b = api('http', 'B', [store(10, 10, 100)])
    const a = api('kafka', 'A', [store(10, 10, 100)])

    expect(warningOf(0, 1, [b, a])?.top?.group).toBe(a)
  })

  it('names no API if only stores without an API can grow', () => {
    const logs = without('log', [store(10, 10, 1000, 'none', undefined)])

    const warning = warningOf(0, 1, [api('http', 'Quiet', [store(10, 5, 5)]), logs])

    expect(warning).toBeDefined()
    expect(warning?.top).toBeUndefined()
  })

  it('counts a stream with its own maximum', () => {
    const chat = api('http', 'Chat', [store(1, 10, 1000, 'stream', '/events')])

    expect(warningOf(0, 1, [chat])).toMatchObject({ growth: 990 })
  })
})

describe('the estimate of a new size', () => {
  it('multiplies the bytes of an event with the new size for every store that has events', () => {
    const group = api('http', 'Orders', [store(10, 4, 100), store(1, 2, 100)])

    expect(estimateNewSize([group], 20)).toEqual({ whenFullNow: 1100, whenFullAfter: 220 })
  })

  it('keeps the stores of a stream as they are, a stream has its own maximum', () => {
    const group = api('http', 'Chat', [store(10, 4, 100), store(1, 10, 1000, 'stream', '/events')])

    expect(estimateNewSize([group], 20)).toEqual({ whenFullNow: 1000 + 1000, whenFullAfter: 200 + 1000 })
  })

  it('leaves out the stores without events', () => {
    const group = api('http', 'Orders', [store(10, 4, 100), store(10, 0, 100)])

    expect(estimateNewSize([group], 50)).toEqual({ whenFullNow: 1000, whenFullAfter: 500 })
  })

  it('has no estimate for an API without events', () => {
    expect(estimateNewSize([api('http', 'Orders', [store(10, 0)])], 20)).toBeUndefined()
    expect(estimateNewSize([api('http', 'Orders', [])], 20)).toBeUndefined()
  })

  it('goes up as well as down', () => {
    expect(estimateNewSize([api('http', 'Orders', [store(10, 4, 100)])], 1000)).toEqual({ whenFullNow: 1000, whenFullAfter: 10000 })
  })

  it('adds up several groups, the stores of the default size', () => {
    const groups = [api('http', 'A', [store(10, 4, 100)]), without('log', [store(2, 5, 100, 'none', undefined)])]

    expect(estimateNewSize(groups, 10)).toEqual({ whenFullNow: 1000 + 200, whenFullAfter: 100 + 20 })
  })

  it('has no estimate for no group', () => {
    expect(estimateNewSize([], 10)).toBeUndefined()
  })
})

describe('the stores that the default size applies to', () => {
  it('are the groups without an entry of their own: APIs on the default and the stores without an API', () => {
    const own = api('http', 'Own', [store(1, 1)], 50)
    const onDefault = api('kafka', 'OnDefault', [store(1, 1)])
    const logs = without('log', [store(1, 1)])
    const job = without('job', [store(1, 1)], 'a')

    const groups = groupsOnDefaultSize(memory([own, onDefault, logs, job]))

    expect(groups).toEqual([onDefault, logs, job])
  })

  it('has the groups of the built-in value too', () => {
    const builtIn: EventStoreGroup = { type: 'http', name: 'A', size: 100, sizeFrom: { entry: 'builtin' }, stores: [store(1, 1)] }

    expect(groupsOnDefaultSize(memory([builtIn]))).toEqual([builtIn])
  })
})

describe('the cases of the mock dashboard API', () => {
  const warning = systemMemory('warning')

  it('warns in `warning` and names the API that grows the most', () => {
    const result = memoryWarning(warning)

    expect(result).toMatchObject({ limit: 512 * MB })
    expect(result!.needed).toBe(warning.container!.usage + result!.growth)
    expect(result!.top?.group).toMatchObject({ type: 'http', name: 'Swagger Petstore' })
  })

  it.each(['fits', 'noLimit', 'noContainer', 'noEvents', 'noApi'] as const)('does not warn in `%s`', (name) => {
    expect(memoryWarning(systemMemory(name))).toBeUndefined()
  })

  it('has the size when full of `warning` at least as large as the estimate, and the bar splits the 512 MB', () => {
    const totals = memoryTotals(warning)
    const bar = memoryBar(warning)

    expect(totals.whenFull!).toBeGreaterThan(totals.events)
    expect(totals.rest).toBe(warning.go.heap - totals.events)
    expect(bar.total).toBe(512 * MB)
    expect(bar.segments.map(s => s.id)).toEqual(['events', 'rest', 'outside', 'free'])
  })

  it('lists the API of two protocols with the same name twice, the first of them the largest', () => {
    const entries = storeEntries(warning)

    expect(entries.apis[0]).toMatchObject({ label: 'Swagger Petstore', type: 'http' })
    expect(entries.apis.filter(e => e.label === 'Orders').map(e => e.type).sort()).toEqual(['http', 'kafka'])
    expect(entries.withoutApi.map(e => e.label)).toEqual(['Logs', 'Outgoing HTTP requests', 'Jobs', 'Events without an API'])
  })

  it('estimates a new size of the Petstore with its six empty paths left out and its webhook included', () => {
    const petstore = warning.eventStores.groups.find(g => g.name === 'Swagger Petstore')!

    expect(storesWithoutEvents(petstore)).toHaveLength(6)
    const { whenFullNow, whenFullAfter } = estimateNewSize([petstore], 50)!
    expect(whenFullNow).toBe(groupWhenFull(petstore))
    expect(whenFullAfter).toBeCloseTo(whenFullNow / 10, -3)
  })

  it('has no event in the APIs of `noEvents`, so each has the size 0, no share and no size when full', () => {
    const noEvents = systemMemory('noEvents')

    const { apis } = storeEntries(noEvents)

    expect(apis.length).toBeGreaterThan(5)
    expect(apis.every(e => e.bytes === 0 && e.events === 0 && e.share === 0)).toBe(true)
    expect(apis.every(e => groupWhenFull(e.groups[0]) === undefined)).toBe(true)
    // only the log lines of Mokapi itself are left
    expect(memoryTotals(noEvents).events).toBeGreaterThan(0)
  })

  it('has no API in `noApi`, but stores that are empty', () => {
    const noApi = systemMemory('noApi')

    expect(storeEntries(noApi).apis).toEqual([])
    expect(memoryTotals(noApi).emptyStores).toBeGreaterThan(0)
  })
})
