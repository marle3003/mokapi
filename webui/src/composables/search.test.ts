import { describe, expect, it } from 'vitest'
import {
  addressOf, allPerGroup, appendPage, chipsOf, exampleQueries, filterText, isSearchable, noResultsText, openAsTabLocation, pageSize, protocolOptions, queryOf, queryProblem,
  resultsFrom, resultsKey, searchPath, searchState, sectionsOf, SearchFailure,
  type SearchAddress, type SearchAnswer, type SearchResultItem, type SearchResults,
} from './search'

const address = (changes: Partial<SearchAddress> = {}): SearchAddress => ({ text: 'pet', group: '', protocol: '', ...changes })

const item = (name: string, params: Record<string, string> = { type: 'kafka', service: 'Orders', topic: name }): SearchResultItem =>
  ({ type: 'Kafka', title: name, fragments: [], params })

const answer = (names: string[], total = names.length, group = 10, protocol = 4): SearchAnswer => ({
  results: names.length ? names.map(n => item(n)) : null,
  total,
  facets: {
    group: [{ value: 'recorded', count: group }, { value: 'defined', count: group + 1 }, { value: 'files', count: 0 }],
    protocol: [{ value: 'http', count: protocol }, { value: 'kafka', count: 2 }],
  },
})

describe('the address of the search', () => {
  it('holds text, filters and selection', () => {
    expect(addressOf({ q: 'pet', group: 'recorded', protocol: 'http', selected: 'event:http:e1' }))
      .toEqual({ text: 'pet', group: 'recorded', protocol: 'http', selected: 'event:http:e1' })
  })

  it('is empty without parameters', () => {
    expect(addressOf({})).toEqual({ text: '', group: '', protocol: '', selected: undefined })
  })

  it('opens an old link with its text only', () => {
    expect(addressOf({ q: 'pet', type: 'Event', index: '3' })).toEqual({ text: 'pet', group: '', protocol: '', selected: undefined })
  })

  it('ignores a group that does not exist and takes the first of a repeated parameter', () => {
    expect(addressOf({ q: ['a', 'b'], group: 'other' })).toMatchObject({ text: 'a', group: '' })
    expect(addressOf({ group: ['files', 'defined'] })).toMatchObject({ group: 'files' })
  })

  it('is written without what is empty', () => {
    expect(queryOf(address({ text: 'pet' }))).toEqual({ q: 'pet' })
    expect(queryOf(address({ text: '' }))).toEqual({})
    expect(queryOf(address({ group: 'files', protocol: 'ldap', selected: 'config:c1' })))
      .toEqual({ q: 'pet', group: 'files', protocol: 'ldap', selected: 'config:c1' })
  })

  it('is read back as it is written', () => {
    const full = address({ text: '"pet store" +statusCode:>=400', group: 'recorded', protocol: 'http', selected: 'http:A%3AB::%2Fx' })
    expect(addressOf(queryOf(full))).toEqual(full)
  })

  it('asks for the same results while only the selection changes', () => {
    expect(resultsKey(address({ selected: 'a' }))).toBe(resultsKey(address({ selected: 'b' })))
    expect(resultsKey(address())).not.toBe(resultsKey(address({ text: 'pets' })))
    expect(resultsKey(address())).not.toBe(resultsKey(address({ group: 'files' })))
    expect(resultsKey(address())).not.toBe(resultsKey(address({ protocol: 'http' })))
  })
})

describe('what the search sends', () => {
  it('encodes the text and sets limit and index', () => {
    expect(searchPath(address({ text: 'a b&c:"x"' }), { limit: 20, index: 0 })).toBe('/api/search/query?q=a%20b%26c%3A%22x%22&limit=20')
    expect(searchPath(address(), { limit: 20, index: 2 })).toBe('/api/search/query?q=pet&limit=20&index=2')
  })

  it('names the group and the protocol', () => {
    expect(searchPath(address({ protocol: 'kafka' }), { limit: 6, index: 0, group: 'files' })).toBe('/api/search/query?q=pet&limit=6&group=files&protocol=kafka')
  })

  it('pages as the plan says', () => {
    expect(allPerGroup).toBe(6)
    expect(pageSize).toBe(20)
  })
})

