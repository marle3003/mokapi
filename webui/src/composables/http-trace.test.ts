import { describe, expect, it } from 'vitest'
import type { DiffRow } from './line-diff'
import { bodyChangesText, changeText, handlerAction, handlerName, initialRequestTab, listedChanges, moreChangesText, responseDiffs, responseSentence, traceRowNumber, traceRows, traceStepError, traceStepParts, traceStepTitle, unchangedHandlersText, unlistedChanges } from './http-trace'

describe('traceStepTitle', () => {
  it.each([
    ['operation', 'Operation'],
    ['request', 'Request'],
    ['status', 'Status'],
    ['contentType', 'Content type'],
    ['data', 'Data'],
    ['handler', 'Handler'],
    ['override', 'Override'],
    ['response', 'Response'],
  ] as const)('names %s', (kind, title) => {
    expect(traceStepTitle({ kind } as HttpTraceStep)).toBe(title)
  })
})

describe('traceStepParts', () => {
  const parts = (step: HttpTraceStep) => traceStepParts(step)

  it('names the operationId of an operation', () => {
    expect(parts({ kind: 'operation', method: 'GET', path: '/pets/{petId}', operationId: 'getPetById' })).toEqual(['operationId getPetById'])
    expect(parts({ kind: 'operation', method: 'GET', path: '/pets/{petId}' })).toEqual([])
  })

  describe('request', () => {
    const param = (type: string, name: string, raw: string): HttpEventParameter => ({ type, name, raw, value: raw })

    it('says a request is valid, a failing request has only its error', () => {
      expect(traceStepParts({ kind: 'request' })).toEqual(['valid'])
      expect(traceStepParts({ kind: 'request', error: 'parameter petId' }, { method: 'GET', url: '', contentType: '' })).toEqual([])
    })

    it('shows path and query as "-" and no body for a request without any', () => {
      expect(traceStepParts({ kind: 'request' }, { method: 'GET', url: '', contentType: '' })).toEqual(['valid', 'path -', 'query -', 'body -'])
    })

    it('shows the values of path and query parameters', () => {
      const request = { method: 'GET', url: '', contentType: '', parameters: [param('path', 'petId', '12'), param('query', 'limit', '5'), param('query', 'sort', 'asc')] }
      expect(traceStepParts({ kind: 'request' }, request)).toEqual(['valid', 'path petId=12', 'query limit=5, sort=asc', 'body -'])
    })

    it('counts header and cookie parameters only when there are some, without their names or values', () => {
      const request = { method: 'GET', url: '', contentType: '', parameters: [param('header', 'Accept', 'a/b'), param('header', 'X-Trace', 'secret'), param('cookie', 'session', 'x')] }
      expect(traceStepParts({ kind: 'request' }, request)).toEqual(['valid', 'path -', 'query -', '2 headers', '1 cookie', 'body -'])
    })

    it('cuts a long value', () => {
      const request = { method: 'GET', url: '', contentType: '', parameters: [param('query', 'q', 'x'.repeat(50))] }
      expect(traceStepParts({ kind: 'request' }, request)[2]).toBe(`query q=${'x'.repeat(30)}…`)
    })

    it('names the content type of the body instead of showing it', () => {
      expect(traceStepParts({ kind: 'request' }, { method: 'POST', url: '', contentType: 'application/json', body: '{"a":1}' })).toEqual(['valid', 'path -', 'query -', 'body application/json'])
      expect(traceStepParts({ kind: 'request' }, { method: 'POST', url: '', contentType: '', body: 'x' })[3]).toBe('body yes')
    })
  })

  it('names the reason of the status', () => {
    expect(parts({ kind: 'status', statusCode: 200, reason: 'firstSuccess' })).toEqual(['200', 'first 2xx response in the spec'])
    expect(parts({ kind: 'status', statusCode: 404, reason: 'default' })).toEqual(['404', 'no 2xx response in the spec, using default'])
  })

  it('has no parts for a status that could not be chosen', () => {
    expect(parts({ kind: 'status', statusCode: 0, reason: 'default', error: 'no response' })).toEqual([])
  })

  it.each([
    [{ reason: 'accept', accept: 'application/json', matched: 'application/json' }, 'Accept "application/json", matched "application/json"'],
    [{ reason: 'wildcard', accept: '*/*', matched: 'application/*' }, 'Accept "*/*", random type for "application/*"'],
    [{ reason: 'noAccept' }, 'no Accept header'],
  ] as const)('names the reason of the content type %j', (step, text) => {
    expect(parts({ kind: 'contentType', contentType: 'application/json', ...step })).toEqual(['application/json', text])
  })

  it.each([
    [{ source: 'examples', example: 'dog', examples: 3 }, ['example "dog" (random, 1 of 3)']],
    [{ source: 'examples' }, ['example']],
    [{ source: 'example' }, ['example']],
    [{ source: 'schema' }, ['generated from schema']],
    [{ source: 'none' }, ['no content defined']],
    [{ source: 'schema', items: 3 }, ['generated from schema', '3 items']],
    [{ source: 'examples', example: 'a', examples: 2, items: 1 }, ['example "a" (random, 1 of 2)', '1 item']],
  ] as const)('names the source of the data %j', (step, expected) => {
    expect(parts({ kind: 'data', ...step })).toEqual(expected)
  })

  describe('handler', () => {
    it('names file, name and duration', () => {
      expect(parts({ kind: 'handler', tags: { file: 'pets.js', name: 'getPet' }, duration: 3, changes: [{ path: 'statusCode', kind: 'changed', old: '200', new: '404' }] }))
        .toEqual(['pets.js · "getPet"', '3 ms'])
    })

    it('says "no changes" for a handler that changed nothing, a missing duration is 0 ms', () => {
      expect(parts({ kind: 'handler', tags: { file: 'audit.js' } })).toEqual(['audit.js', '0 ms', 'no changes'])
    })

    it('says "stopped propagation"', () => {
      expect(parts({ kind: 'handler', tags: { file: 'a.js' }, stoppedPropagation: true, moreChanges: 2 })).toEqual(['a.js', '0 ms', 'stopped propagation'])
    })

    it('says a handler started a stream, which is not "no changes"', () => {
      expect(parts({ kind: 'handler', tags: { file: 'a.js' }, startedStream: true })).toEqual(['a.js', '0 ms', 'started a stream'])
    })

    it('has no name for a handler without tags', () => {
      expect(handlerName({ kind: 'handler' })).toBe('')
      expect(parts({ kind: 'handler' })).toEqual(['0 ms', 'no changes'])
    })

    it('names a script by its file name and leaves out a name that repeats the file', () => {
      const file = 'file:///home/me/mocks/petstore.ts'
      expect(handlerName({ kind: 'handler', tags: { file, name: file } })).toBe('petstore.ts')
      expect(handlerName({ kind: 'handler', tags: { file: 'C:\\mocks\\pets.js' } })).toBe('pets.js')
    })

    it('names only the name tag when there is no file', () => {
      expect(handlerName({ kind: 'handler', tags: { name: 'getPet' } })).toBe('"getPet"')
    })

    it('names a playground script by its URL, it has no directory', () => {
      expect(handlerName({ kind: 'handler', tags: { file: 'playground:///orders.ts', name: 'getPet' } })).toBe('playground:/orders.ts · "getPet"')
    })
  })

  describe('override', () => {
    const changes: HttpTraceChange[] = [{ path: 'statusCode', kind: 'changed', old: '200', new: '503' }]

    it('names status and delay', () => {
      expect(parts({ kind: 'override', statusCode: 503, delay: 2000, changes })).toEqual(['503 after 2000 ms'])
      expect(parts({ kind: 'override', statusCode: 503, changes })).toEqual(['503'])
    })

    it('says "no changes" for a delay that changed nothing', () => {
      expect(parts({ kind: 'override', delay: 2000 })).toEqual(['after 2000 ms', 'no changes'])
    })

    it('does not say "no changes" when only more changes exist', () => {
      expect(parts({ kind: 'override', statusCode: 503, moreChanges: 4 })).toEqual(['503'])
    })

    it('says the override was not applied after a stream, which is not "no changes"', () => {
      expect(parts({ kind: 'override', statusCode: 503, delay: 2000, skipped: 'stream' })).toEqual(['not applied: a handler started a stream'])
    })

    it('says when the request ended during the delay', () => {
      expect(parts({ kind: 'override', statusCode: 503, delay: 2000, elapsed: 800, changes })).toEqual(['503', 'request ended after 800 of 2000 ms'])
      expect(parts({ kind: 'override', delay: 2000, elapsed: 0 })).toEqual(['request ended after 0 of 2000 ms', 'no changes'])
    })

    it('names a failed override without "no changes", the failure is shown by traceStepError', () => {
      const step: HttpTraceOverrideStep = { kind: 'override', statusCode: 599, error: 'status code 599 is not defined' }

      expect(parts(step)).toEqual(['599'])
      expect(traceStepError(step)).toBe('status code 599 is not defined')
    })
  })

  describe('response', () => {
    it('names the spec response and the sources of content type and body', () => {
      expect(parts({ kind: 'response', response: '404', contentTypeSource: 'header', bodySource: 'data' }))
        .toEqual(['spec response "404"', 'content type from Content-Type header', 'body from data'])
      expect(parts({ kind: 'response', response: '4XX', contentTypeSource: 'negotiated', bodySource: 'body' }))
        .toEqual(['spec response "4XX"', 'content type negotiated', 'body set by script'])
      expect(parts({ kind: 'response', response: 'default', bodySource: 'stream' })).toEqual(['spec response "default"', 'body is a stream'])
      expect(parts({ kind: 'response', response: '200', bodySource: 'none' })).toEqual(['spec response "200"', 'no body'])
    })

    it('has no parts for a response that failed before one was chosen', () => {
      expect(parts({ kind: 'response', error: 'no response defined for status 418' })).toEqual([])
    })
  })
})

