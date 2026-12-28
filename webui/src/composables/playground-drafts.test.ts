import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { PlaygroundScript } from './playground-drafts'

const running = (name: string, source = 'export default 1'): PlaygroundScript => ({ name, source, status: 'running', run: 1 })

// The server of the tests: `served` is what the list answers, a stop removes the script from it.
async function load(options: { stop?: (name: string) => Promise<void>, list?: () => Promise<PlaygroundScript[]> } = {}) {
  vi.resetModules()
  const module = await import('./playground-drafts')
  const served: { scripts: PlaygroundScript[] } = { scripts: [] }
  const calls = {
    list: vi.fn(options.list ?? (async () => served.scripts)),
    run: vi.fn(async () => {}),
    stop: vi.fn(options.stop ?? (async (name: string) => { served.scripts = served.scripts.filter(x => x.name !== name) })),
  }
  const store = () => module.usePlaygroundDrafts(calls)
  return { ...module, calls, served, store: store(), mountAgain: store }
}

// A list request whose answer the test gives later
function slowList() {
  let answer!: (scripts: PlaygroundScript[]) => void
  const list = vi.fn(() => new Promise<PlaygroundScript[]>(resolve => { answer = resolve }))
  return { list, answer: (scripts: PlaygroundScript[]) => answer(scripts) }
}