describe('isSearchable', () => {
  it('needs 3 characters', () => {
    expect(isSearchable('')).toBe(false)
    expect(isSearchable('pe')).toBe(false)
    expect(isSearchable('pet')).toBe(true)
  })

  it('is false for a text that cannot be read', () => {
    expect(isSearchable('"pet')).toBe(false)
    expect(isSearchable('+name:')).toBe(false)
  })
})

describe('exampleQueries', () => {
  // they are clicked in the start state and have to work whatever the configuration is: no name of a service in them
  it('are three that the search can read and starts', () => {
    expect(exampleQueries).toHaveLength(3)
    for (const { query } of exampleQueries) {
      expect(isSearchable(query), query).toBe(true)
    }
  })

  it('say what they find', () => {
    for (const { hint } of exampleQueries) {
      expect(hint.length).toBeGreaterThan(10)
    }
  })

  it('name no service, topic or file of a configuration', () => {
    expect(exampleQueries.map(x => x.query)).toEqual(['+statusCode:>=400 +type:event', 'method:GET', 'type:config'])
  })
})

describe('queryProblem', () => {
  it('knows an open quote', () => {
    expect(queryProblem('"pet store')?.title).toBe('A quote is not closed')
    expect(queryProblem('pet "store" "x')?.title).toBe('A quote is not closed')
  })

  it('knows a field without a value, at the end or inside', () => {
    expect(queryProblem('name:')?.title).toBe('"name:" needs a value')
    expect(queryProblem('pet traits.name:')?.title).toBe('"traits.name:" needs a value')
    expect(queryProblem('+method: pet')?.title).toBe('"method:" needs a value')
    expect(queryProblem('-name:')?.title).toBe('"name:" needs a value')
  })

  it('says what to do', () => {
    expect(queryProblem('"pet')?.hint).toBe('Close it with " or remove it. The search starts as soon as the query is complete.')
    expect(queryProblem('name:')?.hint).toBe('Add what the field should contain, or remove it. The search starts as soon as the query is complete.')
  })

  it('names the quote first if both are wrong', () => {
    expect(queryProblem('name: "x')?.title).toBe('A quote is not closed')
  })

  it.each([
    'pet', '"pet store"', '"a:"', 'name:pet', '+statusCode:>=400', 'url:"http://localhost"', 'http://localhost:8080/a', 'pet*', '"say \\"hi\\""', '',
  ])('finds nothing wrong with %s', text => {
    expect(queryProblem(text)).toBeUndefined()
  })
})

describe('the results of All', () => {
  const answers = () => [
    { group: 'recorded' as const, answer: answer(['a', 'b'], 9, 9) },
    { group: 'defined' as const, answer: answer(['c'], 1, 9) },
    { group: 'files' as const, answer: answer([], 0, 9) },
  ]

  it('has the three groups with their totals', () => {
    const results = resultsFrom(answers())

    expect(results.groups.recorded).toMatchObject({ total: 9, pages: 1 })
    expect(results.groups.recorded!.items.map(i => i.title)).toEqual(['a', 'b'])
    expect(results.groups.defined!.items.map(i => i.title)).toEqual(['c'])
    expect(results.groups.files).toEqual({ items: [], total: 0, pages: 1 })
  })

  it('takes the numbers of the facets', () => {
    expect(resultsFrom(answers()).facets.group).toEqual([
      { value: 'recorded', count: 9 }, { value: 'defined', count: 10 }, { value: 'files', count: 0 },
    ])
  })

  it('has no facets for an answer without any', () => {
    expect(resultsFrom([{ group: 'recorded', answer: { results: null, total: 0 } }]).facets).toEqual({ group: [], protocol: [] })
  })

  it('keeps a result without a view out of the list', () => {
    const results = resultsFrom([{ group: 'defined', answer: { results: [item('a'), item('?', { type: 'other' })], total: 2 } }])

    expect(results.groups.defined!.items.map(i => i.title)).toEqual(['a'])
  })
})

