import { describe, expect, it } from 'vitest'
import {
  byteLength,
  eventCountText,
  expandedContentType,
  formatOffset,
  hasSseColumns,
  hasStreamingOperations,
  isStreamCutOff,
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

describe('eventCountText', () => {
  const response = (size: number, body: string, events: number) =>
    ({ statusCode: 200, size, body, headers: {}, events: Array.from({ length: events }, (_, i) => ({ offset: i })) })

  it('is 0 for a stream without events', () => {
    expect(eventCountText({ statusCode: 200, size: 0, headers: {} })).toBe('0')
    expect(eventCountText(response(0, '', 0))).toBe('0')
  })

  it('is the number of events', () => {
    expect(eventCountText(response(3, 'abc', 4))).toBe('4')
  })

  it('gets a plus when the stream was cut off', () => {
    expect(eventCountText(response(1048900, 'abc', 128))).toBe('128+')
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
