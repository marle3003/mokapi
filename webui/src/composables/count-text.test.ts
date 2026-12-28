import { describe, expect, it } from 'vitest'
import { countOf } from './count-text'

describe('countOf', () => {
  it('uses the singular for one', () => {
    expect(countOf(1, 'path')).toBe('1 path')
  })

  it.each([0, 2])('uses the plural for %d', (count) => {
    expect(countOf(count, 'path')).toBe(`${count} paths`)
  })

  it('writes thousands with a separator', () => {
    expect(countOf(1200, 'event')).toBe('1,200 events')
  })

  it('takes the plural that is given', () => {
    expect(countOf(2, 'entry', 'entries')).toBe('2 entries')
  })
})