describe('traceStepError', () => {
  it('is empty for a step that did not fail', () => {
    expect(traceStepError({ kind: 'request' })).toBeUndefined()
  })

  it('says a request is invalid', () => {
    expect(traceStepError({ kind: 'request', error: 'parameter petId: expected integer' })).toBe('invalid: parameter petId: expected integer')
  })

  const violation: ValidationError = { location: 'request.body', path: '', keyword: 'required', message: 'required properties are missing: name' }

  it('only says how many validation errors there are', () => {
    const data = { validationErrors: [violation, violation] } as HttpEventData

    expect(traceStepError({ kind: 'request', error: 'read request body failed: ...' }, data)).toBe('invalid: 2 validation errors')
    expect(traceStepError({ kind: 'response', error: 'encoding data failed: ...' }, data)).toBe('2 validation errors')
  })

  it('says the message of an error without a position', () => {
    const data = { validationErrors: [{ location: 'request.body', message: 'unexpected end of JSON input' }] } as HttpEventData

    expect(traceStepError({ kind: 'request', error: 'read request body failed: ...' }, data)).toBe('invalid: unexpected end of JSON input')
  })

  it('is the message of any other step', () => {
    expect(traceStepError({ kind: 'response', error: 'no response defined for status 418' })).toBe('no response defined for status 418')
  })
})