describe('the baseline of the results', () => {
  const event = (id: string, second: number): SearchResultItem => ({
    type: 'Event', title: id, fragments: [], params: { type: 'event', id },
    event: { id, time: `2024-05-01T10:00:${second}Z`, data: {}, traits: {} } as unknown as ServiceEvent,
  })
  const events = (ids: string[], total = ids.length): SearchAnswer => ({ results: ids.map((id, i) => event(id, 59 - i)), total })

  it('comes from the answer for Recorded only', () => {
    const results = resultsFrom([
      { group: 'recorded', answer: events(['b', 'a']) },
      { group: 'defined', answer: answer(['c'], 1) },
      { group: 'files', answer: answer([], 0) },
    ])

    expect(results.baseline).toEqual({ ids: ['b', 'a'], complete: true, oldest: '2024-05-01T10:00:58Z' })
  })

  it('is not there without an answer for Recorded', () => {
    expect(resultsFrom([{ group: 'defined', answer: answer(['c'], 1) }]).baseline).toBeUndefined()
    expect(resultsFrom([{ group: 'files', answer: answer([], 0) }]).baseline).toBeUndefined()
  })

  it('stays that of the first page after Load more', () => {
    const first = resultsFrom([{ group: 'recorded', answer: events(['b', 'a'], 5) }])

    const next = appendPage(first, 'recorded', events(['d', 'c'], 5))

    expect(next.baseline).toEqual({ ids: ['b', 'a'], complete: false, oldest: '2024-05-01T10:00:58Z' })
  })
})

describe('the next page of a chip', () => {
  const first = () => resultsFrom([{ group: 'recorded', answer: answer(['a', 'b'], 5) }])

  it('is appended and counted', () => {
    const results = appendPage(first(), 'recorded', answer(['c', 'd'], 5))

    expect(results.groups.recorded!.items.map(i => i.title)).toEqual(['a', 'b', 'c', 'd'])
    expect(results.groups.recorded).toMatchObject({ total: 5, pages: 2 })
  })

  it('leaves out a result that is listed already, because new events move the pages', () => {
    const results = appendPage(first(), 'recorded', answer(['b', 'c'], 6))

    expect(results.groups.recorded!.items.map(i => i.title)).toEqual(['a', 'b', 'c'])
    expect(results.groups.recorded!.total).toBe(6)
  })

  it('takes the numbers of the newer answer', () => {
    expect(appendPage(first(), 'recorded', answer(['c'], 5, 77)).facets.group[0]).toEqual({ value: 'recorded', count: 77 })
  })

  it('does not change the results it was given', () => {
    const before = first()
    appendPage(before, 'recorded', answer(['c']))

    expect(before.groups.recorded!.items).toHaveLength(2)
  })
})

describe('the chips', () => {
  const results = (counts: [number, number, number]): SearchResults => ({
    facets: {
      group: [{ value: 'recorded', count: counts[0] }, { value: 'defined', count: counts[1] }, { value: 'files', count: counts[2] }],
      protocol: [],
    },
    groups: {},
  })

  it('show their numbers, All is the sum', () => {
    expect(chipsOf(results([3, 10, 4]), '').map(c => [c.label, c.count])).toEqual([['All', 17], ['Recorded', 3], ['Defined', 10], ['Files', 4]])
  })

  it('mark the selected one, which is All without a group', () => {
    expect(chipsOf(results([3, 10, 4]), '').map(c => c.selected)).toEqual([true, false, false, false])
    expect(chipsOf(results([3, 10, 4]), 'defined').map(c => c.selected)).toEqual([false, false, true, false])
  })

  it('are disabled without results', () => {
    expect(chipsOf(results([0, 10, 0]), '').map(c => [c.id, c.disabled])).toEqual([['', false], ['recorded', true], ['defined', false], ['files', true]])
    expect(chipsOf(results([0, 0, 0]), 'files').filter(c => c.id !== 'files').every(c => c.disabled)).toBe(true)
  })

  it('stay usable while selected, so the filter can be left', () => {
    expect(chipsOf(results([0, 10, 0]), 'recorded').find(c => c.id === 'recorded')!.disabled).toBe(false)
  })

  it('have no number before the first answer', () => {
    expect(chipsOf(undefined, '').map(c => c.count)).toEqual([undefined, undefined, undefined, undefined])
    expect(chipsOf(undefined, '').some(c => c.disabled)).toBe(false)
  })
})

