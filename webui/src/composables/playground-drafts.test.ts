import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { PlaygroundScript } from './playground-drafts'

const running = (name: string, source = 'export default 1'): PlaygroundScript => ({ name, source, status: 'running', run: 1 })

async function load(stop = vi.fn(async () => {})) {
  vi.resetModules()
  const module = await import('./playground-drafts')
  return { ...module, stop, drafts: module.usePlaygroundDrafts(stop) }
}

beforeEach(() => localStorage.clear())
afterEach(() => vi.unstubAllGlobals())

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
  it('creates a draft with the given source', async () => {
    const { drafts } = await load()
    expect(drafts.create('orders.ts', 'const a = 1')).toBeUndefined()
    expect(drafts.drafts.value).toEqual([{ name: 'orders.ts', source: 'const a = 1' }])
  })

  it('creates an empty draft by default', async () => {
    const { drafts } = await load()
    drafts.create('orders.js')
    expect(drafts.drafts.value[0].source).toBe('')
  })

  it('returns the reason and creates nothing for an invalid or duplicate name', async () => {
    const { drafts } = await load()
    drafts.create('orders.ts')
    expect(drafts.create('orders.ts')).toMatch(/already exists/)
    expect(drafts.create('bad name')).toBeDefined()
    expect(drafts.drafts.value).toHaveLength(1)
  })

  it('updates the source of a draft', async () => {
    const { drafts } = await load()
    drafts.create('orders.ts')
    drafts.update('orders.ts', 'new source')
    expect(drafts.drafts.value[0].source).toBe('new source')
  })

  it('keeps the drafts after a reload', async () => {
    const first = await load()
    first.drafts.create('orders.ts', 'const a = 1')
    await Promise.resolve()

    const second = await load()
    expect(second.drafts.drafts.value).toEqual([{ name: 'orders.ts', source: 'const a = 1' }])
  })

  describe('rename', () => {
    it('keeps the source under the new name', async () => {
      const { drafts } = await load()
      drafts.create('a.ts', 'x')
      expect(await drafts.rename('a.ts', 'b.js')).toBeUndefined()
      expect(drafts.drafts.value).toEqual([{ name: 'b.js', source: 'x' }])
    })

    it('rejects an invalid or taken name and keeps the draft', async () => {
      const { drafts, stop } = await load()
      drafts.create('a.ts')
      drafts.create('b.ts')
      expect(await drafts.rename('a.ts', 'b.ts')).toMatch(/already exists/)
      expect(await drafts.rename('a.ts', 'a.txt')).toBeDefined()
      expect(drafts.drafts.value.map(d => d.name)).toEqual(['a.ts', 'b.ts'])
      expect(stop).not.toHaveBeenCalled()
    })

    it('does nothing for the same name', async () => {
      const { drafts } = await load()
      drafts.create('a.ts')
      expect(await drafts.rename('a.ts', 'a.ts')).toBeUndefined()
      expect(drafts.drafts.value).toHaveLength(1)
    })

    it('stops a running script under the old name', async () => {
      const { drafts, stop } = await load()
      drafts.create('a.ts')
      drafts.sync([running('a.ts')])
      await drafts.rename('a.ts', 'b.ts')
      expect(stop).toHaveBeenCalledWith('a.ts')
    })

    it('does not stop a script that is not running', async () => {
      const { drafts, stop } = await load()
      drafts.create('a.ts')
      await drafts.rename('a.ts', 'b.ts')
      expect(stop).not.toHaveBeenCalled()
    })
  })

  describe('remove', () => {
    it('deletes the draft', async () => {
      const { drafts, stop } = await load()
      drafts.create('a.ts')
      await drafts.remove('a.ts')
      expect(drafts.drafts.value).toEqual([])
      expect(stop).not.toHaveBeenCalled()
    })

    it('stops a running script and deletes the draft', async () => {
      const { drafts, stop } = await load()
      drafts.create('a.ts')
      drafts.sync([running('a.ts')])
      await drafts.remove('a.ts')
      expect(stop).toHaveBeenCalledWith('a.ts')
      expect(drafts.drafts.value).toEqual([])
    })

    it('keeps the draft when stopping fails', async () => {
      const { drafts } = await load(vi.fn(async () => { throw new Error('forbidden') }))
      drafts.create('a.ts')
      drafts.sync([running('a.ts')])
      await expect(drafts.remove('a.ts')).rejects.toThrow('forbidden')
      expect(drafts.drafts.value).toHaveLength(1)
    })
  })
})

describe('status', () => {
  it('is stopped without a server entry', async () => {
    const { drafts } = await load()
    drafts.create('a.ts')
    expect(drafts.statusOf('a.ts')).toBe('stopped')
  })

  it('follows the server list', async () => {
    const { drafts } = await load()
    drafts.create('a.ts')
    drafts.create('b.ts')
    drafts.sync([running('a.ts'), { name: 'b.ts', source: '', status: 'error', run: 2, error: { message: 'boom', line: 2 } }])
    expect(drafts.statusOf('a.ts')).toBe('running')
    expect(drafts.statusOf('b.ts')).toBe('error')
    expect(drafts.errorOf('b.ts')).toEqual({ message: 'boom', line: 2 })
    expect(drafts.errorOf('a.ts')).toBeUndefined()
  })

  it('is stopped again when the entry disappears', async () => {
    const { drafts } = await load()
    drafts.create('a.ts')
    drafts.sync([running('a.ts')])
    drafts.sync([])
    expect(drafts.statusOf('a.ts')).toBe('stopped')
  })

  it('is not modified when the source equals the running one', async () => {
    const { drafts } = await load()
    drafts.create('a.ts', 'same')
    drafts.sync([running('a.ts', 'same')])
    expect(drafts.isModified('a.ts')).toBe(false)
  })

  it('is modified when the source differs from the running one', async () => {
    const { drafts } = await load()
    drafts.create('a.ts', 'same')
    drafts.sync([running('a.ts', 'same')])
    drafts.update('a.ts', 'same ')
    expect(drafts.isModified('a.ts')).toBe(true)
  })

  it('is not modified when nothing runs', async () => {
    const { drafts } = await load()
    drafts.create('a.ts', 'x')
    expect(drafts.isModified('a.ts')).toBe(false)
  })
})

describe('sync', () => {
  it('adopts a running script without a draft with the server source', async () => {
    const { drafts } = await load()
    drafts.sync([running('other.ts', 'from another tab')])
    expect(drafts.drafts.value).toEqual([{ name: 'other.ts', source: 'from another tab' }])
    expect(drafts.statusOf('other.ts')).toBe('running')
  })

  it('keeps the source of an existing draft', async () => {
    const { drafts } = await load()
    drafts.create('a.ts', 'mine')
    drafts.sync([running('a.ts', 'theirs')])
    expect(drafts.drafts.value).toEqual([{ name: 'a.ts', source: 'mine' }])
  })

  it('does not add a draft twice', async () => {
    const { drafts } = await load()
    drafts.sync([running('a.ts')])
    drafts.sync([running('a.ts')])
    expect(drafts.drafts.value).toHaveLength(1)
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
