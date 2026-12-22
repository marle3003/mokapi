import { describe, expect, it } from 'vitest'
import { collapseUnchanged, diffLines, type DiffLine } from './line-diff'

const same = (text: string): DiffLine => ({ kind: 'same', text })
const added = (text: string): DiffLine => ({ kind: 'added', text })
const removed = (text: string): DiffLine => ({ kind: 'removed', text })
const numbered = (n: number) => Array.from({ length: n }, (_, i) => `line ${i}`)

describe('diffLines', () => {
  it('marks equal text as unchanged', () => {
    expect(diffLines(['a', 'b'], ['a', 'b'])).toEqual([same('a'), same('b')])
  })

  it('marks a changed line as removed and added, the removed line first', () => {
    expect(diffLines(['a', 'b', 'c'], ['a', 'x', 'c'])).toEqual([same('a'), removed('b'), added('x'), same('c')])
  })

  it('finds an inserted and a deleted line', () => {
    expect(diffLines(['a', 'c'], ['a', 'b', 'c'])).toEqual([same('a'), added('b'), same('c')])
    expect(diffLines(['a', 'b', 'c'], ['a', 'c'])).toEqual([same('a'), removed('b'), same('c')])
  })

  it('keeps lines that moved apart as unchanged when they are in the same order', () => {
    const before = ['{', '"a": 1,', '"b": 2,', '"c": 3', '}']
    const after = ['{', '"a": 1,', '"x": 0,', '"b": 2,', '"c": 4', '}']

    expect(diffLines(before, after)).toEqual([
      same('{'), same('"a": 1,'), added('"x": 0,'), same('"b": 2,'), removed('"c": 3'), added('"c": 4'), same('}'),
    ])
  })

  it('handles empty input', () => {
    expect(diffLines([], [])).toEqual([])
    expect(diffLines([], ['a'])).toEqual([added('a')])
    expect(diffLines(['a'], [])).toEqual([removed('a')])
  })

  it('shows a very large change as removed and added instead of running out of time', () => {
    const before = numbered(5000).map(l => `before ${l}`)
    const after = numbered(5000).map(l => `after ${l}`)

    const lines = diffLines(before, after)

    expect(lines).toHaveLength(10000)
    expect(lines.slice(0, 5000).every(l => l.kind === 'removed')).toBe(true)
    expect(lines.slice(5000).every(l => l.kind === 'added')).toBe(true)
  })
})

describe('collapseUnchanged', () => {
  it('keeps the context around a change and skips the unchanged lines between changes', () => {
    const lines = [...numbered(10).map(same), removed('x'), added('y'), ...numbered(10).map(same)]

    const rows = collapseUnchanged(lines, 2)

    expect(rows).toEqual([
      { kind: 'skipped', count: 8 },
      same('line 8'), same('line 9'), removed('x'), added('y'), same('line 0'), same('line 1'),
      { kind: 'skipped', count: 8 },
    ])
  })

  it('does not skip fewer than four lines, a note instead of them is no gain', () => {
    const lines = [removed('x'), ...numbered(7).map(same), added('y')]

    expect(collapseUnchanged(lines, 2)).toEqual(lines)
    expect(collapseUnchanged([removed('x'), ...numbered(8).map(same), added('y')], 2)).toContainEqual({ kind: 'skipped', count: 4 })
  })

  it('shows a diff without changes completely', () => {
    const lines = numbered(20).map(same)

    expect(collapseUnchanged(lines, 2)).toEqual([{ kind: 'skipped', count: 20 }])
  })
})