describe('the protocols', () => {
  const results: SearchResults = { facets: { group: [], protocol: [{ value: 'http', count: 4 }, { value: 'mqtt', count: 1 }] }, groups: {} }

  it('are the protocols of the query with their labels and numbers', () => {
    expect(protocolOptions(results, '')).toEqual([{ value: 'http', label: 'HTTP', count: 4 }, { value: 'mqtt', label: 'MQTT', count: 1 }])
  })

  it('keep the selected protocol, also if the query has no result for it', () => {
    expect(protocolOptions(results, 'kafka')).toEqual([
      { value: 'http', label: 'HTTP', count: 4 }, { value: 'mqtt', label: 'MQTT', count: 1 }, { value: 'kafka', label: 'Kafka', count: 0 },
    ])
  })

  it('are none before the first answer', () => {
    expect(protocolOptions(undefined, '')).toEqual([])
  })
})

describe('sectionsOf', () => {
  const names = (n: number, prefix: string) => Array.from({ length: n }, (_, i) => `${prefix}${i}`)
  const all = () => resultsFrom([
    { group: 'recorded', answer: answer(names(6, 'r'), 14) },
    { group: 'defined', answer: answer(names(2, 'd'), 2) },
    { group: 'files', answer: answer([], 0) },
  ])

  it('lists the groups of All with their results, empty ones left out', () => {
    const sections = sectionsOf(all(), '')

    expect(sections.map(s => [s.group, s.label, s.items.length, s.total])).toEqual([['recorded', 'Recorded', 6, 14], ['defined', 'Defined', 2, 2]])
  })

  it('offers all of a group that has more than All shows', () => {
    const sections = sectionsOf(all(), '')

    expect(sections.map(s => s.showAll)).toEqual([true, false])
    expect(sections.every(s => !s.hasMore)).toBe(true)
  })

  it('lists one group for a chip, with more to load while not everything is there', () => {
    const results = resultsFrom([{ group: 'recorded', answer: answer(names(20, 'r'), 45) }])

    const [section] = sectionsOf(results, 'recorded')

    expect(sectionsOf(results, 'recorded')).toHaveLength(1)
    expect(section).toMatchObject({ group: 'recorded', total: 45, showAll: false, hasMore: true })
    expect(section.items).toHaveLength(20)
  })

  it('has nothing more to load when all is there', () => {
    const results = appendPage(resultsFrom([{ group: 'recorded', answer: answer(names(20, 'r'), 22) }]), 'recorded', answer(names(2, 'x'), 22))

    expect(sectionsOf(results, 'recorded')[0].hasMore).toBe(false)
  })

  it('is empty for a chip without results', () => {
    expect(sectionsOf(resultsFrom([{ group: 'files', answer: answer([], 0) }]), 'files')).toEqual([])
  })
})

describe('filterText', () => {
  it('names the filters that have no result', () => {
    expect(filterText(address({ protocol: 'http', group: 'recorded' }))).toBe('No HTTP result in Recorded')
    expect(filterText(address({ protocol: 'ldap' }))).toBe('No LDAP result')
    expect(filterText(address({ group: 'files' }))).toBe('No result in Files')
  })

  it('uses the name of an unknown protocol as it is', () => {
    expect(filterText(address({ protocol: 'amqp' }))).toBe('No amqp result')
  })
})

describe('noResultsText', () => {
  it('says what was not found and how to find more', () => {
    expect(noResultsText('invoice')).toEqual({
      title: 'Nothing contains "invoice"',
      suggestion: 'invoice*',
      note: 'Only whole words are found. Older events are no longer kept.',
    })
  })

  it('suggests the first word without its operator', () => {
    expect(noResultsText('+invoice paid').suggestion).toBe('invoice*')
    expect(noResultsText('"pay now" x').suggestion).toBe('pay*')
  })

  it.each(['name:abc', 'abc*', '-abc', '""', '+pet~'])('has no suggestion for %s', text => {
    expect(noResultsText(text).suggestion).toBeUndefined()
  })
})

