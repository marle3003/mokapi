import { afterEach, describe, expect, it, vi } from 'vitest'
import { isRunShortcut, runShortcutLabel } from './playground-shortcut'

const key = (init: KeyboardEventInit) => new KeyboardEvent('keydown', init)

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the shortcut of Run', () => {
  it.each([{ ctrlKey: true }, { metaKey: true }])('is Enter with Ctrl or Cmd (%o)', (modifier) => {
    expect(isRunShortcut(key({ key: 'Enter', ...modifier }))).toBe(true)
  })

  it.each([
    ['Enter alone', { key: 'Enter' }],
    ['another key with Ctrl', { key: 'r', ctrlKey: true }],
    ['Enter with Ctrl and Shift', { key: 'Enter', ctrlKey: true, shiftKey: true }],
    ['Enter with Ctrl and Alt', { key: 'Enter', ctrlKey: true, altKey: true }],
  ])('is not %s', (_, init) => {
    expect(isRunShortcut(key(init))).toBe(false)
  })
})

describe('the label of the shortcut', () => {
  it('names Ctrl', () => {
    vi.stubGlobal('navigator', { platform: 'Win32' })
    expect(runShortcutLabel()).toBe('Ctrl Enter')
  })

  it('names Cmd on a Mac', () => {
    vi.stubGlobal('navigator', { platform: 'MacIntel' })
    expect(runShortcutLabel()).toBe('⌘ Enter')
  })
})