beforeEach(() => {
  localStorage.clear()
  vi.useFakeTimers()
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('playground script names', () => {
  it.each(['orders.js', 'orders.ts', 'My_orders-1.v2.ts', '.hidden.js'])('accepts %s', async (name) => {
    const { validateScriptName } = await load()
    expect(validateScriptName(name, [])).toBeUndefined()
  })

  it.each(['', 'orders', 'orders.py', 'my orders.js', 'a/b.js', 'orders.js.txt', 'ö.js'])('rejects "%s"', async (name) => {
    const { validateScriptName } = await load()
    expect(validateScriptName(name, [])).toBeDefined()
  })

  it('rejects a name that exists', async () => {
    const { validateScriptName } = await load()
    expect(validateScriptName('orders.ts', ['orders.ts'])).toMatch(/already exists/)
  })
})

describe('text of a load error', () => {
  it('starts with the line', async () => {
    const { describeScriptError } = await load()
    expect(describeScriptError({ message: 'unexpected "}"', line: 3, column: 0 })).toBe('Line 3: unexpected "}"')
  })

  it('is the message alone without a line', async () => {
    const { describeScriptError } = await load()
    expect(describeScriptError({ message: 'no default export' })).toBe('no default export')
  })
})

describe('unique script name', () => {
  it('keeps a free proposal', async () => {
    const { uniqueScriptName } = await load()
    expect(uniqueScriptName('orders.ts', ['sensors.ts'])).toBe('orders.ts')
  })

  it('numbers a taken proposal before the extension', async () => {
    const { uniqueScriptName } = await load()
    expect(uniqueScriptName('orders.ts', ['orders.ts', 'orders-2.ts'])).toBe('orders-3.ts')
  })
})

describe('drafts', () => {
  it('reads the drafts of an earlier version, a list of name and source', async () => {
    localStorage.setItem('playground-drafts', JSON.stringify([{ name: 'orders.ts', source: 'const a = 1' }, { name: 'b.js', source: '' }]))
    const { store } = await load()
    expect(store.scripts.value).toEqual([{ name: 'orders.ts', source: 'const a = 1' }, { name: 'b.js', source: '' }])
  })

  it('creates a draft with the given source', async () => {
    const { store } = await load()
    expect(store.create('orders.ts', 'const a = 1')).toBeUndefined()
    expect(store.scripts.value).toEqual([{ name: 'orders.ts', source: 'const a = 1' }])
  })

  it('creates an empty draft by default', async () => {
    const { store } = await load()
    store.create('orders.js')
    expect(store.scripts.value[0].source).toBe('')
  })

  it('returns the reason and creates nothing for an invalid or duplicate name', async () => {
    const { store } = await load()
    store.create('orders.ts')
    expect(store.create('orders.ts')).toMatch(/already exists/)
    expect(store.create('bad name')).toBeDefined()
    expect(store.scripts.value).toHaveLength(1)
  })

  it('updates the source of a draft', async () => {
    const { store } = await load()
    store.create('orders.ts')
    store.update('orders.ts', 'new source')
    expect(store.find('orders.ts')?.source).toBe('new source')
  })

  it('ignores an update of an unknown script', async () => {
    const { store } = await load()
    store.update('gone.ts', 'x')
    expect(store.scripts.value).toEqual([])
  })

  it('keeps the drafts in the storage in the format of today', async () => {
    const { store } = await load()
    store.create('orders.ts', 'const a = 1')
    await vi.advanceTimersByTimeAsync(0)
    expect(JSON.parse(localStorage.getItem('playground-drafts')!)).toEqual([{ name: 'orders.ts', source: 'const a = 1' }])
  })

  it('keeps the drafts after a reload', async () => {
    const first = await load()
    first.store.create('orders.ts', 'const a = 1')
    await vi.advanceTimersByTimeAsync(0)

    const second = await load()
    expect(second.store.scripts.value).toEqual([{ name: 'orders.ts', source: 'const a = 1' }])
  })
})

describe('scripts that run without a draft', () => {
  it('are shown after the drafts with the source of the server, but not stored', async () => {
    const { store, served } = await load()
    store.create('mine.ts', 'mine')
    served.scripts = [running('other.ts', 'from another tab')]
    await store.load()

    expect(store.scripts.value).toEqual([{ name: 'mine.ts', source: 'mine' }, { name: 'other.ts', source: 'from another tab' }])
    expect(store.statusOf('other.ts')).toBe('running')
    expect(localStorage.getItem('playground-drafts')).not.toContain('other.ts')
  })

  it('keep the source of an existing draft', async () => {
    const { store, served } = await load()
    store.create('a.ts', 'mine')
    served.scripts = [running('a.ts', 'theirs')]
    await store.load()
    expect(store.scripts.value).toEqual([{ name: 'a.ts', source: 'mine' }])
  })

  it('are stored when the user edits them', async () => {
    const { store, served } = await load()
    served.scripts = [running('other.ts', 'v1')]
    await store.load()

    store.update('other.ts', 'v2')
    expect(JSON.parse(localStorage.getItem('playground-drafts') ?? '[]')).toEqual([])
    await vi.advanceTimersByTimeAsync(0)

    expect(JSON.parse(localStorage.getItem('playground-drafts')!)).toEqual([{ name: 'other.ts', source: 'v2' }])
    served.scripts = []
    await store.load()
    expect(store.find('other.ts')).toEqual({ name: 'other.ts', source: 'v2' })
  })

  it('are stored when the user stops them here, as stopped', async () => {
    const { store, served, calls } = await load()
    served.scripts = [running('other.ts', 'v1')]
    await store.load()

    await store.stop('other.ts')

    expect(calls.stop).toHaveBeenCalledWith('other.ts')
    expect(store.find('other.ts')).toEqual({ name: 'other.ts', source: 'v1' })
    expect(store.statusOf('other.ts')).toBe('stopped')
  })

  it('are stored under the new name when the user renames them here', async () => {
    const { store, served, calls } = await load()
    served.scripts = [running('other.ts', 'v1')]
    await store.load()

    expect(await store.rename('other.ts', 'mine.ts')).toBeUndefined()

    expect(calls.stop).toHaveBeenCalledWith('other.ts')
    expect(store.scripts.value).toEqual([{ name: 'mine.ts', source: 'v1' }])
  })

  it('are gone when they are stopped elsewhere before the user touched them', async () => {
    const { store, served } = await load()
    served.scripts = [running('other.ts')]
    await store.load()
    served.scripts = []
    await store.load()

    expect(store.find('other.ts')).toBeUndefined()
  })

  it('count for names that are taken', async () => {
    const { store, served } = await load()
    served.scripts = [running('other.ts')]
    await store.load()
    expect(store.create('other.ts')).toMatch(/already exists/)
  })
})

describe('first list', () => {
  it('is not loaded before the first answer', async () => {
    const { store } = await load()
    expect(store.listed.value).toBe(false)
    await store.load()
    expect(store.listed.value).toBe(true)
  })

  it('stays loaded when the view is mounted again', async () => {
    const { store, mountAgain } = await load()
    await store.load()
    expect(mountAgain().listed.value).toBe(true)
  })

  it('passes a failed request on and stays not loaded', async () => {
    const { store } = await load({ list: async () => { throw new Error('offline') } })
    await expect(store.load()).rejects.toThrow('offline')
    expect(store.listed.value).toBe(false)
  })
})

describe('status', () => {
  it('is stopped without a server entry', async () => {
    const { store } = await load()
    store.create('a.ts')
    expect(store.statusOf('a.ts')).toBe('stopped')
  })

  it('follows the server list', async () => {
    const { store, served } = await load()
    store.create('a.ts')
    store.create('b.ts')
    served.scripts = [running('a.ts'), { name: 'b.ts', source: '', status: 'error', run: 2, error: { message: 'boom', line: 2 } }]
    await store.load()
    expect(store.statusOf('a.ts')).toBe('running')
    expect(store.statusOf('b.ts')).toBe('error')
    expect(store.errorOf('b.ts')).toEqual({ message: 'boom', line: 2 })
    expect(store.errorOf('a.ts')).toBeUndefined()
  })

  it('is stopped again when the entry disappears', async () => {
    const { store, served } = await load()
    store.create('a.ts')
    served.scripts = [running('a.ts')]
    await store.load()
    served.scripts = []
    await store.load()
    expect(store.statusOf('a.ts')).toBe('stopped')
  })

  it('is not changed when the source equals the running one', async () => {
    const { store, served } = await load()
    store.create('a.ts', 'same')
    served.scripts = [running('a.ts', 'same')]
    await store.load()
    expect(store.isChanged('a.ts')).toBe(false)
  })

  it('is changed when the source differs from the running one', async () => {
    const { store, served } = await load()
    store.create('a.ts', 'same')
    served.scripts = [running('a.ts', 'same')]
    await store.load()
    store.update('a.ts', 'same ')
    expect(store.isChanged('a.ts')).toBe(true)
  })

  it('is not changed when nothing runs', async () => {
    const { store } = await load()
    store.create('a.ts', 'x')
    expect(store.isChanged('a.ts')).toBe(false)
  })
})

describe('summaries', () => {
  it('give name, status and changed of each script, drafts first', async () => {
    const { store, served } = await load()
    store.create('a.ts', 'same')
    store.create('b.ts', 'x')
    served.scripts = [running('a.ts', 'same'), running('c.js')]
    await store.load()
    store.update('a.ts', 'same ')

    expect(store.summaries.value).toEqual([
      { name: 'a.ts', status: 'running', changed: true },
      { name: 'b.ts', status: 'stopped', changed: false },
      { name: 'c.js', status: 'running', changed: false },
    ])
  })

  it('give the reason of a failed script with its line', async () => {
    const { store, served } = await load()
    store.create('a.ts')
    store.create('b.ts')
    served.scripts = [
      { name: 'a.ts', source: '', status: 'error', run: 2, error: { message: 'boom', line: 2 } },
      { name: 'b.ts', source: '', status: 'error', run: 3, error: { message: 'no default export' } },
    ]
    await store.load()

    expect(store.summaries.value.map(s => s.reason)).toEqual(['Line 2: boom', 'no default export'])
  })
})

describe('run', () => {
  it('sends the source that is shown', async () => {
    const { store, calls } = await load()
    store.create('a.ts', 'x')
    await store.run('a.ts')
    expect(calls.run).toHaveBeenCalledWith('a.ts', 'x')
  })

  it('does nothing for an unknown script', async () => {
    const { store, calls } = await load()
    await store.run('gone.ts')
    expect(calls.run).not.toHaveBeenCalled()
  })

  it('passes a rejection on and the script stays as it was', async () => {
    const { store, calls } = await load()
    store.create('a.ts', 'x')
    calls.run.mockRejectedValue(new Error('the playground is disabled'))
    await expect(store.run('a.ts')).rejects.toThrow('the playground is disabled')
    expect(store.find('a.ts')).toEqual({ name: 'a.ts', source: 'x' })
  })
})

describe('rename', () => {
  it('keeps the source under the new name', async () => {
    const { store } = await load()
    store.create('a.ts', 'x')
    expect(await store.rename('a.ts', 'b.js')).toBeUndefined()
    expect(store.scripts.value).toEqual([{ name: 'b.js', source: 'x' }])
  })

  it('rejects an invalid or taken name and keeps the draft', async () => {
    const { store, calls } = await load()
    store.create('a.ts')
    store.create('b.ts')
    expect(await store.rename('a.ts', 'b.ts')).toMatch(/already exists/)
    expect(await store.rename('a.ts', 'a.txt')).toBeDefined()
    expect(store.scripts.value.map(d => d.name)).toEqual(['a.ts', 'b.ts'])
    expect(calls.stop).not.toHaveBeenCalled()
  })

  it('does nothing for the same name', async () => {
    const { store } = await load()
    store.create('a.ts')
    expect(await store.rename('a.ts', 'a.ts')).toBeUndefined()
    expect(store.scripts.value).toHaveLength(1)
  })

  it('stops a running script under the old name', async () => {
    const { store, served, calls } = await load()
    store.create('a.ts')
    served.scripts = [running('a.ts')]
    await store.load()
    await store.rename('a.ts', 'b.ts')
    expect(calls.stop).toHaveBeenCalledWith('a.ts')
    expect(store.statusOf('a.ts')).toBe('stopped')
  })

  it('does not stop a script that is not running', async () => {
    const { store, calls } = await load()
    store.create('a.ts')
    await store.rename('a.ts', 'b.ts')
    expect(calls.stop).not.toHaveBeenCalled()
  })

  it('keeps the name when stopping fails', async () => {
    const { store, served } = await load({ stop: async () => { throw new Error('forbidden') } })
    store.create('a.ts')
    served.scripts = [running('a.ts')]
    await store.load()
    await expect(store.rename('a.ts', 'b.ts')).rejects.toThrow('forbidden')
    expect(store.scripts.value.map(d => d.name)).toEqual(['a.ts'])
  })
})

describe('delete', () => {
  it('removes a draft without calling the server', async () => {
    const { store, calls } = await load()
    store.create('a.ts')
    await store.remove('a.ts')
    expect(store.scripts.value).toEqual([])
    expect(calls.stop).not.toHaveBeenCalled()
  })

  it('stops a running script and removes it', async () => {
    const { store, served, calls } = await load()
    store.create('a.ts')
    served.scripts = [running('a.ts')]
    await store.load()
    await store.remove('a.ts')
    expect(calls.stop).toHaveBeenCalledWith('a.ts')
    expect(store.scripts.value).toEqual([])
  })

  it('removes a script of another tab too', async () => {
    const { store, served } = await load()
    served.scripts = [running('other.ts')]
    await store.load()
    await store.remove('other.ts')
    expect(store.scripts.value).toEqual([])
  })

  it('keeps the script when stopping fails, and offers no undo', async () => {
    const { store, served } = await load({ stop: async () => { throw new Error('forbidden') } })
    store.create('a.ts')
    served.scripts = [running('a.ts')]
    await store.load()
    await expect(store.remove('a.ts')).rejects.toThrow('forbidden')
    expect(store.scripts.value).toHaveLength(1)
    expect(store.undoable.value).toBeUndefined()
  })

  it('ignores an unknown name', async () => {
    const { store } = await load()
    await store.remove('gone.ts')
    expect(store.undoable.value).toBeUndefined()
  })
})

describe('undo', () => {
  it('brings the script back with its source and its place in the list', async () => {
    const { store } = await load()
    store.create('a.ts', 'A')
    store.create('b.ts', 'B')
    store.create('c.ts', 'C')
    await store.remove('b.ts')
    expect(store.undoable.value).toBe('b.ts')

    expect(store.undo()).toBe('b.ts')

    expect(store.scripts.value).toEqual([{ name: 'a.ts', source: 'A' }, { name: 'b.ts', source: 'B' }, { name: 'c.ts', source: 'C' }])
    expect(store.undoable.value).toBeUndefined()
  })

  it('is possible for 8 seconds', async () => {
    const { store } = await load()
    store.create('a.ts')
    await store.remove('a.ts')

    await vi.advanceTimersByTimeAsync(7999)
    expect(store.undoable.value).toBe('a.ts')
    await vi.advanceTimersByTimeAsync(1)

    expect(store.undoable.value).toBeUndefined()
    expect(store.undo()).toBeUndefined()
    expect(store.scripts.value).toEqual([])
  })

  it('brings back a script that ran as stopped', async () => {
    const { store, served } = await load()
    store.create('a.ts', 'x')
    served.scripts = [running('a.ts', 'x')]
    await store.load()
    await store.remove('a.ts')

    store.undo()
    await store.load()

    expect(store.find('a.ts')).toEqual({ name: 'a.ts', source: 'x' })
    expect(store.statusOf('a.ts')).toBe('stopped')
  })

  it('brings back a script of another tab as a draft', async () => {
    const { store, served } = await load()
    served.scripts = [running('other.ts', 'v1')]
    await store.load()
    await store.remove('other.ts')
    served.scripts = []

    store.undo()

    expect(JSON.parse(localStorage.getItem('playground-drafts') ?? '[]')).toEqual([])
    await vi.advanceTimersByTimeAsync(0)
    expect(JSON.parse(localStorage.getItem('playground-drafts')!)).toEqual([{ name: 'other.ts', source: 'v1' }])
  })

  it('is over when a new script takes the name', async () => {
    const { store } = await load()
    store.create('a.ts', 'old')
    await store.remove('a.ts')

    store.create('a.ts', 'new')

    expect(store.undoable.value).toBeUndefined()
    expect(store.undo()).toBeUndefined()
    expect(store.find('a.ts')?.source).toBe('new')
  })

  it('is over when a rename takes the name', async () => {
    const { store } = await load()
    store.create('a.ts', 'old')
    store.create('b.ts', 'other')
    await store.remove('a.ts')

    await store.rename('b.ts', 'a.ts')

    expect(store.undoable.value).toBeUndefined()
  })

  it('does not replace a script that runs under the name by now', async () => {
    const { store, served } = await load()
    store.create('a.ts', 'old')
    await store.remove('a.ts')
    served.scripts = [running('a.ts', 'from another tab')]
    await store.load()

    expect(store.undo()).toBeUndefined()
    expect(store.find('a.ts')?.source).toBe('from another tab')
  })

  it('is over for the first script when a second one is deleted', async () => {
    const { store } = await load()
    store.create('a.ts', 'A')
    store.create('b.ts', 'B')
    await store.remove('a.ts')
    await store.remove('b.ts')

    expect(store.undoable.value).toBe('b.ts')
    expect(store.undo()).toBe('b.ts')
    expect(store.undo()).toBeUndefined()
    expect(store.scripts.value.map(d => d.name)).toEqual(['b.ts'])
  })

  it('the 8 seconds of the first delete do not end the undo of the second', async () => {
    const { store } = await load()
    store.create('a.ts')
    store.create('b.ts')
    await store.remove('a.ts')
    await vi.advanceTimersByTimeAsync(5000)
    await store.remove('b.ts')

    await vi.advanceTimersByTimeAsync(5000)

    expect(store.undoable.value).toBe('b.ts')
  })

  it('stays when the view is mounted again', async () => {
    const { store, mountAgain } = await load()
    store.create('a.ts', 'x')
    await store.remove('a.ts')

    const again = mountAgain()

    expect(again.undoable.value).toBe('a.ts')
    expect(again.undo()).toBe('a.ts')
    expect(store.find('a.ts')).toEqual({ name: 'a.ts', source: 'x' })
  })
})

describe('late answers of the list', () => {
  async function loadWithSlowList() {
    const slow = slowList()
    const context = await load({ list: slow.list })
    return { ...context, answer: slow.answer }
  }

  it('are taken when nothing changed', async () => {
    const { store, answer } = await loadWithSlowList()
    const loading = store.load()
    answer([running('other.ts')])
    await loading
    expect(store.statusOf('other.ts')).toBe('running')
  })

  it('are dropped after a delete, the script does not come back', async () => {
    const { store, served, answer } = await loadWithSlowList()
    store.create('a.ts')
    served.scripts = [running('a.ts')]
    const first = store.load()
    answer([running('a.ts')])
    await first
    expect(store.statusOf('a.ts')).toBe('running')

    const late = store.load()
    await store.remove('a.ts')
    answer([running('a.ts')])
    await late

    expect(store.find('a.ts')).toBeUndefined()
    expect(store.statusOf('a.ts')).toBe('stopped')
  })

  it('are dropped after a run', async () => {
    const { store, answer } = await loadWithSlowList()
    store.create('a.ts')
    const late = store.load()
    await store.run('a.ts')
    answer([running('a.ts', 'old')])
    await late
    expect(store.statusOf('a.ts')).toBe('stopped')
  })

  it('are dropped after a stop', async () => {
    const { store, served, answer } = await loadWithSlowList()
    store.create('a.ts')
    const first = store.load()
    answer([running('a.ts')])
    await first
    expect(served.scripts).toEqual([])

    const late = store.load()
    await store.stop('a.ts')
    answer([running('a.ts')])
    await late

    expect(store.statusOf('a.ts')).toBe('stopped')
  })

  it('are dropped after a rename', async () => {
    const { store, answer } = await loadWithSlowList()
    store.create('a.ts')
    const late = store.load()
    await store.rename('a.ts', 'b.ts')
    answer([running('a.ts')])
    await late
    expect(store.scripts.value.map(d => d.name)).toEqual(['b.ts'])
  })

  it('are dropped after an undo', async () => {
    const { store, answer } = await loadWithSlowList()
    store.create('a.ts')
    await store.remove('a.ts')
    const late = store.load()
    store.undo()
    answer([running('a.ts')])
    await late
    expect(store.statusOf('a.ts')).toBe('stopped')
  })

  it('are dropped when the run is still on its way', async () => {
    const { store, calls, answer } = await loadWithSlowList()
    store.create('a.ts')
    let finishRun!: () => void
    calls.run.mockImplementation(() => new Promise<void>(resolve => { finishRun = resolve }))
    const running$ = store.run('a.ts')
    const late = store.load()
    finishRun()
    await running$
    answer([running('a.ts', 'old')])
    await late
    expect(store.statusOf('a.ts')).toBe('stopped')
  })

  it('of a request made after the change are taken', async () => {
    const { store, answer } = await loadWithSlowList()
    store.create('a.ts')
    await store.run('a.ts')
    const next = store.load()
    answer([running('a.ts')])
    await next
    expect(store.statusOf('a.ts')).toBe('running')
  })

  it('do not make the view wait: the first answer that is dropped leaves the list not loaded', async () => {
    const { store, answer } = await loadWithSlowList()
    store.create('a.ts')
    const late = store.load()
    await store.run('a.ts')
    answer([])
    await late
    expect(store.listed.value).toBe(false)
  })
})

describe('what runs in Mokapi', () => {
  it('has the time of the load of the running script', async () => {
    const { store, served } = await load()
    served.scripts = [{ ...running('orders.ts'), loaded: '2024-12-01T10:00:00Z' }, running('b.ts')]
    await store.load()

    expect(store.loadedOf('orders.ts')).toBe('2024-12-01T10:00:00Z')
    expect(store.loadedOf('b.ts')).toBeUndefined()
    expect(store.loadedOf('gone.ts')).toBeUndefined()
  })
})

describe('discard changes', () => {
  it('puts the version that runs back into the script', async () => {
    const { store, served } = await load()
    store.create('orders.ts', 'my change')
    served.scripts = [running('orders.ts', 'what runs')]
    await store.load()
    expect(store.isChanged('orders.ts')).toBe(true)

    store.discard('orders.ts')

    expect(store.find('orders.ts')?.source).toBe('what runs')
    expect(store.isChanged('orders.ts')).toBe(false)
  })

  it('does nothing for a script that does not run', async () => {
    const { store } = await load()
    store.create('orders.ts', 'my change')

    store.discard('orders.ts')

    expect(store.find('orders.ts')?.source).toBe('my change')
  })
})

describe('reason of a rejected run', () => {
  it('is kept for the script it belongs to', async () => {
    const { store } = await load()

    store.reject('orders.ts', 'the source is larger than 1 MB')

    expect(store.rejectionOf('orders.ts')).toBe('the source is larger than 1 MB')
    expect(store.rejectionOf('sensors.js')).toBeUndefined()
  })

  it('stays when the view is mounted again', async () => {
    const { store, mountAgain } = await load()
    store.reject('orders.ts', 'forbidden')

    expect(mountAgain().rejectionOf('orders.ts')).toBe('forbidden')
  })

  it('is gone after Dismiss', async () => {
    const { store } = await load()
    store.reject('orders.ts', 'forbidden')

    store.dismiss('orders.ts')

    expect(store.rejectionOf('orders.ts')).toBeUndefined()
  })

  it('is replaced by the reason of the next one', async () => {
    const { store } = await load()
    store.reject('orders.ts', 'forbidden')

    store.reject('orders.ts', 'too large')

    expect(store.rejectionOf('orders.ts')).toBe('too large')
  })
})

describe('download', () => {
  it.each([
    ['orders.js', 'application/javascript'],
    ['orders.ts', 'application/typescript'],
  ])('names %s and types it %s', async (name, type) => {
    const { downloadOf } = await load()
    expect(downloadOf({ name, source: 'x' })).toEqual({ filename: name, contentType: type, content: 'x' })
  })
})
