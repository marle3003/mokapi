import { describe, expect, it } from 'vitest'
import {
  byteLength,
  evictionText,
  expandedContentType,
  formatOffset,
  hasStreamingOperations,
  oneLine,
} from './http-stream-events'
import { isStreamResponse, streamFormat } from '../../lib/http-stream'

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

describe('streamFormat', () => {
  it('names the format of each streaming media type', () => {
    expect(streamFormat('text/event-stream')).toBe('SSE')
    expect(streamFormat('application/jsonl')).toBe('JSONL')
    expect(streamFormat('application/json-seq')).toBe('JSON-seq')
  })

  it('shows application/x-ndjson as JSONL', () => {
    expect(streamFormat('application/x-ndjson')).toBe('JSONL')
  })

  it('ignores parameters and case', () => {
    expect(streamFormat('text/event-stream; charset=utf-8')).toBe('SSE')
    expect(streamFormat('Application/X-NDJSON')).toBe('JSONL')
  })

  it('is undefined for other media types and a missing one', () => {
    expect(streamFormat('application/json')).toBeUndefined()
    expect(streamFormat(undefined)).toBeUndefined()
  })
})

describe('isStreamResponse', () => {
  it('is true for a response with a streaming Content-Type, even without events', () => {
    expect(isStreamResponse({ response: { headers: { 'Content-Type': 'text/event-stream' } } })).toBe(true)
    expect(isStreamResponse({ response: { headers: { 'Content-Type': 'application/jsonl; charset=utf-8' } } })).toBe(true)
  })

  it('is false for other responses', () => {
    expect(isStreamResponse({ response: { headers: { 'Content-Type': 'application/json' } } })).toBe(false)
    expect(isStreamResponse({ response: { headers: {} } })).toBe(false)
  })

  it('is false without a response, like a webhook call to an unreachable receiver', () => {
    expect(isStreamResponse({})).toBe(false)
  })
})

describe('evictionText', () => {
  it('is empty while every sent event is kept', () => {
    expect(evictionText(3, 3)).toBeUndefined()
    expect(evictionText(0, 0)).toBeUndefined()
  })

  it('says how many of the oldest events are no longer kept', () => {
    expect(evictionText(1200, 1000)).toBe('1200 events sent, the oldest 200 are no longer kept')
  })

  it('uses the singular for one dropped event', () => {
    expect(evictionText(1001, 1000)).toBe('1001 events sent, the oldest 1 is no longer kept')
  })

  it('is empty when the count is unknown', () => {
    expect(evictionText(undefined, 2)).toBeUndefined()
  })
})

describe('hasStreamingOperations', () => {
  const service = (...operations: object[]) => ({ paths: [{ operations }] }) as unknown as HttpService

  it('is true when an operation has a streaming response', () => {
    expect(hasStreamingOperations(service({ method: 'get' }, { method: 'post', streaming: true }))).toBe(true)
  })

  it('is false when no operation streams', () => {
    expect(hasStreamingOperations(service({ method: 'get' }, { method: 'post', streaming: false }))).toBe(false)
  })

  it('is false without paths', () => {
    expect(hasStreamingOperations({} as HttpService)).toBe(false)
    expect(hasStreamingOperations(undefined)).toBe(false)
  })
})
