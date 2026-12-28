import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from 'vitest'
import { computed, defineComponent, ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import type { PlaygroundLine } from './playground-api'
import type { PlaygroundScript } from './playground-drafts'
import { formatLineTime, markersOf, usePlaygroundOutput } from './playground-output'

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

const line = (seq: number, message = `line ${seq}`, eventId?: string): PlaygroundLine => ({ seq, run: 1, time: '2024-12-01T10:00:00Z', level: 'info', message, eventId })
const handled = (seq: number, eventId: string): PlaygroundLine => ({ ...line(seq, '', eventId), kind: 'handled' })
const running = (name: string): PlaygroundScript => ({ name, source: '', status: 'running', run: 1 })
const httpEvent = { id: 'e1', traits: { namespace: 'http' } }

// What the server answers: the output per script and the events by id
let outputs: Record<string, PlaygroundLine[]>
let events: Record<string, unknown>
let fetchStub: ReturnType<typeof vi.fn>

function answer(url: string): Response {
  const path = new URL(url, 'http://localhost')
  if (path.pathname === '/api/playground/scripts') {
    return json(Object.keys(outputs).map(running))
  }
  const output = /^\/api\/playground\/scripts\/([^/]+)\/output$/.exec(path.pathname)
  if (output) {
    const lines = outputs[output[1]]
    if (!lines) return json({ message: 'not running' }, 404)
    const since = Number(path.searchParams.get('since'))
    return json({ lines: lines.filter(l => l.seq > since), next: lines[lines.length - 1]?.seq ?? 0 })
  }
  const event = /^\/api\/events\/(.+)$/.exec(path.pathname)
  return event && events[event[1]] ? json(events[event[1]]) : json({ message: 'not found' }, 404)
}

const outputUrls = () => fetchStub.mock.calls.map(c => c[0] as string).filter(u => u.includes('/output'))

const eventUrls = () => fetchStub.mock.calls.map(c => c[0] as string).filter(u => u.startsWith('/api/events/'))

let host: VueWrapper
let selected = ref<string | undefined>('orders.ts')
let enabled = ref(true)
let onScripts: Mock<(scripts: PlaygroundScript[]) => void>
let output: ReturnType<typeof usePlaygroundOutput>

function mountHost() {
  host = mount(defineComponent({
    setup() {
      output = usePlaygroundOutput({ enabled: () => enabled.value, selected: () => selected.value, onScripts })
      return () => null
    }
  }))
}

let left = false
function leave() {
  if (!left) host.unmount()
  left = true
}

async function tick(ms = 1000) {
  await vi.advanceTimersByTimeAsync(ms)
}

beforeEach(() => {
  vi.useFakeTimers()
  left = false
  outputs = { 'orders.ts': [line(1), line(2)] }
  events = { e1: httpEvent }
  fetchStub = vi.fn(async (url: string) => answer(url))
  vi.stubGlobal('fetch', fetchStub)
  selected = ref('orders.ts')
  enabled = ref(true)
  onScripts = vi.fn<(scripts: PlaygroundScript[]) => void>()
})

afterEach(() => {
  leave()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('polling', () => {
  it('loads the list and the output of the selected script when it starts', async () => {
    mountHost()
    await tick(0)

    expect(onScripts).toHaveBeenCalledWith([running('orders.ts')])
    expect(output.lines.value.map(l => l.message)).toEqual(['line 1', 'line 2'])
  })

  it('notifies the view when lines arrive', async () => {
    let release!: () => void
    const gate = new Promise<void>(resolve => { release = resolve })
    fetchStub.mockImplementation(async (url: string) => {
      if (url.includes('/output')) await gate
      return answer(url)
    })
    mountHost()
    // like the template: read while the first answer is on its way
    const messages = computed(() => output.lines.value.map(l => l.message))
    await tick(0)
    expect(messages.value).toEqual([])

    release()
    await tick(0)

    expect(messages.value).toEqual(['line 1', 'line 2'])
  })

  it('asks for the lines after the last one every second', async () => {
    mountHost()
    await tick(0)
    outputs['orders.ts'].push(line(3))
    await tick()

    expect(outputUrls()).toEqual([
      '/api/playground/scripts/orders.ts/output?since=0',
      '/api/playground/scripts/orders.ts/output?since=2',
    ])
    expect(output.lines.value.map(l => l.seq)).toEqual([1, 2, 3])
  })

  it('does not request anything while the playground is disabled', async () => {
    enabled.value = false
    mountHost()
    await tick(3000)

    expect(fetchStub).not.toHaveBeenCalled()
  })

  it('loads only the list without a selected script', async () => {
    selected.value = undefined
    mountHost()
    await tick(0)

    expect(onScripts).toHaveBeenCalled()
    expect(outputUrls()).toEqual([])
    expect(output.lines.value).toEqual([])
  })

  it('stops when the view is left', async () => {
    mountHost()
    await tick(0)
    leave()
    fetchStub.mockClear()
    await tick(3000)

    expect(fetchStub).not.toHaveBeenCalled()
  })

  it('shows the lines of the script that is selected', async () => {
    outputs['payments.ts'] = [line(1, 'payment')]
    mountHost()
    await tick(0)
    selected.value = 'payments.ts'
    await tick(0)

    expect(output.lines.value.map(l => l.message)).toEqual(['payment'])

    selected.value = 'orders.ts'
    await tick(0)
    expect(output.lines.value.map(l => l.message)).toEqual(['line 1', 'line 2'])
  })

  it('keeps the lines of a script that is not running anymore', async () => {
    mountHost()
    await tick(0)
    delete outputs['orders.ts']
    await tick()

    expect(output.lines.value).toHaveLength(2)
  })

  it('appends the output of a script that runs again after a stop', async () => {
    mountHost()
    await tick(0)
    delete outputs['orders.ts']
    await tick()
    outputs['orders.ts'] = [line(1, 'after run')]
    await tick()

    expect(output.lines.value.map(l => l.message)).toEqual(['line 1', 'line 2', 'after run'])
  })

  it('does not stop polling after a network error', async () => {
    mountHost()
    await tick(0)
    fetchStub.mockRejectedValueOnce(new TypeError('Failed to fetch'))
    await tick()
    outputs['orders.ts'].push(line(3))
    await tick()

    expect(output.lines.value.map(l => l.seq)).toEqual([1, 2, 3])
  })
})

describe('handled lines', () => {
  it('are not shown', async () => {
    outputs['orders.ts'] = [line(1), handled(2, 'e1'), line(3)]
    mountHost()
    await tick(0)

    expect(output.lines.value.map(l => l.seq)).toEqual([1, 3])
  })

  it('do not load their event', async () => {
    outputs['orders.ts'] = [handled(1, 'e1')]
    mountHost()
    await tick(0)

    expect(eventUrls()).toEqual([])
    expect(output.eventOf('e1')).toBeUndefined()
  })

  it('are skipped by the next poll', async () => {
    outputs['orders.ts'] = [line(1), handled(2, 'e1')]
    mountHost()
    await tick(0)
    await tick()

    expect(outputUrls()).toEqual([
      '/api/playground/scripts/orders.ts/output?since=0',
      '/api/playground/scripts/orders.ts/output?since=2',
    ])
  })

  it('do not hide the lines of the loaded script', async () => {
    outputs['orders.ts'] = [{ ...line(1, 'orders.ts loaded'), kind: 'loaded' }, { ...line(2, 'boom'), kind: 'failed' }]
    mountHost()
    await tick(0)

    expect(output.lines.value.map(l => l.message)).toEqual(['orders.ts loaded', 'boom'])
  })
})

describe('clear', () => {
  it('empties the output and shows only new lines', async () => {
    mountHost()
    await tick(0)
    output.clear()

    expect(output.lines.value).toEqual([])

    outputs['orders.ts'].push(line(3))
    await tick()

    expect(output.lines.value.map(l => l.seq)).toEqual([3])
  })
})

describe('events of lines', () => {
  it('links the event of a line to its full view', async () => {
    outputs['orders.ts'] = [line(1, 'm', 'e1')]
    mountHost()
    await tick(0)

    expect(output.eventOf('e1')).toEqual({ state: 'found', view: { route: 'httpRequest', params: { id: 'e1' } } })
  })

  it('knows an event that is gone', async () => {
    outputs['orders.ts'] = [line(1, 'm', 'old')]
    mountHost()
    await tick(0)

    expect(output.eventOf('old')).toEqual({ state: 'gone' })
  })

  it('loads an event once', async () => {
    outputs['orders.ts'] = [line(1, 'a', 'e1'), line(2, 'b', 'e1')]
    mountHost()
    await tick(0)
    outputs['orders.ts'].push(line(3, 'c', 'e1'))
    await tick()

    expect(eventUrls()).toEqual(['/api/events/e1'])
  })

  it('tries again after a network error', async () => {
    outputs['orders.ts'] = [line(1, 'm', 'e1')]
    fetchStub.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/events/') && fetchStub.mock.calls.filter(c => c[0] === url).length === 1) {
        throw new TypeError('Failed to fetch')
      }
      return answer(url)
    })
    mountHost()
    await tick(0)
    expect(output.eventOf('e1')).toBeUndefined()

    outputs['orders.ts'].push(line(2))
    await tick()

    expect(output.eventOf('e1')?.state).toBe('found')
  })
})

describe('markersOf', () => {
  it('marks the line of the load error', () => {
    expect(markersOf({ message: 'unexpected token', line: 3, column: 7 })).toEqual([{ line: 3, column: 7, message: 'unexpected token' }])
  })

  it('has no column when the error has none', () => {
    expect(markersOf({ message: 'boom', line: 2, column: 0 })).toEqual([{ line: 2, column: undefined, message: 'boom' }])
  })

  it.each([
    { name: 'no error', error: undefined },
    { name: 'an error without a position', error: { message: 'boom', line: 0 } },
    { name: 'an error without a line', error: { message: 'boom' } },
  ])('has no marker for $name', ({ error }) => {
    expect(markersOf(error)).toEqual([])
  })
})

describe('formatLineTime', () => {
  it('shows the time with seconds', () => {
    expect(formatLineTime('2024-12-01T10:00:05Z')).toMatch(/^\d{2}:\d{2}:05$/)
  })
})