describe('changeText', () => {
  it.each([
    [{ path: 'statusCode', kind: 'changed', old: '200', new: '404' }, '200 → 404'],
    [{ path: 'headers.X-Id', kind: 'added', new: '"abc"' }, '+ "abc"'],
    [{ path: 'headers.X-Id', kind: 'removed', old: '"abc"' }, 'removed'],
    [{ path: 'data', kind: 'replaced' }, 'replaced'],
    [{ path: 'body', kind: 'set', new: '"x"' }, 'set "x"'],
  ] as const)('shows %j', (change, text) => {
    expect(changeText(change)).toBe(text)
  })

  it('counts the changes that are not listed', () => {
    expect(moreChangesText(12)).toBe('… and 12 more')
  })
})

describe('changes of a handler in a narrow view', () => {
  const handler = (changes: HttpTraceChange[], moreChanges?: number): HttpTraceHandlerStep => ({ kind: 'handler', changes, moreChanges })
  const change = (path: string, kind: HttpTraceChange['kind'] = 'changed'): HttpTraceChange => ({ path, kind })

  it('lists status code and header changes only', () => {
    const step = handler([change('statusCode'), change('headers.X-Id', 'added'), change('body', 'set'), change('data.id'), change('data')])

    expect(listedChanges(step).map(c => c.path)).toEqual(['statusCode', 'headers.X-Id'])
  })

  it('summarizes the changes of an override step like those of a handler', () => {
    const step: HttpTraceOverrideStep = { kind: 'override', statusCode: 503, changes: [change('statusCode'), change('headers.X-Id', 'added'), change('data.id')], moreChanges: 2 }

    expect(listedChanges(step).map(c => c.path)).toEqual(['statusCode', 'headers.X-Id'])
    expect(bodyChangesText(step)).toBe('data: 3 changes')
    expect(unlistedChanges(step)).toBe(0)
  })

  it('does not take a header named like data for a data change', () => {
    const step = handler([change('headers.data'), change('headers.dataset')])

    expect(listedChanges(step)).toHaveLength(2)
    expect(bodyChangesText(step)).toBeUndefined()
  })

  it.each([
    [[change('data.id')], 'data: 1 change'],
    [[change('data.id'), change('data.items[0].name', 'added')], 'data: 2 changes'],
    [[change('data', 'replaced')], 'data replaced'],
    [[change('data', 'set')], 'data: 1 change'],
    [[change('data["x-y"]')], 'data: 1 change'],
    [[change('body')], 'body changed'],
    [[change('body', 'removed')], 'body changed'],
    [[change('body', 'set')], 'body set'],
    [[change('statusCode'), change('body', 'set'), change('data.id'), change('data.name')], 'body set, data: 2 changes'],
    [[change('statusCode'), change('headers.X-Id', 'added')], undefined],
  ] as [HttpTraceChange[], string | undefined][])('summarizes %j as "%s"', (changes, text) => {
    expect(bodyChangesText(handler(changes))).toBe(text)
  })

  it('counts the changes that are not listed as data changes when the list ends with data', () => {
    const step = handler([change('statusCode'), change('data.a'), change('data.b')], 14)

    expect(bodyChangesText(step)).toBe('data: 16 changes')
    expect(unlistedChanges(step)).toBe(0)
  })

  it('keeps the changes that are not listed when the list does not end with data', () => {
    const step = handler([change('headers.X-1', 'added'), change('headers.X-2', 'added')], 3)

    expect(bodyChangesText(step)).toBeUndefined()
    expect(unlistedChanges(step)).toBe(3)
  })
})