describe('searchState', () => {
  const results = (total = 3): SearchResults => resultsFrom([{ group: 'recorded', answer: answer(['a'], total) }])
  const state = (changes: Partial<Parameters<typeof searchState>[0]> = {}) =>
    searchState({ inputText: 'pet', address: address(), results: results(), loading: false, connected: true, ...changes })

  it('starts empty: nothing typed, or too little', () => {
    expect(state({ inputText: '', results: undefined }).kind).toBe('start')
    expect(state({ inputText: 'pe', results: undefined }).kind).toBe('start')
  })

  it('names what is wrong with the text before anything is asked', () => {
    expect(state({ inputText: '"pet', results: undefined })).toMatchObject({ kind: 'invalid', title: 'A quote is not closed' })
    expect(state({ inputText: 'name:' })).toMatchObject({ kind: 'invalid', title: '"name:" needs a value' })
  })

  it('is searching while the first answer is awaited', () => {
    expect(state({ results: undefined, loading: true }).kind).toBe('searching')
  })

  it('keeps the last results while it searches, dimmed', () => {
    expect(state({ loading: true })).toEqual({ kind: 'results', busy: true, dimmed: true })
  })

  it('is searching, not empty, while it asks for another text and the last results were empty', () => {
    expect(state({ results: results(0), loading: true })).toEqual({ kind: 'searching' })
  })

  it('shows results', () => {
    expect(state()).toEqual({ kind: 'results', busy: false, dimmed: false })
  })

  it('dims the results while the connection is lost', () => {
    expect(state({ connected: false })).toEqual({ kind: 'results', busy: false, dimmed: true })
  })

  it('says that the query cannot be read after a 400 of the server', () => {
    expect(state({ failure: new SearchFailure('bad', 400) })).toEqual({ kind: 'invalid', title: "The query can't be read" })
  })

  it('says that the search failed with the reason', () => {
    expect(state({ failure: new SearchFailure('index closed', 500) })).toEqual({ kind: 'failed', reason: 'index closed' })
    expect(state({ failure: new SearchFailure('Failed to fetch') })).toEqual({ kind: 'failed', reason: 'Failed to fetch' })
  })

  it('leaves the results while the connection is lost, the banner explains it', () => {
    expect(state({ failure: new SearchFailure('Failed to fetch'), connected: false })).toEqual({ kind: 'results', busy: false, dimmed: true })
  })

  it('says that nothing contains the text', () => {
    expect(state({ results: results(0), address: address({ text: 'invoice' }) })).toEqual({
      kind: 'none', title: 'Nothing contains "invoice"', suggestion: 'invoice*', note: 'Only whole words are found. Older events are no longer kept.',
    })
  })

  it('says which filter has no result', () => {
    expect(state({ results: results(0), address: address({ protocol: 'http', group: 'recorded' }) }))
      .toEqual({ kind: 'filtered', title: 'No HTTP result in Recorded' })
  })

  it('counts every group of All', () => {
    const all = resultsFrom([
      { group: 'recorded', answer: answer([], 0) },
      { group: 'defined', answer: answer(['x'], 1) },
      { group: 'files', answer: answer([], 0) },
    ])

    expect(state({ results: all }).kind).toBe('results')
  })
})

