import { beforeEach, describe, expect, it } from 'vitest'
import { forgetClosedTabs, recallSearch, rememberScroll, rememberSearch, resetSearchMemory } from './search-memory'
import type { SearchResults } from './search'

const results = (total: number): SearchResults => ({ facets: { group: [], protocol: [] }, groups: { recorded: { items: [], total, pages: 1 } } })

describe('search memory', () => {
  beforeEach(resetSearchMemory)

  it('gives back what a tab remembered for the same address', () => {
    rememberSearch(1, { addressKey: 'pet', results: results(3), scrollTop: 40 })

    expect(recallSearch(1, 'pet')).toEqual({ addressKey: 'pet', results: results(3), scrollTop: 40 })
  })

  it('does not use it for another address, which is searched anew', () => {
    rememberSearch(1, { addressKey: 'pet', results: results(3), scrollTop: 40 })

    expect(recallSearch(1, 'order')).toBeUndefined()
  })

  it('keeps one memory per tab, so two Search tabs do not share results', () => {
    rememberSearch(1, { addressKey: 'pet', results: results(3), scrollTop: 0 })
    rememberSearch(2, { addressKey: 'pet', results: results(7), scrollTop: 0 })

    expect(recallSearch(1, 'pet')?.results).toEqual(results(3))
    expect(recallSearch(2, 'pet')?.results).toEqual(results(7))
  })

  it('replaces the memory of a tab when it searches for something else', () => {
    rememberSearch(1, { addressKey: 'pet', results: results(3), scrollTop: 40 })
    rememberSearch(1, { addressKey: 'order', results: results(1), scrollTop: 0 })

    expect(recallSearch(1, 'pet')).toBeUndefined()
    expect(recallSearch(1, 'order')?.results).toEqual(results(1))
  })

  it('remembers the scroll position of the results that it keeps', () => {
    rememberSearch(1, { addressKey: 'pet', results: results(3), scrollTop: 0 })

    rememberScroll(1, 'pet', 120)

    expect(recallSearch(1, 'pet')?.scrollTop).toBe(120)
  })

  it('ignores a scroll position of results that are no longer remembered', () => {
    rememberSearch(1, { addressKey: 'order', results: results(1), scrollTop: 0 })

    rememberScroll(1, 'pet', 120)
    rememberScroll(9, 'pet', 120)

    expect(recallSearch(1, 'order')?.scrollTop).toBe(0)
    expect(recallSearch(9, 'pet')).toBeUndefined()
  })

  it('forgets the tabs that are closed', () => {
    rememberSearch(1, { addressKey: 'pet', results: results(3), scrollTop: 0 })
    rememberSearch(2, { addressKey: 'pet', results: results(7), scrollTop: 0 })

    forgetClosedTabs([2, 5])

    expect(recallSearch(1, 'pet')).toBeUndefined()
    expect(recallSearch(2, 'pet')).toBeDefined()
  })
})
