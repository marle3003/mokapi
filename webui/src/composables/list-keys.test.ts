import { describe, expect, it } from 'vitest'
import { listKeyAction, stepIndex } from './list-keys'

function keyEvent(key: string, init: KeyboardEventInit = {}): KeyboardEvent {
  return new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init })
}

describe('listKeyAction', () => {
  it('maps up, down and Enter', () => {
    expect(listKeyAction(keyEvent('ArrowUp'))).toBe('previous')
    expect(listKeyAction(keyEvent('ArrowDown'))).toBe('next')
    expect(listKeyAction(keyEvent('Enter'))).toBe('open')
  })

  it('ignores other keys', () => {
    expect(listKeyAction(keyEvent('a'))).toBeUndefined()
    expect(listKeyAction(keyEvent('Escape'))).toBeUndefined()
    expect(listKeyAction(keyEvent('Tab'))).toBeUndefined()
  })

  it.each(['ctrlKey', 'metaKey', 'altKey', 'shiftKey'])('leaves a key with %s to the browser', (modifier) => {
    expect(listKeyAction(keyEvent('ArrowDown', { [modifier]: true }))).toBeUndefined()
    expect(listKeyAction(keyEvent('Enter', { [modifier]: true }))).toBeUndefined()
  })

  it('ignores a key while text is composed', () => {
    expect(listKeyAction(keyEvent('Enter', { isComposing: true }))).toBeUndefined()
  })

  it('ignores a key that something else already handled', () => {
    const event = keyEvent('ArrowDown')
    event.preventDefault()

    expect(listKeyAction(event)).toBeUndefined()
  })
})

describe('stepIndex', () => {
  it('moves to the next and the previous entry', () => {
    expect(stepIndex(5, 2, 'next')).toBe(3)
    expect(stepIndex(5, 2, 'previous')).toBe(1)
  })

  it('stops at both ends', () => {
    expect(stepIndex(5, 4, 'next')).toBe(4)
    expect(stepIndex(5, 0, 'previous')).toBe(0)
  })

  it('starts at the first entry when none has the focus', () => {
    expect(stepIndex(5, -1, 'next')).toBe(0)
    expect(stepIndex(5, -1, 'previous')).toBe(0)
  })

  it('has nowhere to go without entries', () => {
    expect(stepIndex(0, -1, 'next')).toBe(-1)
  })
})
