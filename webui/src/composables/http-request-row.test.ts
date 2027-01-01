import { describe, expect, it } from 'vitest'
import { httpRequestRow, shortDuration, statusTone } from './http-request-row'

function event(data: Partial<HttpEventData> = {}, failure?: EventFailure): ServiceEvent {
  return {
    id: 'a',
    traits: { namespace: 'http' },
    time: '2026-02-14T09:12:04Z',
    failure,
    data: {
      request: { method: 'GET', url: 'http://localhost/v2/pet/10', contentType: '' },
      response: { statusCode: 200, size: 2, headers: {} },
      duration: 1,
      deprecated: false,
      actions: [],
      clientIP: '::1',
      ...data,
    },
  }
}

const request = (url: string) => ({ request: { method: 'GET', url, contentType: '' } })
const response = (statusCode: number, headers: HttpHeader = {}) => ({ response: { statusCode, size: 2, headers } })

describe('httpRequestRow', () => {
  it('splits the URL into path and query, without the host', () => {
    const row = httpRequestRow(event(request('http://localhost:8080/v2/pet/findByStatus?status=sold&limit=1')))

    expect(row.path).toBe('/v2/pet/findByStatus')
    expect(row.query).toBe('?status=sold&limit=1')
  })

  it('has no query for a URL without one', () => {
    expect(httpRequestRow(event()).query).toBe('')
  })

  it.each(['/v2/pet?x=1', 'not a url', ''])('shows a URL that cannot be parsed as it is: "%s"', url => {
    const row = httpRequestRow(event(request(url)))

    expect(row.path).toBe(url)
    expect(row.query).toBe('')
  })

  it('has the first violation as the reason of a request that failed its validation', () => {
    const failure = { status: '500 Internal Server Error', reason: 'read request body failed: 2 validation errors:\n\t- /name: ...' }

    const row = httpRequestRow(event({ validationErrors: [
      { location: 'request.body', path: '/name', message: 'invalid type' },
      { location: 'request.body', path: '/id', message: 'invalid type' },
    ] }, failure))

    expect(row.reason).toBe('/name: invalid type (+1 more)')
  })

  it('has no reason for a request without failure, also with a 4xx that a script set', () => {
    const row = httpRequestRow(event(response(400)))

    expect(row.reason).toBeUndefined()
    expect(row.reasonTone).toBeUndefined()
    expect(row.statusTone).toBe('warning')
  })

  it('shows the error of Mokapi as reason, in the tone of its status', () => {
    const row = httpRequestRow(event(response(404), { status: '404 Not Found', reason: 'no matching endpoint found' }))

    expect(row.reason).toBe('no matching endpoint found')
    expect(row.reasonTone).toBe('warning')
  })

  it('names a script error, which is an error also if the client got a 200', () => {
    const row = httpRequestRow(event(response(200), { status: 'Script error', reason: 'x is not defined' }))

    expect(row.reason).toBe('Script error: x is not defined')
    expect(row.reasonTone).toBe('error')
    expect(row.statusTone).toBeUndefined()
  })

  describe('flags', () => {
    it('has none for a plain request', () => {
      expect(httpRequestRow(event()).flags).toEqual([])
    })

    it('flags stream, override and deprecated in that order', () => {
      const row = httpRequestRow(event({
        ...response(200, { 'Content-Type': 'text/event-stream' }),
        override: { delay: 10 },
        deprecated: true,
      }))

      expect(row.flags).toEqual(['stream', 'override', 'deprecated'])
    })

    it('does not flag an override that was skipped', () => {
      expect(httpRequestRow(event({ override: { statusCode: 500, skipped: 'stream' } })).flags).toEqual([])
    })
  })

  it('has the short duration', () => {
    expect(httpRequestRow(event({ duration: 1204 })).duration).toBe('1.2 s')
  })
})

describe('statusTone', () => {
  it.each([
    [200, undefined], [204, undefined], [302, undefined], [399, undefined],
    [400, 'warning'], [404, 'warning'], [499, 'warning'],
    [500, 'error'], [503, 'error'],
  ])('%s is %s', (statusCode, tone) => {
    expect(statusTone(statusCode)).toBe(tone)
  })
})

describe('shortDuration', () => {
  it.each([
    [0, '0 ms'], [999, '999 ms'], [1000, '1.0 s'], [1204, '1.2 s'], [59999, '59.9 s'], [60000, '1 min'], [150000, '2 min'],
  ])('%s ms is %s', (duration, text) => {
    expect(shortDuration({ duration } as HttpEventData)).toBe(text)
  })

  it('is open for an open stream', () => {
    expect(shortDuration({ duration: 0, open: true } as HttpEventData)).toBe('open')
  })
})
