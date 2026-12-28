import { beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

// The position is kept in a module, a fresh import reads the localStorage again like a reload does
async function load() {
  vi.resetModules()
  return import('./split-pane')
}

beforeEach(() => {
  localStorage.clear()
})

describe('limits of the border', () => {
  it.each([[10, 25], [24.9, 25], [25, 25], [42, 42], [70, 70], [70.1, 70], [95, 70]])('puts %s % of the output at %s %', async (asked, kept) => {
    const { clampShare } = await load()
    expect(clampShare(asked)).toBe(kept)
  })
})

describe('arrow keys', () => {
  it('Left moves the border to the left, the output grows', async () => {
    const { shareAfterKey } = await load()
    expect(shareAfterKey(42, 'ArrowLeft')).toBe(45)
  })

  it('Right moves the border to the right, the output shrinks', async () => {
    const { shareAfterKey } = await load()
    expect(shareAfterKey(42, 'ArrowRight')).toBe(39)
  })

  it('stops at the limits', async () => {
    const { shareAfterKey } = await load()
    expect(shareAfterKey(69, 'ArrowLeft')).toBe(70)
    expect(shareAfterKey(26, 'ArrowRight')).toBe(25)
  })

  it('leaves other keys alone', async () => {
    const { shareAfterKey } = await load()
    expect(shareAfterKey(42, 'Enter')).toBeUndefined()
    expect(shareAfterKey(42, 'ArrowDown')).toBeUndefined()
  })
})

describe('mouse', () => {
  const room = { left: 100, width: 1000 }

  it('gives the output what is right of the pointer', async () => {
    const { shareAtPointer } = await load()
    expect(shareAtPointer(700, room)).toBe(40)
  })

  it('does not go beyond the limits', async () => {
    const { shareAtPointer } = await load()
    expect(shareAtPointer(90, room)).toBe(70)
    expect(shareAtPointer(1200, room)).toBe(25)
  })
})

describe('stored position', () => {
  it('is 42 % of the output until the user moves the border', async () => {
    const { useSplitShare } = await load()
    expect(useSplitShare().share.value).toBe(42)
  })

  it('is one value for all scripts, kept in the localStorage and read again after a reload', async () => {
    const first = await load()
    first.useSplitShare().set(55)
    await nextTick()

    expect(localStorage.getItem('playground-split')).toBe('55')
    const again = await load()
    expect(again.useSplitShare().share.value).toBe(55)
  })

  it('keeps the limits when it is set', async () => {
    const { useSplitShare } = await load()
    const split = useSplitShare()

    split.set(99)
    expect(split.share.value).toBe(70)
    split.set(1)
    expect(split.share.value).toBe(25)
  })

  it.each(['abc', '"wide"', 'null', '[40]', '10', '90', 'NaN', ''])('falls back to 42 % for the stored value "%s"', async (stored) => {
    localStorage.setItem('playground-split', stored)
    const { useSplitShare } = await load()
    expect(useSplitShare().share.value).toBe(42)
  })
})
