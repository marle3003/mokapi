import { describe, expect, it } from 'vitest'
import { cutLines, dropOldestEntries, emptyOutputOf, entriesOf, failureText, maxEntries, waitsForRequest, type OutputLine } from './playground-entries'

const pad = (n: number) => String(n % 60).padStart(2, '0')

function line(seq: number, over: Partial<OutputLine> = {}): OutputLine {
  return { seq, run: 1, restart: 0, time: `2024-12-01T10:00:${pad(seq)}Z`, level: 'log', message: `line ${seq}`, ...over }
}
const loaded = (seq: number, over: Partial<OutputLine> = {}) => line(seq, { kind: 'loaded', message: 'orders.ts loaded', ...over })
const failed = (seq: number, over: Partial<OutputLine> = {}) => line(seq, { kind: 'failed', level: 'error', message: 'SyntaxError', ...over })
const handled = (seq: number, eventId: string, over: Partial<OutputLine> = {}) => line(seq, { kind: 'handled', message: '', eventId, ...over })
const of = (seq: number, eventId: string, over: Partial<OutputLine> = {}) => line(seq, { eventId, ...over })

const summary = (lines: OutputLine[]) => entriesOf(lines).map(e => ({ kind: e.kind, messages: e.lines.map(l => l.message) }))

describe('entries of the lines', () => {
  it('has none without a line', () => {
    expect(entriesOf([])).toEqual([])
  })

  it('shows the load of a script without a line below it as its title only', () => {
    expect(summary([loaded(1)])).toEqual([{ kind: 'loaded', messages: [] }])
  })

  it('puts what the script logs outside of its handlers into the entry of its load', () => {
    expect(summary([line(1, { message: 'starting' }), loaded(2), line(3, { message: 'ready' })])).toEqual([
      { kind: 'loaded', messages: ['starting', 'ready'] },
    ])
  })

  it('takes a line before the load result for the entry of its run', () => {
    const entries = entriesOf([line(1, { message: 'connecting' })])

    expect(entries).toHaveLength(1)
    expect(entries[0].lines.map(l => l.message)).toEqual(['connecting'])
  })

  it('has one entry per run, the newest first', () => {
    const entries = entriesOf([loaded(1), line(2, { message: 'first run' }), loaded(3, { run: 2 }), line(4, { run: 2, message: 'second run' })])

    expect(entries.map(e => [e.run, e.lines.map(l => l.message)])).toEqual([[2, ['second run']], [1, ['first run']]])
  })

  it('keeps a late line of an older run in the entry of that run, which does not move', () => {
    const entries = entriesOf([loaded(1), loaded(2, { run: 2 }), line(3, { run: 1, message: 'late' })])

    expect(entries.map(e => [e.run, e.lines.map(l => l.message)])).toEqual([[2, []], [1, ['late']]])
    expect(entries[1].time).toBe('2024-12-01T10:00:01Z')
  })

  it('tells a run of before a restart of Mokapi from the one with the same number after it', () => {
    const entries = entriesOf([loaded(1), line(2, { message: 'before' }), loaded(1, { restart: 1 }), line(2, { restart: 1, message: 'after' })])

    expect(entries.map(e => e.lines.map(l => l.message))).toEqual([['after'], ['before']])
    expect(new Set(entries.map(e => e.key)).size).toBe(2)
  })

  it('shows a failed load with the line that says why', () => {
    const entries = entriesOf([line(1, { message: 'connecting' }), failed(2)])

    expect(entries.map(e => e.kind)).toEqual(['failed'])
    expect(entries[0].lines.map(l => l.message)).toEqual(['connecting', 'SyntaxError'])
    expect(entries[0].errors).toBe(1)
  })

  it('has an entry per event with the lines of its handlers', () => {
    const entries = entriesOf([loaded(1), of(2, 'a', { message: 'one' }), of(3, 'a', { message: 'two' })])

    expect(entries.map(e => [e.kind, e.eventId, e.lines.map(l => l.message)])).toEqual([
      ['event', 'a', ['one', 'two']],
      ['loaded', undefined, []],
    ])
  })

  it('shows an event whose handlers logged nothing as an entry without a line, also for several handled lines', () => {
    const entries = entriesOf([handled(1, 'a'), handled(2, 'a')])

    expect(entries).toHaveLength(1)
    expect(entries[0]).toMatchObject({ kind: 'event', eventId: 'a', lines: [], errors: 0 })
  })

  it('adds a line that comes after the handled line of its event, and keeps the place and the time of the handled line', () => {
    const entries = entriesOf([handled(1, 'a'), of(2, 'b'), of(3, 'a', { message: 'async' })])

    expect(entries.map(e => [e.eventId, e.lines.map(l => l.message)])).toEqual([['b', ['line 2']], ['a', ['async']]])
    expect(entries[1].time).toBe('2024-12-01T10:00:01Z')
  })

  it('keeps the lines of two events that run at the same time with their entries, ordered by their first line', () => {
    const entries = entriesOf([of(1, 'a', { message: 'a1' }), of(2, 'b', { message: 'b1' }), of(3, 'a', { message: 'a2' }), of(4, 'b', { message: 'b2' })])

    expect(entries.map(e => [e.eventId, e.lines.map(l => l.message)])).toEqual([['b', ['b1', 'b2']], ['a', ['a1', 'a2']]])
  })

  it('takes the time of the first line', () => {
    expect(entriesOf([of(5, 'a'), of(9, 'a')])[0].time).toBe('2024-12-01T10:00:05Z')
  })

  it('counts the lines with an error', () => {
    const entries = entriesOf([of(1, 'a', { level: 'error' }), of(2, 'a', { level: 'warn' }), of(3, 'a', { level: 'error' }), of(4, 'b')])

    expect(entries.map(e => e.errors)).toEqual([0, 2])
  })

  it('gives every entry a key that stays the same when lines are added', () => {
    const before = entriesOf([loaded(1), of(2, 'a')]).map(e => e.key)
    const after = entriesOf([loaded(1), of(2, 'a'), of(3, 'a'), of(4, 'b')]).map(e => e.key)

    expect(after.slice(1)).toEqual(before)
  })
})

