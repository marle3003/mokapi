import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from 'vitest'
import { computed, defineComponent, ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import type { PlaygroundLine } from './playground-api'

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

const line = (seq: number, message = `line ${seq}`, eventId?: string, over: Partial<PlaygroundLine> = {}): PlaygroundLine =>
  ({ seq, run: 1, time: '2024-12-01T10:00:00Z', level: 'info', message, eventId, ...over })
const handled = (seq: number, eventId: string) => line(seq, '', eventId, { kind: 'handled', level: 'log' })
const loaded = (seq: number, run = 1) => line(seq, 'orders.ts loaded', undefined, { kind: 'loaded', level: 'log', run })
const httpEvent = (id: string) => ({ id, traits: { namespace: 'http', type: 'request', name: 'Shop', method: 'GET', path: '/orders' }, data: { request: { method: 'GET', url: `http://127.0.0.1/orders?id=${id}` }, response: { statusCode: 200 } } })

// What Mokapi answers. `seq` counts the lines of all scripts, so `lastSeq` is the `next` of every answer.
let scripts: Record<string, PlaygroundLine[]>
let lastSeq: number
let events: Record<string, unknown>
let eventStatus: Record<string, number>
let fetchStub: Mock<(url: string) => Promise<Response>>

function answer(url: string): Response {
  const path = new URL(url, 'http://localhost')
  const output = /^\/api\/playground\/scripts\/([^/]+)\/output$/.exec(path.pathname)
  if (output) {
    const lines = scripts[output[1]]
    if (!lines) return json({ message: 'not running' }, 404)
    const since = Number(path.searchParams.get('since'))
    return json({ lines: lines.filter(l => l.seq > since), next: lastSeq })
  }
  const event = /^\/api\/events\/(.+)$/.exec(path.pathname)
  if (event && eventStatus[event[1]]) return json({ message: 'failed' }, eventStatus[event[1]])
  return event && events[event[1]] ? json(events[event[1]]) : json({ message: 'not found' }, 404)
}

// the server writes lines
function write(name: string, ...lines: PlaygroundLine[]) {
  scripts[name] = [...(scripts[name] ?? []), ...lines]
  lastSeq = Math.max(lastSeq, ...lines.map(l => l.seq))
}

const outputUrls = () => fetchStub.mock.calls.map(c => c[0]).filter(u => u.includes('/output'))
const eventUrls = () => fetchStub.mock.calls.map(c => c[0]).filter(u => u.startsWith('/api/events/'))

type Module = typeof import('./playground-output')
let module: Module
let hosts: VueWrapper[]
let selected = ref<string | undefined>('orders.ts')
let enabled = ref(true)
let loadScripts: Mock<() => Promise<void>>
let known: string[]

// Like the view: it is mounted again with every address and tab switch, the state has to survive that
function mountHost() {
  let output!: ReturnType<Module['usePlaygroundOutput']>
  const host = mount(defineComponent({
    setup() {
      output = module.usePlaygroundOutput({ enabled: () => enabled.value, selected: () => selected.value, loadScripts, scriptNames: () => known })
      return () => null
    }
  }))
  hosts.push(host)
  return { output, leave: () => host.unmount() }
}

async function tick(ms = 1000) {
  await vi.advanceTimersByTimeAsync(ms)
}

const messages = (output: ReturnType<Module['usePlaygroundOutput']>) => output.entries.value.map(e => e.lines.map(l => l.message))

beforeEach(async () => {
  vi.useFakeTimers()
  vi.resetModules()
  module = await import('./playground-output')
  hosts = []
  scripts = { 'orders.ts': [loaded(1), line(2)] }
  lastSeq = 2
  events = {}
  eventStatus = {}
  fetchStub = vi.fn(async (url: string) => answer(url))
  vi.stubGlobal('fetch', fetchStub)
  selected = ref('orders.ts')
  enabled = ref(true)
  known = ['orders.ts', 'payments.ts']
  loadScripts = vi.fn<() => Promise<void>>(async () => {})
})

afterEach(() => {
  hosts.forEach(h => h.unmount())
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('polling', () => {
  it('loads the list and the output of the selected script when it starts', async () => {
    const { output } = mountHost()
    await tick(0)

    expect(loadScripts).toHaveBeenCalledTimes(1)
    expect(output.entries.value.map(e => [e.kind, e.lines.map(l => l.message)])).toEqual([['loaded', ['line 2']]])
  })

  it('notifies the view when lines arrive', async () => {
    let release!: () => void
    const gate = new Promise<void>(resolve => { release = resolve })
    fetchStub.mockImplementation(async (url: string) => {
      if (url.includes('/output')) await gate
      return answer(url)
    })
    const { output } = mountHost()
    // like the template: read while the first answer is on its way
    const shown = computed(() => messages(output))
    await tick(0)
    expect(shown.value).toEqual([])

    release()
    await tick(0)

    expect(shown.value).toEqual([['line 2']])
  })

  it('asks for the lines after the last one every second', async () => {
    mountHost()
    await tick(0)
    write('orders.ts', line(3))
    await tick()

    expect(outputUrls()).toEqual([
      '/api/playground/scripts/orders.ts/output?since=0',
      '/api/playground/scripts/orders.ts/output?since=2',
    ])
  })

  it('does not request anything while the playground is disabled', async () => {
    enabled.value = false
    mountHost()
    await tick(3000)

    expect(fetchStub).not.toHaveBeenCalled()
  })

  it('loads only the list without a selected script', async () => {
    selected.value = undefined
    const { output } = mountHost()
    await tick(0)

    expect(loadScripts).toHaveBeenCalled()
    expect(outputUrls()).toEqual([])
    expect(output.entries.value).toEqual([])
  })

  it('stops when the view is left', async () => {
    const { leave } = mountHost()
    await tick(0)
    leave()
    fetchStub.mockClear()
    await tick(3000)

    expect(fetchStub).not.toHaveBeenCalled()
  })

  it('does not stop polling after a network error', async () => {
    const { output } = mountHost()
    await tick(0)
    fetchStub.mockRejectedValueOnce(new TypeError('Failed to fetch'))
    await tick()
    write('orders.ts', line(3))
    await tick()

    expect(messages(output)).toEqual([['line 2', 'line 3']])
  })

  it('does not ask twice at the same time when two views are mounted', async () => {
    const first = mountHost()
    mountHost()
    await tick(0)

    expect(outputUrls()).toHaveLength(1)
    expect(first.output.entries.value).toHaveLength(1)
  })
})

describe('state of the script', () => {
  it('shows the lines of the script that is selected, and keeps those of the other', async () => {
    write('payments.ts', line(3, 'payment'))
    const { output } = mountHost()
    await tick(0)
    selected.value = 'payments.ts'
    await tick(0)

    expect(messages(output)).toEqual([['payment']])

    selected.value = 'orders.ts'
    await tick(0)
    expect(messages(output)).toEqual([['line 2']])
  })

  it('stays when the view is left and mounted again, and does not read the lines a second time', async () => {
    const first = mountHost()
    await tick(0)
    first.output.toggle(first.output.entries.value[0].key)
    first.output.place.value = { top: 120, anchor: { key: 'k', offset: 10 } }
    first.leave()
    fetchStub.mockClear()

    const again = mountHost()

    expect(messages(again.output)).toEqual([['line 2']])
    expect(again.output.entries.value[0].opened).toBe(true)
    expect(again.output.place.value).toEqual({ top: 120, anchor: { key: 'k', offset: 10 } })
    await tick(0)
    expect(outputUrls()).toEqual(['/api/playground/scripts/orders.ts/output?since=2'])
    expect(messages(again.output)).toEqual([['line 2']])
  })

  it('has its own opened entries and scroll position for each script', async () => {
    write('payments.ts', line(3, 'payment'))
    const { output } = mountHost()
    await tick(0)
    output.toggle(output.entries.value[0].key)
    output.place.value = { top: 50 }
    selected.value = 'payments.ts'
    await tick(0)

    expect(output.entries.value[0].opened).toBe(false)
    expect(output.place.value).toEqual({ top: 0 })
  })

  it('opens and closes an entry', async () => {
    const { output } = mountHost()
    await tick(0)
    const key = output.entries.value[0].key

    output.toggle(key)
    expect(output.entries.value[0].opened).toBe(true)
    output.toggle(key)
    expect(output.entries.value[0].opened).toBe(false)
  })

  it('forgets the output of a script that is not in the list anymore', async () => {
    const { output } = mountHost()
    await tick(0)
    known = ['payments.ts']
    await tick()
    known = ['orders.ts', 'payments.ts']
    await tick()

    // the same name again starts empty and reads everything from the start
    expect(outputUrls().slice(-1)).toEqual(['/api/playground/scripts/orders.ts/output?since=0'])
    expect(messages(output)).toEqual([['line 2']])
  })

  it('drops the answer for a script that was deleted while it was on its way', async () => {
    let release!: () => void
    const gate = new Promise<void>(resolve => { release = resolve })
    fetchStub.mockImplementation(async (url: string) => {
      if (url.includes('/output')) await gate
      return answer(url)
    })
    const { output } = mountHost()
    await tick(0)
    known = ['payments.ts']
    release()
    await tick(0)

    expect(output.entries.value).toEqual([])
  })
})

describe('clear', () => {
  it('empties the output and shows only new lines', async () => {
    const { output } = mountHost()
    await tick(0)
    output.clear()

    expect(output.entries.value).toEqual([])

    write('orders.ts', line(3))
    await tick()

    expect(messages(output)).toEqual([['line 3']])
  })

  it('also drops the lines of an answer that was on its way, but does not read them again', async () => {
    const { output } = mountHost()
    await tick(0)
    let release!: () => void
    const gate = new Promise<void>(resolve => { release = resolve })
    fetchStub.mockImplementationOnce(async (url: string) => { await gate; return answer(url) })
    write('orders.ts', line(3))
    await tick()
    output.clear()
    release()
    await tick(0)
    await tick()

    expect(output.entries.value).toEqual([])
    expect(outputUrls().slice(-1)).toEqual(['/api/playground/scripts/orders.ts/output?since=3'])
  })

  it('creates the entry again when a handler that is still running logs a line', async () => {
    write('orders.ts', line(3, 'start', 'e1'))
    const { output } = mountHost()
    await tick(0)
    output.clear()
    write('orders.ts', line(4, 'late', 'e1'))
    await tick()

    expect(output.entries.value.map(e => [e.eventId, e.lines.map(l => l.message)])).toEqual([['e1', ['late']]])
  })

  it('closes the entries that are opened', async () => {
    const { output } = mountHost()
    await tick(0)
    output.toggle(output.entries.value[0].key)
    output.clear()
    write('orders.ts', line(3))
    await tick()

    expect(output.entries.value[0].opened).toBe(false)
  })

  describe('while the event of an entry is on its way', () => {
    async function clearWhileLoading() {
      let release!: () => void
      const gate = new Promise<void>(resolve => { release = resolve })
      fetchStub.mockImplementation(async (url: string) => {
        if (url.startsWith('/api/events/')) await gate
        return answer(url)
      })
      write('orders.ts', line(3, 'x', 'e1'))
      const { output } = mountHost()
      await tick(0)
      output.clear()
      release()
      await tick(0)
      return output
    }

    it('drops the answer', async () => {
      events.e1 = httpEvent('e1')
      const output = await clearWhileLoading()
      write('orders.ts', line(5, 'z'))
      await tick()

      expect(output.entries.value.map(e => e.eventId)).toEqual([undefined])
    })
  })

  it('forgets the events of the entries', async () => {
    events.e1 = httpEvent('e1')
    write('orders.ts', line(3, 'x', 'e1'))
    const { output } = mountHost()
    await tick(0)
    output.clear()
    write('orders.ts', line(4, 'y', 'e1'))
    await tick()

    expect(eventUrls()).toEqual(['/api/events/e1', '/api/events/e1'])
  })
})

describe('stop and run', () => {
  it('keeps the lines of the last run when the script does not run anymore', async () => {
    const { output } = mountHost()
    await tick(0)
    delete scripts['orders.ts']
    await tick()

    expect(messages(output)).toEqual([['line 2']])
  })

  it('shows the run that starts after a stop below the output of the last one, without asking from the start', async () => {
    const { output } = mountHost()
    await tick(0)
    delete scripts['orders.ts']
    await tick()
    write('orders.ts', loaded(3, 2), line(4, 'after run', undefined, { run: 2 }))
    await tick()

    expect(output.entries.value.map(e => [e.run, e.lines.map(l => l.message)])).toEqual([[2, ['after run']], [1, ['line 2']]])
    expect(outputUrls().slice(-2)).toEqual([
      '/api/playground/scripts/orders.ts/output?since=2',
      '/api/playground/scripts/orders.ts/output?since=2',
    ])
  })

  it('loses and doubles no line when the script is stopped and run between two polls', async () => {
    const { output } = mountHost()
    await tick(0)
    // the lines of the other scripts count too: seq of the new run is far above
    scripts['orders.ts'] = [loaded(9, 2), line(10, 'after run', undefined, { run: 2 })]
    lastSeq = 10
    await tick()
    await tick()

    expect(output.entries.value.map(e => [e.run, e.lines.map(l => l.message)])).toEqual([[2, ['after run']], [1, ['line 2']]])
  })

  describe('restart of Mokapi', () => {
    const before = ['line 2', 'line 3', 'line 4', 'line 5']

    // Mokapi counts again from 1, so its `next` is below what the browser asked for
    async function restart(...after: PlaygroundLine[]) {
      write('orders.ts', line(3), line(4), line(5))
      const host = mountHost()
      await tick(0)
      scripts = { 'orders.ts': after }
      lastSeq = after[after.length - 1].seq
      await tick()
      return host.output
    }

    it('reads the new run from the start and keeps what it has, also with the same run number', async () => {
      const output = await restart(loaded(1), line(2, 'after restart'))

      expect(output.entries.value.map(e => [e.run, e.lines.map(l => l.message)])).toEqual([[1, ['after restart']], [1, before]])
      expect(outputUrls().slice(-2)).toEqual([
        '/api/playground/scripts/orders.ts/output?since=5',
        '/api/playground/scripts/orders.ts/output?since=0',
      ])
    })

    it('does not take the lines that come after it for the ones it has', async () => {
      const output = await restart(loaded(1))
      write('orders.ts', line(2, 'more'))
      await tick()

      expect(messages(output)).toEqual([['more'], before])
    })
  })
})

describe('handled lines', () => {
  it('are not lines, but an entry of their event with its title', async () => {
    events.e1 = httpEvent('e1')
    write('orders.ts', handled(3, 'e1'))
    const { output } = mountHost()
    await tick(0)

    expect(output.entries.value.map(e => [e.kind, e.eventId, e.lines.length, e.event?.title])).toEqual([
      ['event', 'e1', 0, 'GET /orders?id=e1'],
      ['loaded', undefined, 1, undefined],
    ])
  })

  it('are skipped by the next poll', async () => {
    write('orders.ts', handled(3, 'e1'))
    mountHost()
    await tick(0)
    await tick()

    expect(outputUrls()).toEqual([
      '/api/playground/scripts/orders.ts/output?since=0',
      '/api/playground/scripts/orders.ts/output?since=3',
    ])
  })
})

describe('entries', () => {
  it('count the lines with an error over all entries', async () => {
    write('orders.ts', line(3, 'x', 'e1', { level: 'error' }), line(4, 'y', 'e2', { level: 'error' }), line(5, 'z', 'e2'))
    const { output } = mountHost()
    await tick(0)

    expect(output.errors.value).toBe(2)
  })

  it('cut the lines and say what is hidden', async () => {
    write('orders.ts', ...Array.from({ length: 28 }, (_, i) => line(3 + i, `m${i}`, 'e1', { level: i === 19 ? 'error' : 'info' })))
    const { output } = mountHost()
    await tick(0)

    const entry = output.entries.value[0]
    expect(entry.cut).toMatchObject({ hidden: 22, expandable: true })

    output.toggle(entry.key)
    expect(output.entries.value[0].cut).toMatchObject({ hidden: 0, expandable: true })
  })

  it('keep at most 500, and forget the opened state of the others', async () => {
    write('orders.ts', ...Array.from({ length: 500 }, (_, i) => line(3 + i, `m${i}`, `e${i}`)))
    const { output } = mountHost()
    await tick(0)
    const oldest = output.entries.value[output.entries.value.length - 1]
    output.toggle(oldest.key)

    write('orders.ts', line(600, 'newest', 'new'))
    await tick()

    expect(output.entries.value).toHaveLength(500)
    expect(output.entries.value[0].eventId).toBe('new')
    expect(output.entries.value.some(e => e.key === oldest.key)).toBe(false)
    // nothing of it comes back with another entry
    expect(output.entries.value.every(e => !e.opened)).toBe(true)
  })

  it('forget the event of a dropped entry', async () => {
    write('orders.ts', ...Array.from({ length: 500 }, (_, i) => line(3 + i, `m${i}`, `e${i}`)))
    events.e0 = httpEvent('e0')
    const { output } = mountHost()
    await tick(0)

    write('orders.ts', line(600, 'newest', 'new'))
    await tick()
    write('orders.ts', line(601, 'again', 'e0'))
    await tick()

    expect(eventUrls().filter(u => u === '/api/events/e0')).toHaveLength(2)
    expect(output.entries.value[0].eventId).toBe('e0')
  })
})

describe('events of entries', () => {
  it('shows title, status and link of the event', async () => {
    events.e1 = httpEvent('e1')
    write('orders.ts', line(3, 'm', 'e1'))
    const { output } = mountHost()
    await tick(0)

    expect(output.entries.value[0]).toMatchObject({
      gone: false,
      event: { label: 'HTTP', title: 'GET /orders?id=e1', status: { text: '200' }, view: { route: 'httpRequest', params: { id: 'e1' } } },
    })
  })

  it('shows the lines without a title until the event is there', async () => {
    write('orders.ts', line(3, 'm', 'e1'))
    const { output } = mountHost()
    await tick(0)

    expect(output.entries.value[0]).toMatchObject({ event: undefined, gone: false })
  })

  it('asks again after a 404 and finds the event on the third try', async () => {
    write('orders.ts', line(3, 'm', 'e1'))
    const { output } = mountHost()
    await tick(0)
    await tick()
    expect(output.entries.value[0].event).toBeUndefined()

    events.e1 = httpEvent('e1')
    await tick()

    expect(eventUrls()).toHaveLength(3)
    expect(output.entries.value[0]).toMatchObject({ gone: false, event: { title: 'GET /orders?id=e1' } })
  })

  it('says the event is gone about 30 seconds after the last line of its entry', async () => {
    write('orders.ts', line(3, 'm', 'e1'))
    const { output } = mountHost()
    await tick(0)
    await tick(29_000)
    expect(output.entries.value[0].gone).toBe(false)

    await tick(2000)

    expect(output.entries.value[0]).toMatchObject({ gone: true, event: undefined })
  })

  it('counts the 30 seconds from the last line of the entry, not from the first', async () => {
    write('orders.ts', line(3, 'first', 'e1'))
    const { output } = mountHost()
    await tick(0)
    await tick(25_000)
    write('orders.ts', line(4, 'last', 'e1'))
    await tick()
    await tick(25_000)
    expect(output.entries.value[0].gone).toBe(false)

    await tick(6000)

    expect(output.entries.value[0].gone).toBe(true)
  })

  it('does not wait for an entry that is older than 30 seconds than the newest line, even if the browser has just read it', async () => {
    write('orders.ts', line(3, 'old', 'e1', { time: '2024-12-01T09:00:00Z' }), line(4, 'new', 'e2', { time: '2024-12-01T09:00:40Z' }))
    events.e2 = httpEvent('e2')
    const { output } = mountHost()
    await tick(0)

    expect(output.entries.value.map(e => [e.eventId, e.gone])).toEqual([['e2', false], ['e1', true], [undefined, false]])
  })

  it('does not ask again for an event that is gone or found', async () => {
    events.e1 = httpEvent('e1')
    write('orders.ts', line(3, 'old', 'e2', { time: '2024-11-01T10:00:00Z' }), line(4, 'm', 'e1'))
    mountHost()
    await tick(0)
    await tick(3000)

    expect(eventUrls().sort()).toEqual(['/api/events/e1', '/api/events/e2'])
  })

  it('loads an event once, also when several lines belong to it', async () => {
    events.e1 = httpEvent('e1')
    write('orders.ts', line(3, 'a', 'e1'), line(4, 'b', 'e1'))
    mountHost()
    await tick(0)
    write('orders.ts', line(5, 'c', 'e1'))
    await tick()

    expect(eventUrls()).toEqual(['/api/events/e1'])
  })

  it('tries again when the request fails, and never takes it for gone', async () => {
    events.e1 = httpEvent('e1')
    write('orders.ts', line(3, 'm', 'e1', { time: '2024-11-01T10:00:00Z' }), line(4, 'n', 'e2'))
    eventStatus.e1 = 503
    const { output } = mountHost()
    await tick(0)
    await tick(60_000)
    expect(output.entries.value.find(e => e.eventId === 'e1')).toMatchObject({ event: undefined, gone: false })

    delete eventStatus.e1
    await tick()

    expect(output.entries.value.find(e => e.eventId === 'e1')?.event?.title).toBe('GET /orders?id=e1')
  })

  it('tries again after a network error', async () => {
    events.e1 = httpEvent('e1')
    write('orders.ts', line(3, 'm', 'e1'))
    fetchStub.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/events/') && fetchStub.mock.calls.filter(c => c[0] === url).length === 1) {
        throw new TypeError('Failed to fetch')
      }
      return answer(url)
    })
    const { output } = mountHost()
    await tick(0)
    expect(output.entries.value[0].event).toBeUndefined()

    await tick()

    expect(output.entries.value[0].event?.label).toBe('HTTP')
  })

  it('keeps an event that was loaded, also when Mokapi does not have it anymore', async () => {
    events.e1 = httpEvent('e1')
    write('orders.ts', line(3, 'm', 'e1'))
    const { output } = mountHost()
    await tick(0)
    delete events.e1
    await tick(60_000)

    expect(output.entries.value[0]).toMatchObject({ gone: false, event: { label: 'HTTP' } })
  })

  it('has a title but no link for a rejected mail, and does not take it for gone', async () => {
    events.m1 = { id: 'm1', traits: { namespace: 'mail', name: 'Mail' }, data: { messageId: '', from: 'a@b.c', subject: '', error: 'no such user' } }
    write('orders.ts', line(3, 'm', 'm1'))
    const { output } = mountHost()
    await tick(0)
    await tick(60_000)

    const entry = output.entries.value[0]
    expect(entry).toMatchObject({ gone: false, event: { label: 'Mail', title: 'a@b.c', status: { text: 'Rejected' } } })
    expect(entry.event?.view).toBeUndefined()
  })

  it('does not request an event while the playground is disabled', async () => {
    write('orders.ts', line(3, 'm', 'e1'))
    enabled.value = false
    mountHost()
    await tick(3000)

    expect(eventUrls()).toEqual([])
  })
})

describe('markersOf', () => {
  it('marks the line of the load error', async () => {
    expect(module.markersOf({ message: 'unexpected token', line: 3, column: 7 })).toEqual([{ line: 3, column: 7, message: 'unexpected token' }])
  })

  it('has no column when the error has none', () => {
    expect(module.markersOf({ message: 'boom', line: 2, column: 0 })).toEqual([{ line: 2, column: undefined, message: 'boom' }])
  })

  it.each([
    { name: 'no error', error: undefined },
    { name: 'an error without a position', error: { message: 'boom', line: 0 } },
    { name: 'an error without a line', error: { message: 'boom' } },
  ])('has no marker for $name', ({ error }) => {
    expect(module.markersOf(error)).toEqual([])
  })
})

describe('formatLineTime', () => {
  it('shows the time with seconds', () => {
    expect(module.formatLineTime('2024-12-01T10:00:05Z')).toMatch(/^\d{2}:\d{2}:05$/)
  })
})