describe('responseDiffs', () => {
  const response = (statusCode: number, data: unknown, headers: object = {}) => JSON.stringify({ statusCode, headers, body: '', data, schema: { type: 'object' }, context: {} })
  const action = (after: string): Action => ({ tags: { event: 'http' }, parameters: ['{}', after], logs: [] } as unknown as Action)
  const changed: HttpTraceChange[] = [{ path: 'data.name', kind: 'changed' }]
  const first = (actionIndex?: number, changes: HttpTraceChange[] = changed, before?: string): HttpTraceHandlerStep => ({ kind: 'handler', action: actionIndex, changes, before })
  const texts = (rows: ReturnType<typeof responseDiffs> extends Map<number, infer R> ? R : never) => rows.map(r => r.kind === 'skipped' ? `skip ${r.count}` : `${{ same: ' ', added: '+', removed: '-' }[r.kind]}${r.text}`)

  it('compares the response before the first handler with the response of its action', () => {
    const trace: HttpTraceStep[] = [{ kind: 'status', statusCode: 200, reason: 'firstSuccess' }, first(0, changed, response(200, { name: 'Rex' }))]

    const diffs = responseDiffs(trace, [action(response(200, { name: 'Bob' }))])

    expect([...diffs.keys()]).toEqual([1])
    expect(texts(diffs.get(1)!)).toEqual([
      ' {',
      '   "statusCode": 200,',
      '   "headers": {},',
      '   "data": {',
      '-    "name": "Rex"',
      '+    "name": "Bob"',
      '   }',
      ' }',
    ])
  })

  it('compares with the response after the previous handler that has an action', () => {
    const trace: HttpTraceStep[] = [
      first(0, changed, response(200, { name: 'Rex' })),
      { kind: 'handler' },
      first(1, [{ path: 'statusCode', kind: 'changed' }]),
    ]

    const diffs = responseDiffs(trace, [action(response(200, { name: 'Bob' })), action(response(404, { name: 'Bob' }))])

    expect([...diffs.keys()]).toEqual([0, 2])
    const second = texts(diffs.get(2)!)
    expect(second).toContain('-  "statusCode": 200,')
    expect(second).toContain('+  "statusCode": 404,')
    // the name changed in the first handler, not in the second
    expect(second).toContain('     "name": "Bob"')
  })

  it('shows only headers, status code, body and data of the response', () => {
    const trace: HttpTraceStep[] = [first(0, changed, response(200, { name: 'Rex' }))]

    const rows = responseDiffs(trace, [action(response(200, { name: 'Bob' }, { 'X-Id': 'a' }))]).get(0)!

    const lines = texts(rows).join('\n')
    expect(lines).toContain('"X-Id": "a"')
    expect(lines).not.toContain('schema')
    expect(lines).not.toContain('context')
  })

  it('has no diff for a handler without changes or without action', () => {
    const trace: HttpTraceStep[] = [
      first(0, [], response(200, { name: 'Rex' })),
      first(undefined, changed),
    ]

    expect(responseDiffs(trace, [action(response(200, { name: 'Rex' }))]).size).toBe(0)
  })

  it('has no diff when the response before the first handler is missing or not readable', () => {
    expect(responseDiffs([first(0)], [action(response(200, {}))]).size).toBe(0)
    expect(responseDiffs([first(0, changed, 'not json')], [action(response(200, {}))]).size).toBe(0)
  })

  it('shows a truncated body or data as its preview', () => {
    const truncated = { truncated: true, size: 3000, sha256: 'x', preview: '{"items":' }
    const trace: HttpTraceStep[] = [first(0, changed, response(200, truncated))]

    const rows = responseDiffs(trace, [action(response(404, truncated))]).get(0)!

    expect(texts(rows).join('\n')).toContain('{"items":…"')
  })

  it('collapses long unchanged parts', () => {
    const data = (name: string) => ({ a: 1, b: 2, c: 3, d: 4, e: 5, f: 6, g: 7, h: 8, name })
    const trace: HttpTraceStep[] = [first(0, changed, response(200, data('Rex')))]

    const rows = responseDiffs(trace, [action(response(200, data('Bob')))]).get(0)!

    expect(texts(rows).some(l => l.startsWith('skip '))).toBe(true)
  })
})