describe('dropping the oldest entries', () => {
  const requests = (count: number) => Array.from({ length: count }, (_, i) => of(i + 1, `event-${i}`))

  it('keeps all lines up to the maximum', () => {
    const lines = requests(maxEntries)

    expect(dropOldestEntries(lines)).toBe(lines)
  })

  it('drops the oldest entry beyond 500 with all its lines, also the handled one', () => {
    const lines = [...requests(maxEntries + 1), handled(1000, 'event-0')]

    const kept = dropOldestEntries(lines)

    expect(entriesOf(kept)).toHaveLength(maxEntries)
    expect(kept.map(l => l.eventId)).toEqual(Array.from({ length: maxEntries }, (_, i) => `event-${i + 1}`))
  })

  it('counts the entry of a load like any other', () => {
    const kept = dropOldestEntries([loaded(0), ...requests(maxEntries)])

    expect(kept.some(l => l.kind === 'loaded')).toBe(false)
    expect(kept).toHaveLength(maxEntries)
  })
})

describe('cutting the lines of an entry', () => {
  const lines = (count: number, errorAt: number[] = []) =>
    Array.from({ length: count }, (_, i) => line(i + 1, { level: errorAt.includes(i) ? 'error' : 'log' }))
  const messages = (rows: { line: OutputLine }[]) => rows.map(r => r.line.seq)

  it.each([0, 5, 6])('shows %s lines in full', (count) => {
    const cut = cutLines(lines(count), false)

    expect(cut).toMatchObject({ hidden: 0, expandable: false })
    expect(cut.rows).toHaveLength(count)
  })

  it('cuts 7 lines after the fifth', () => {
    const cut = cutLines(lines(7), false)

    expect(messages(cut.rows)).toEqual([1, 2, 3, 4, 5])
    expect(cut).toMatchObject({ hidden: 2, expandable: true })
  })

  it('shows an error among the first five like any other line', () => {
    const cut = cutLines(lines(28, [2]), false)

    expect(messages(cut.rows)).toEqual([1, 2, 3, 4, 5])
    expect(cut.hidden).toBe(23)
  })

  it('shows an error in the middle and says how many lines are left out before it', () => {
    const cut = cutLines(lines(28, [19]), false)

    expect(messages(cut.rows)).toEqual([1, 2, 3, 4, 5, 20])
    expect(cut.rows.map(r => r.hiddenBefore)).toEqual([0, 0, 0, 0, 0, 14])
    expect(cut.hidden).toBe(22)
  })

  it('says it for every gap before an error', () => {
    const cut = cutLines(lines(20, [7, 8, 15]), false)

    expect(messages(cut.rows)).toEqual([1, 2, 3, 4, 5, 8, 9, 16])
    expect(cut.rows.map(r => r.hiddenBefore)).toEqual([0, 0, 0, 0, 0, 2, 0, 6])
    expect(cut.hidden).toBe(12)
  })

  it('shows an error on the last line', () => {
    const cut = cutLines(lines(28, [27]), false)

    expect(messages(cut.rows)).toEqual([1, 2, 3, 4, 5, 28])
    expect(cut.rows[5].hiddenBefore).toBe(22)
    expect(cut.hidden).toBe(22)
  })

  it('has no button when the errors are the only lines that would be left out', () => {
    const cut = cutLines(lines(7, [5, 6]), false)

    expect(cut.rows).toHaveLength(7)
    expect(cut).toMatchObject({ hidden: 0, expandable: false })
  })

  it('shows everything once it is opened, and can be closed again', () => {
    const cut = cutLines(lines(28, [19]), true)

    expect(cut.rows).toHaveLength(28)
    expect(cut.rows.every(r => r.hiddenBefore === 0)).toBe(true)
    expect(cut).toMatchObject({ hidden: 0, expandable: true })
  })
})

