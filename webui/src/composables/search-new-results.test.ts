import { describe, expect, it } from 'vitest'
import type { SearchAnswer, SearchResultItem } from './search'
import { baselineOf, countNewResults, newResultsLimit, newResultsText } from './search-new-results'

// a recorded result with its event, `second` is the time (later is newer)
const recorded = (id: string, second: number, fraction = ''): SearchResultItem => {
  const time = `2024-05-01T10:00:${String(second).padStart(2, '0')}${fraction}+02:00`
  return {
    type: 'Event', title: id, fragments: [], params: { type: 'event', id, 'traits.namespace': 'http' }, time,
    event: { id, time, data: {}, traits: { namespace: 'http' } } as unknown as ServiceEvent,
  }
}

// a result whose event the store doesn't keep any more
const evicted = (id: string): SearchResultItem => ({ ...recorded(id, 0), event: undefined })

const answer = (results: SearchResultItem[], total = results.length): SearchAnswer => ({ results: results.length ? results : null, total })

describe('the baseline of a search', () => {
  it('holds the ids and the oldest time of the page', () => {
    const baseline = baselineOf(answer([recorded('c', 30), recorded('b', 20), recorded('a', 10)]))

    expect(baseline).toEqual({ ids: ['c', 'b', 'a'], complete: true, oldest: '2024-05-01T10:00:10+02:00' })
  })

  it('is not complete if the search found more than the page holds', () => {
    expect(baselineOf(answer([recorded('b', 20), recorded('a', 10)], 7)).complete).toBe(false)
  })

  it('takes the last event that is still kept as the oldest', () => {
    const baseline = baselineOf(answer([recorded('c', 30), recorded('b', 20), evicted('a')], 3))

    expect(baseline.oldest).toBe('2024-05-01T10:00:20+02:00')
    expect(baseline.ids).toEqual(['c', 'b', 'a'])
  })

  it('is complete and empty after a search without recorded results', () => {
    expect(baselineOf(answer([]))).toEqual({ ids: [], complete: true, oldest: undefined })
  })
})

describe('how many results a check asks for', () => {
  it('is the shown events and 21 more, so that a late event is not cut off', () => {
    expect(newResultsLimit(baselineOf(answer([recorded('b', 20), recorded('a', 10)], 9)))).toBe(23)
    expect(newResultsLimit(baselineOf(answer([])))).toBe(21)
  })
})

describe('the new results', () => {
  const shown = (total = 2) => baselineOf(answer([recorded('b', 20), recorded('a', 10)], total))

  it('are the events that are later than the shown ones', () => {
    const check = answer([recorded('d', 40), recorded('c', 30), recorded('b', 20), recorded('a', 10)], 4)

    expect(countNewResults(shown(), check)).toBe(2)
  })

  it('are none if nothing arrived', () => {
    expect(countNewResults(shown(), answer([recorded('b', 20), recorded('a', 10)]))).toBe(0)
  })

  it('include a late event between the shown ones, also with several newer events above it', () => {
    // a request that ended late keeps its start time, so it stands between the shown events
    const check = answer([recorded('n3', 50), recorded('n2', 40), recorded('n1', 30), recorded('b', 20), recorded('late', 15), recorded('a', 10)])

    expect(countNewResults(shown(5), check)).toBe(4)
  })

  it('leave out a late event that started before the oldest shown one if older results are not loaded', () => {
    const check = answer([recorded('n1', 30), recorded('b', 20), recorded('a', 10), recorded('late', 5)], 9)

    expect(countNewResults(shown(9), check)).toBe(1)
  })

  it('leave out older results that are not loaded', () => {
    // 2 of 9 are shown, the check holds older ones that the list does not show yet
    const check = answer([recorded('b', 20), recorded('a', 10), recorded('z', 5), recorded('y', 4)], 9)

    expect(countNewResults(shown(9), check)).toBe(0)
  })

  it('leave out an event with exactly the time of the oldest shown one', () => {
    const check = answer([recorded('same', 10), recorded('b', 20), recorded('a', 10)], 9)

    expect(countNewResults(shown(9), check)).toBe(0)
  })

  it('compare times down to the nanosecond, also with other offsets', () => {
    const baseline = baselineOf(answer([recorded('a', 10, '.123456789')], 5))

    expect(countNewResults(baseline, answer([recorded('x', 10, '.123456790')], 5))).toBe(1)
    expect(countNewResults(baseline, answer([recorded('y', 10, '.12345678')], 5))).toBe(0)
    expect(countNewResults(baseline, answer([recorded('z', 10, '.2')], 5))).toBe(1)
    expect(countNewResults(baseline, answer([{ ...recorded('w', 0), event: { ...recorded('w', 0).event!, time: '2024-05-01T08:00:11Z' } }], 5))).toBe(1)
    expect(countNewResults(baseline, answer([{ ...recorded('v', 0), event: { ...recorded('v', 0).event!, time: '2024-05-01T08:00:10Z' } }], 5))).toBe(0)
  })

  it('leave out a result without its event', () => {
    expect(countNewResults(shown(), answer([evicted('gone'), recorded('b', 20), recorded('a', 10)]))).toBe(0)
  })

  it('are counted right in a full event store, where the total stays the same', () => {
    // 2 events were evicted for 2 new ones: the total is 2 as before
    const check = answer([recorded('d', 40), recorded('c', 30)], 2)

    expect(countNewResults(shown(), check)).toBe(2)
  })

  it('are all events if all shown ones were evicted', () => {
    const check = answer([recorded('d', 40), recorded('c', 30)], 2)

    expect(countNewResults(shown(), check)).toBe(2)
    expect(countNewResults(shown(2), answer([recorded('n', 5)]))).toBe(1)
  })

  it('are all events after a search without recorded results', () => {
    expect(countNewResults(baselineOf(answer([])), answer([recorded('b', 20), recorded('a', 10)]))).toBe(2)
  })

  it('are none without an oldest time if the page was not complete', () => {
    const baseline = baselineOf(answer([evicted('b'), evicted('a')], 9))

    expect(baseline.oldest).toBeUndefined()
    expect(countNewResults(baseline, answer([recorded('n', 90), recorded('m', 80)], 9))).toBe(0)
  })

  it('are none if the check found nothing', () => {
    expect(countNewResults(shown(), answer([]))).toBe(0)
  })
})

describe('the text of the notice', () => {
  it('names one result', () => {
    expect(newResultsText(1)).toBe('1 new result')
  })

  it('counts up to 20', () => {
    expect(newResultsText(2)).toBe('2 new results')
    expect(newResultsText(20)).toBe('20 new results')
  })

  it('says 20+ above that', () => {
    expect(newResultsText(21)).toBe('20+ new results')
    expect(newResultsText(41)).toBe('20+ new results')
  })
})
