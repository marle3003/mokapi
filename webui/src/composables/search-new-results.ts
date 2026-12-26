import type { SearchAnswer, SearchResultItem } from './search'

// What the search knows about the recorded events it has shown: the first page of its search. A check asks again for
// the recorded events and counts those that are not part of it.
export interface Baseline {
    // the events of the page
    ids: string[]
    // the page holds everything that was found. Else there are older events that are not loaded.
    complete: boolean
    // the time of the last event of the page that the event store still keeps
    oldest?: string
}

// How many events more than the shown ones a check asks for: one page of new results and one more to know that there are
// more than that.
const checkedBeyondPage = 21
// the notice counts up to a page of results
const countedUpTo = 20

const idOf = (item: SearchResultItem) => item.params.id

export function baselineOf(answer: SearchAnswer): Baseline {
    const results = answer.results ?? []
    const kept = results.filter(item => item.event)
    return {
        ids: results.map(idOf),
        complete: answer.total <= results.length,
        oldest: kept[kept.length - 1]?.event!.time,
    }
}

// The limit has to include the shown events. A request that ended late keeps its start time and can stand between them,
// with a smaller limit it would be cut off as soon as a few newer events are above it.
export function newResultsLimit(baseline: Baseline): number {
    return baseline.ids.length + checkedBeyondPage
}

// New are the recorded events that are not shown and later than the oldest shown one. Without older events that are not
// loaded (`complete`), every event that is not shown is new. The total is not used: in a full event store each new event
// removes an old one and it stays the same.
export function countNewResults(baseline: Baseline, check: SearchAnswer): number {
    const shown = new Set(baseline.ids)
    const isCandidate = ({ event }: SearchResultItem) =>
        event !== undefined && !shown.has(event.id) && (baseline.complete || (baseline.oldest !== undefined && isLater(event.time, baseline.oldest)))
    return (check.results ?? []).filter(isCandidate).length
}

export function newResultsText(count: number): string {
    if (count > countedUpTo) {
        return `${countedUpTo}+ new results`
    }
    return count === 1 ? '1 new result' : `${count} new results`
}

// Times are RFC 3339 with up to nanoseconds, which a Date doesn't hold: the seconds are compared first, then the fraction.
function isLater(time: string, than: string): boolean {
    const [seconds, fraction] = splitFraction(time)
    const [thanSeconds, thanFraction] = splitFraction(than)
    return seconds !== thanSeconds ? seconds > thanSeconds : fraction > thanFraction
}

function splitFraction(time: string): [number, string] {
    const fraction = /\.(\d+)/.exec(time)?.[1] ?? ''
    return [Date.parse(time.replace(/\.\d+/, '')), fraction.padEnd(9, '0')]
}