describe('responseDiffs of an override step', () => {
  const response = (statusCode: number, data: unknown = { name: 'Bob' }) => JSON.stringify({ statusCode, headers: {}, body: '', data, schema: { type: 'object' }, context: {} })
  const action = (after: string): Action => ({ tags: { event: 'http' }, parameters: ['{}', after], logs: [] } as unknown as Action)
  const handler: HttpTraceHandlerStep = { kind: 'handler', action: 0, changes: [{ path: 'data.name', kind: 'changed' }], before: response(200, { name: 'Rex' }) }
  const lines = (rows: DiffRow[] | undefined) => (rows ?? []).map(r => r.kind === 'skipped' ? `skip ${r.count}` : `${{ same: ' ', added: '+', removed: '-' }[r.kind]}${r.text}`)

  it('compares the stored snapshots, also without handlers', () => {
    const override: HttpTraceOverrideStep = { kind: 'override', statusCode: 503, changes: [{ path: 'statusCode', kind: 'changed' }], before: response(200), after: response(503) }

    const diffs = responseDiffs([override], [])

    expect(lines(diffs.get(0))).toContain('-  "statusCode": 200,')
    expect(lines(diffs.get(0))).toContain('+  "statusCode": 503,')
  })

  it('leaves the diff of a handler as it is', () => {
    const override: HttpTraceOverrideStep = { kind: 'override', statusCode: 503, changes: [{ path: 'statusCode', kind: 'changed' }], before: response(200), after: response(503) }

    const diffs = responseDiffs([handler, override], [action(response(200))])

    expect([...diffs.keys()]).toEqual([0, 1])
    expect(lines(diffs.get(0))).toContain('-    "name": "Rex"')
    expect(lines(diffs.get(0))).toContain('+    "name": "Bob"')
  })

  it('has no diff for an override step without changes or without snapshots', () => {
    expect(responseDiffs([{ kind: 'override', delay: 100 }], []).size).toBe(0)
    expect(responseDiffs([{ kind: 'override', statusCode: 503, changes: [{ path: 'statusCode', kind: 'changed' }] }], []).size).toBe(0)
    expect(responseDiffs([{ kind: 'override', moreChanges: 1, before: 'not json', after: response(503) }], []).size).toBe(0)
  })
})