describe('openAsTabLocation', () => {
  const event = (namespace: string, traits: Record<string, string> = {}, data: object = {}): ServiceEvent =>
    ({ id: 'e1', time: '', traits: { namespace, ...traits }, data } as unknown as ServiceEvent)

  it('is the full view of an event, the one the Timeline links to', () => {
    expect(openAsTabLocation({ kind: 'event', namespace: 'http', id: 'e1' }, event('http', { type: 'request' }))).toEqual({ name: 'httpRequest', params: { id: 'e1' } })
    expect(openAsTabLocation({ kind: 'event', namespace: 'kafka', id: 'e1' }, event('kafka', { type: 'message' }))).toEqual({ name: 'kafkaMessage', params: { id: 'e1' } })
    expect(openAsTabLocation({ kind: 'event', namespace: 'kafka', id: 'e1' }, event('kafka', { type: 'request', name: 'Orders' })))
      .toEqual({ name: 'kafkaRequest', params: { service: 'Orders', id: 'e1' } })
    expect(openAsTabLocation({ kind: 'event', namespace: 'ldap', id: 'e1' }, event('ldap'))).toEqual({ name: 'ldapRequest', params: { id: 'e1' } })
  })

  it('is the job for a job run', () => {
    expect(openAsTabLocation({ kind: 'event', namespace: 'job', id: 'e1' }, event('job'))).toEqual({ name: 'job', params: { id: 'e1' } })
  })

  it('is the mail by its message id', () => {
    expect(openAsTabLocation({ kind: 'event', namespace: 'mail', id: 'e1' }, event('mail', {}, { messageId: 'm1' }))).toEqual({ name: 'smtpMail', params: { id: 'm1' } })
  })

  it('is none for a rejected mail, a log entry and an event that is no longer kept', () => {
    expect(openAsTabLocation({ kind: 'event', namespace: 'mail', id: 'e1' }, event('mail', {}, { error: 'no' }))).toBeUndefined()
    expect(openAsTabLocation({ kind: 'event', namespace: 'http', id: 'l1' }, event('http', { type: 'log' }))).toBeUndefined()
    expect(openAsTabLocation({ kind: 'event', namespace: '', id: 'l1' }, event('', { type: 'log' }))).toBeUndefined()
    expect(openAsTabLocation({ kind: 'event', namespace: 'http', id: 'e1' })).toBeUndefined()
  })

  it('is the file', () => {
    expect(openAsTabLocation({ kind: 'config', id: 'c1' })).toEqual({ name: 'config', params: { id: 'c1' } })
  })

  it('is the service of every protocol', () => {
    expect(openAsTabLocation({ kind: 'service', protocol: 'http', service: 'Petstore' })).toEqual({ name: 'httpService', params: { service: 'Petstore' } })
    expect(openAsTabLocation({ kind: 'service', protocol: 'websocket', service: 'Chat' })).toEqual({ name: 'websocketService', params: { service: 'Chat' } })
    expect(openAsTabLocation({ kind: 'service', protocol: 'mail', service: 'Mail' })).toEqual({ name: 'mailService', params: { service: 'Mail' } })
  })

  it('is the path in its service, or the operation', () => {
    expect(openAsTabLocation({ kind: 'path', service: 'Petstore', path: '/pet/{petId}' }))
      .toEqual({ name: 'httpEndpoint', params: { service: 'Petstore', endpoint: ['pet', '{petId}'] } })
    expect(openAsTabLocation({ kind: 'path', service: 'Petstore', path: '/pet', method: 'POST' }))
      .toEqual({ name: 'httpEndpoint', params: { service: 'Petstore', endpoint: ['pet', 'post'] } })
  })

  it('is the entry in its service', () => {
    const entry = (protocol: 'kafka' | 'mqtt' | 'websocket' | 'mail' | 'ldap', name: string) => openAsTabLocation({ kind: 'entry', protocol, service: 'S', name })
    expect(entry('kafka', 'orders')).toEqual({ name: 'kafkaTopic', params: { service: 'S', topic: 'orders' } })
    expect(entry('mqtt', 'a/b')).toEqual({ name: 'mqttTopic', params: { service: 'S', topic: 'a/b' } })
    expect(entry('websocket', '/chat')).toEqual({ name: 'websocketChannel', params: { service: 'S', channel: '/chat' } })
    expect(entry('mail', 'a@b.c')).toEqual({ name: 'smtpMailbox', params: { service: 'S', name: 'a@b.c' } })
  })

  it('is the service for an LDAP entry, which has no page', () => {
    expect(openAsTabLocation({ kind: 'entry', protocol: 'ldap', service: 'HR', name: 'cn=a' })).toEqual({ name: 'ldapService', params: { service: 'HR' } })
  })
})