describe('what an output without entries says', () => {
  it('asks to run a script that never ran or failed', () => {
    expect(emptyOutputOf('ready', 'stopped')).toEqual({ title: 'Not running', text: 'Run the script. What it logs and every error shows up here.' })
    expect(emptyOutputOf('ready', 'error').title).toBe('Not running')
  })

  it('waits for a request of a script that runs, also after Clear', () => {
    expect(emptyOutputOf('ready', 'running')).toEqual({
      title: 'Waiting for a request', text: 'The script is active. Send a request to one of your mocks and see here what the script did with it.',
    })
  })

  it.each(['off', 'demo'] as const)('says that a script has to run to write something where the option is %s', (mode) => {
    expect(emptyOutputOf(mode, 'stopped')).toEqual({ title: 'No output', text: 'Output appears when a script runs.' })
  })
})

describe('the hint to send a request', () => {
  it('is for a script that runs and has handled nothing since its load', () => {
    expect(waitsForRequest('running', 'loaded')).toBe(true)
    expect(waitsForRequest('running', 'event')).toBe(false)
    expect(waitsForRequest('running', undefined)).toBe(false)
  })

  it('is never shown for a script that is not active', () => {
    expect(waitsForRequest('error', 'failed')).toBe(false)
    expect(waitsForRequest('error', 'loaded')).toBe(false)
    expect(waitsForRequest('stopped', 'loaded')).toBe(false)
  })
})

describe('the text of a line of a failed load', () => {
  const failure = failed(1, { message: 'SyntaxError: Unexpected token =' })

  it('has the line of the error that the script knows', () => {
    expect(failureText(failure, { message: 'SyntaxError: Unexpected token =', line: 2, column: 7 })).toBe('Line 2: SyntaxError: Unexpected token =')
  })

  it('has no prefix without a known line', () => {
    expect(failureText(failure, { message: 'SyntaxError: Unexpected token =' })).toBe('SyntaxError: Unexpected token =')
    expect(failureText(failure, { message: 'SyntaxError: Unexpected token =', line: 0 })).toBe('SyntaxError: Unexpected token =')
  })

  it('keeps the message of a line that is not the error of the script', () => {
    expect(failureText(failure, { message: 'another', line: 4 })).toBe('SyntaxError: Unexpected token =')
    expect(failureText(failure, undefined)).toBe('SyntaxError: Unexpected token =')
  })
})