describe('traceRows', () => {
  const idle: HttpTraceHandlerStep = { kind: 'handler', tags: { file: 'a.js' } }
  const status: HttpTraceStep = { kind: 'status', statusCode: 200, reason: 'firstSuccess' }
  const action = (extra: Partial<Action> = {}): Action => ({ duration: 0, tags: {}, parameters: [], logs: [], ...extra })
  const kinds = (rows: ReturnType<typeof traceRows>) => rows.map(r => r.kind === 'step' ? `step ${r.index}` : `group ${r.steps.map(s => s.index).join(',')}`)

  it('groups two consecutive handlers without changes', () => {
    expect(kinds(traceRows([status, idle, idle], []))).toEqual(['step 0', 'group 1,2'])
  })

  it('keeps a single handler without changes as a step row', () => {
    expect(kinds(traceRows([status, idle, status], []))).toEqual(['step 0', 'step 1', 'step 2'])
  })

  it('never groups steps other than handlers', () => {
    expect(kinds(traceRows([status, status, status], []))).toEqual(['step 0', 'step 1', 'step 2'])
  })

  it.each([
    ['changes', { ...idle, changes: [{ path: 'statusCode', kind: 'changed' }] } as HttpTraceHandlerStep],
    ['more changes only', { ...idle, moreChanges: 3 }],
    ['a started stream', { ...idle, startedStream: true }],
    ['stopped propagation', { ...idle, stoppedPropagation: true }],
    ['an error', { ...idle, error: 'boom' }],
    ['a log', { ...idle, action: 0 }, [action({ logs: [{ level: 'info', message: 'hi' }] })]],
    ['an error in the action', { ...idle, action: 0 }, [action({ error: { message: 'boom' } })]],
  ] as [string, HttpTraceHandlerStep, Action[]?][])('splits a run at a handler with %s', (_, other, actions = []) => {
    expect(kinds(traceRows([idle, idle, other, idle, idle], actions))).toEqual(['group 0,1', 'step 2', 'group 3,4'])
  })

  it('groups a tracked handler without logs', () => {
    const tracked: HttpTraceHandlerStep = { ...idle, action: 0 }
    expect(kinds(traceRows([tracked, tracked], [action()]))).toEqual(['group 0,1'])
  })

  it('never groups an override step and ends a run before it', () => {
    const override: HttpTraceStep = { kind: 'override', delay: 100 }

    expect(kinds(traceRows([idle, idle, override, idle, idle], []))).toEqual(['group 0,1', 'step 2', 'group 3,4'])
    expect(kinds(traceRows([idle, override, override], []))).toEqual(['step 0', 'step 1', 'step 2'])
  })

  it('keeps the positions in the trace as step indexes', () => {
    const rows = traceRows([status, idle, idle, status, idle, idle, idle], [])

    expect(rows.map(r => traceRowNumber(r))).toEqual(['1', '2-3', '4', '5-7'])
  })
})

describe('traceRowNumber', () => {
  it('is the step number of a step and the range of a group', () => {
    const step = (index: number) => ({ kind: 'step', index, step: { kind: 'handler' } }) as const
    expect(traceRowNumber(step(5))).toBe('6')
    expect(traceRowNumber({ kind: 'unchangedHandlers', steps: [step(5), step(6), step(13)] })).toBe('6-14')
  })
})

