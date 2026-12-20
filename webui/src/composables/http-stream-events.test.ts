import { describe, expect, it } from 'vitest'
import {
  byteLength,
  expandedContentType,
  formatOffset,
  hasSseColumns,
  isStreamCutOff,
  oneLine,
} from './http-stream-events'

describe('formatOffset', () => {
  it('prefixes the milliseconds with a plus sign', () => {
    expect(formatOffset(102)).toBe('+102 ms')
    expect(formatOffset(0)).toBe('+0 ms')
  })
})

describe('byteLength', () => {
  it('counts UTF-8 bytes, not characters', () => {
    expect(byteLength('abc')).toBe(3)
    expect(byteLength('äö€')).toBe(7)
  })
})

describe('isStreamCutOff', () => {
  it('is true when more bytes were sent than the body holds', () => {
    expect(isStreamCutOff(100, 'abc')).toBe(true)
  })

  it('is false when size equals the byte length of the body', () => {
    expect(isStreamCutOff(7, 'äö€')).toBe(false)
  })

  it('compares with an empty body when the body is missing', () => {
    expect(isStreamCutOff(5, undefined)).toBe(true)
    expect(isStreamCutOff(0, undefined)).toBe(false)
  })
})

describe('hasSseColumns', () => {
  it('is true when an event has an event name', () => {
    expect(hasSseColumns([{ offset: 0, data: 'a' }, { offset: 1, event: 'chunk' }])).toBe(true)
  })

  it('is true when an event has an id', () => {
    expect(hasSseColumns([{ offset: 0, id: '1' }])).toBe(true)
  })

  it('is false for events with offset and data only', () => {
    expect(hasSseColumns([{ offset: 0, data: '{}' }])).toBe(false)
  })

  it('does not count retry, which is only shown in the expanded row', () => {
    expect(hasSseColumns([{ offset: 0, retry: '3000' }])).toBe(false)
  })
})

describe('oneLine', () => {
  it('joins the lines of multi-line data with a space', () => {
    expect(oneLine('first\nsecond\n  third')).toBe('first second third')
  })

  it('returns an empty string for missing data', () => {
    expect(oneLine(undefined)).toBe('')
  })
})

describe('expandedContentType', () => {
  it('is JSON when data parses as JSON', () => {
    expect(expandedContentType('{"content":"Hello"}')).toBe('application/json')
    expect(expandedContentType('42')).toBe('application/json')
  })

  it('is plain text otherwise', () => {
    expect(expandedContentType('[DONE]')).toBe('text/plain')
    expect(expandedContentType(undefined)).toBe('text/plain')
  })
})
