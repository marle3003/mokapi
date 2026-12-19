import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { localDay, recordDay, restoreHintState, shouldShow } from './github-star-hint'

const key = 'dashboard-github-star-hint'

describe('localDay', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('formats year, month and day with leading zeros', () => {
    expect(localDay(new Date(2026, 0, 5))).toBe('2026-01-05')
  })

  it('uses the local day, not the UTC day', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 10, 16, 23, 30))

    expect(localDay(new Date())).toBe('2026-11-16')
  })
})

describe('restoreHintState', () => {
  const empty = { days: [], dismissed: false }

  it('keeps valid data', () => {
    expect(restoreHintState({ days: ['2026-11-15', '2026-11-16'], dismissed: true }))
      .toEqual({ days: ['2026-11-15', '2026-11-16'], dismissed: true })
  })

  it.each([undefined, null, 'text', 42, true, [], ['2026-11-15']])('is empty for %j', (saved) => {
    expect(restoreHintState(saved)).toEqual(empty)
  })

  it('drops days that are not strings', () => {
    expect(restoreHintState({ days: ['2026-11-15', 3, null, {}], dismissed: false }))
      .toEqual({ days: ['2026-11-15'], dismissed: false })
  })

  it('is empty when days is not a list', () => {
    expect(restoreHintState({ days: '2026-11-15', dismissed: true })).toEqual({ days: [], dismissed: true })
  })

  it('treats a dismissed that is not true as not dismissed', () => {
    expect(restoreHintState({ days: [], dismissed: 'yes' })).toEqual(empty)
  })
})

describe('recordDay', () => {
  it('adds a new day', () => {
    expect(recordDay({ days: ['2026-11-15'], dismissed: false }, '2026-11-16'))
      .toEqual({ days: ['2026-11-15', '2026-11-16'], dismissed: false })
  })

  it('ignores a day that is already recorded', () => {
    const state = { days: ['2026-11-15'], dismissed: false }

    expect(recordDay(state, '2026-11-15')).toEqual(state)
  })

  it('stops growing at 3 days', () => {
    const state = { days: ['2026-11-14', '2026-11-15', '2026-11-16'], dismissed: false }

    expect(recordDay(state, '2026-11-17')).toEqual(state)
  })

  it('keeps dismissed', () => {
    expect(recordDay({ days: [], dismissed: true }, '2026-11-16').dismissed).toBe(true)
  })
})

describe('shouldShow', () => {
  it.each([0, 1, 2])('is false after %i days', (count) => {
    const days = ['2026-11-14', '2026-11-15'].slice(0, count)

    expect(shouldShow({ days, dismissed: false })).toBe(false)
  })

  it('is true from the 3rd day', () => {
    expect(shouldShow({ days: ['2026-11-14', '2026-11-15', '2026-11-16'], dismissed: false })).toBe(true)
  })

  it('is false when dismissed', () => {
    expect(shouldShow({ days: ['2026-11-14', '2026-11-15', '2026-11-16'], dismissed: true })).toBe(false)
  })
})

describe('useGithubStarHint', () => {
  // useLocalStorage keeps state in a module-level map, so every test gets a fresh module.
  async function load() {
    vi.resetModules()
    const { useGithubStarHint } = await import('./github-star-hint')
    return useGithubStarHint()
  }

  function storeDays(...days: string[]) {
    localStorage.setItem(key, JSON.stringify({ days, dismissed: false }))
  }

  beforeEach(() => {
    localStorage.clear()
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 10, 16, 12, 0))
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('is hidden without stored data', async () => {
    expect((await load()).visible.value).toBe(false)
  })

  it('records today once and saves it', async () => {
    const hint = await load()

    hint.record()
    hint.record()
    await nextTick()

    expect(JSON.parse(localStorage.getItem(key)!)).toEqual({ days: ['2026-11-16'], dismissed: false })
  })

  it('is hidden on the 2nd day', async () => {
    storeDays('2026-11-15')
    const hint = await load()

    hint.record()

    expect(hint.visible.value).toBe(false)
  })

  it('is shown on the 3rd day', async () => {
    storeDays('2026-11-14', '2026-11-15')
    const hint = await load()

    hint.record()

    expect(hint.visible.value).toBe(true)
  })

  it('does not count a reload on the same day', async () => {
    storeDays('2026-11-15', '2026-11-16')
    const hint = await load()

    hint.record()

    expect(hint.visible.value).toBe(false)
  })

  it('stays hidden for good after dismiss', async () => {
    storeDays('2026-11-14', '2026-11-15')
    const hint = await load()
    hint.record()

    hint.dismiss()
    await nextTick()

    expect(hint.visible.value).toBe(false)
    expect((await load()).visible.value).toBe(false)
    expect(JSON.parse(localStorage.getItem(key)!).dismissed).toBe(true)
  })

  it('is hidden when the stored value is not valid JSON', async () => {
    localStorage.setItem(key, '{broken')
    const hint = await load()

    hint.record()

    expect(hint.visible.value).toBe(false)
  })

  it('is hidden when the stored value has the wrong shape', async () => {
    localStorage.setItem(key, '"yes"')

    expect((await load()).visible.value).toBe(false)
  })

  it('is hidden and does not throw when the storage is blocked', async () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new DOMException('blocked', 'SecurityError') })
    const hint = await load()

    expect(() => { hint.record(); hint.dismiss() }).not.toThrow()
    expect(hint.visible.value).toBe(false)
  })
})