describe('unchangedHandlersText', () => {
  it('counts the handlers', () => {
    expect(unchangedHandlersText(9)).toBe('9 without changes')
  })
})

describe('handlerAction', () => {
  const actions = [{ duration: 1 }, { duration: 2 }] as Action[]

  it('is the action of a handler step', () => {
    expect(handlerAction({ kind: 'handler', action: 1 }, actions)).toBe(actions[1])
  })

  it('is missing for a handler without action and for other steps', () => {
    expect(handlerAction({ kind: 'handler' }, actions)).toBeUndefined()
    expect(handlerAction({ kind: 'status', statusCode: 200, reason: 'firstSuccess' }, actions)).toBeUndefined()
  })
})

describe('responseSentence', () => {
  const pets = { file: '/scripts/petstore.ts' }
  const handler = (changes: HttpTraceChange[] = [], rest: Partial<HttpTraceHandlerStep> = {}): HttpTraceHandlerStep => ({ kind: 'handler', tags: pets, changes, ...rest })
  const statusChange: HttpTraceChange = { path: 'statusCode', kind: 'changed', old: '200', new: '400' }
  const dataChange: HttpTraceChange = { path: 'data.name', kind: 'changed', old: '"a"', new: '"b"' }
  const schema: HttpTraceStep = { kind: 'data', source: 'schema' }

  function sentence(steps: HttpTraceStep[], response: Partial<HttpEventResponse> = {}, data: Partial<HttpEventData> = {}) {
    return responseSentence({
      response: { statusCode: 200, size: 0, headers: {}, ...response },
      trace: [{ kind: 'request' }, ...steps],
      ...data,
    } as HttpEventData)
  }

  it('says nothing without a trace', () => {
    expect(responseSentence({ response: { statusCode: 200 } } as HttpEventData)).toBeUndefined()
  })

  it('says nothing for a trace that ends with an error, the failure says it', () => {
    expect(sentence([{ kind: 'response', error: 'boom' }])).toBeUndefined()
  })

  it('says nothing for a trace without data or a change', () => {
    expect(sentence([])).toBeUndefined()
  })

  it.each([
    [{ source: 'schema' }, 'Data generated from the schema.'],
    [{ source: 'examples', example: 'dog', examples: 3 }, 'Data from the example "dog" of the specification.'],
    [{ source: 'example' }, 'Data from the example of the specification.'],
    [{ source: 'none' }, 'The specification defines no content for this response.'],
  ] as const)('names where the data comes from %j', (step, text) => {
    expect(sentence([{ kind: 'data', ...step }])).toBe(text)
  })

  it('names the handler that changed the data', () => {
    expect(sentence([schema, handler([dataChange])])).toBe('Data generated from the schema, then changed by petstore.ts.')
    expect(sentence([schema, handler([], { moreChanges: 3 })])).toBe('Data generated from the schema, then changed by petstore.ts.')
  })

  it('leaves out handlers that changed nothing', () => {
    expect(sentence([schema, handler()])).toBe('Data generated from the schema.')
  })

  it('names several handlers once each', () => {
    const other = { kind: 'handler', tags: { file: '/scripts/cors.js' }, changes: [dataChange] } as HttpTraceStep
    const third = { kind: 'handler', tags: { file: '/scripts/audit.js' }, changes: [dataChange] } as HttpTraceStep

    expect(sentence([schema, handler([dataChange]), other, handler([dataChange])])).toBe('Data generated from the schema, then changed by petstore.ts and cors.js.')
    expect(sentence([schema, handler([dataChange]), other, third])).toBe('Data generated from the schema, then changed by petstore.ts, cors.js and audit.js.')
  })

  it('says a script for a handler without a name', () => {
    expect(sentence([schema, { kind: 'handler', changes: [dataChange] }])).toBe('Data generated from the schema, then changed by a script.')
    expect(sentence([{ kind: 'handler', changes: [statusChange] }], { statusCode: 400 })).toBe('A script set the status 400.')
  })

  it('says who set the status', () => {
    expect(sentence([schema, handler([statusChange, dataChange])], { statusCode: 400 })).toBe('petstore.ts set the status 400.')
  })

  it('names the last handler that set the status', () => {
    const last = { kind: 'handler', tags: { file: '/scripts/auth.js' }, changes: [statusChange] } as HttpTraceStep

    expect(sentence([schema, handler([statusChange]), last], { statusCode: 401 })).toBe('auth.js set the status 401.')
  })

  it('says that a script set the body', () => {
    const body: HttpTraceChange = { path: 'body', kind: 'set', new: '"hi"' }

    expect(sentence([schema, handler([body]), { kind: 'response', bodySource: 'body' }])).toBe('petstore.ts set the body.')
  })

  describe('stream', () => {
    const started = handler([], { startedStream: true })
    const streamed: HttpTraceStep = { kind: 'response', bodySource: 'stream' }

    it('names the script that started it and the number of events', () => {
      expect(sentence([started, streamed], { eventCount: 3 })).toBe('petstore.ts started a stream and sent 3 events.')
      expect(sentence([started, streamed], { eventCount: 1 })).toBe('petstore.ts started a stream and sent 1 event.')
      expect(sentence([started, streamed])).toBe('petstore.ts started a stream and sent 0 events.')
    })

    it('says that a stream is still open', () => {
      expect(sentence([started, streamed], { eventCount: 2 }, { open: true })).toBe('petstore.ts started a stream that is still open.')
    })

    it('says where the items of a generated stream come from', () => {
      expect(sentence([{ kind: 'data', source: 'examples', items: 3 }, streamed], { eventCount: 3 }))
        .toBe('Data from the example of the specification, sent as a stream.')
      expect(sentence([{ kind: 'data', source: 'schema', items: 3 }, streamed]))
        .toBe('Data generated from the schema, sent as a stream.')
    })
  })

  describe('override', () => {
    const override = (step: Partial<HttpTraceOverrideStep>): HttpTraceStep => ({ kind: 'override', ...step })

    it.each([
      [{ statusCode: 500, delay: 2000 }, 'Status 500 and a delay of 2000 ms come from the live override of this operation.'],
      [{ statusCode: 500 }, 'Status 500 comes from the live override of this operation.'],
      [{ delay: 2000 }, 'Data generated from the schema. A delay of 2000 ms comes from the live override of this operation.'],
    ])('says what comes from the override %j', (step, text) => {
      expect(sentence([schema, override(step)], { statusCode: 500 })).toBe(text)
    })

    it('says that it was not applied to a stream', () => {
      expect(sentence([handler([], { startedStream: true }), override({ statusCode: 500, skipped: 'stream' })], { eventCount: 3 }))
        .toBe('petstore.ts started a stream and sent 3 events. The live override of this operation was not applied to the stream.')
    })

    it('says that the request ended during the delay', () => {
      expect(sentence([schema, override({ statusCode: 500, delay: 2000, elapsed: 0 })]))
        .toBe('The request ended after 0 of 2000 ms, during the delay of the live override.')
    })
  })
})

describe('initialRequestTab', () => {
  const invalid: HttpTraceStep[] = [{ kind: 'request', error: 'invalid type' }]
  const data = (trace: HttpTraceStep[] | undefined, body?: string) => ({ request: { method: 'POST', url: '', contentType: '', body }, trace }) as HttpEventData

  it('is Errors if the event has validation errors', () => {
    const event = { ...data(invalid, '{}'), validationErrors: [{ message: 'parameter is required' }] }

    expect(initialRequestTab(event)).toBe('Errors')
  })

  it('is Request for a rejected request with a body', () => {
    expect(initialRequestTab(data(invalid, '{}'))).toBe('Request')
  })

  it('is Response for a rejected request without a body', () => {
    expect(initialRequestTab(data(invalid))).toBe('Response')
  })

  it('is Response if the request step has no error', () => {
    expect(initialRequestTab(data([{ kind: 'request' }, { kind: 'response', error: 'boom' }], '{}'))).toBe('Response')
  })

  it('is Response without a trace', () => {
    expect(initialRequestTab(data(undefined, '{}'))).toBe('Response')
  })
})
