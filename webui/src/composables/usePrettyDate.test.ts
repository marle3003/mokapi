import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import dayjs from 'dayjs'
import { formatClock, formatDuration, usePrettyDates } from './usePrettyDate'

describe('formatShort', () => {
    const { formatShort } = usePrettyDates()

    beforeEach(() => {
        vi.useFakeTimers()
        vi.setSystemTime(new Date(2026, 11, 15, 14, 30, 0))
    })
    afterEach(() => {
        vi.useRealTimers()
    })

    function unix(year: number, month: number, day: number, h: number, m: number, s: number) {
        return dayjs(new Date(year, month - 1, day, h, m, s)).unix()
    }

    it('shows only the time for a request today', () => {
        expect(formatShort(unix(2026, 12, 15, 9, 5, 7))).toBe('09:05:07')
    })

    it('shows month, day and time without seconds for an earlier day of this year', () => {
        expect(formatShort(unix(2026, 11, 30, 22, 7, 6))).toBe('11-30 22:07')
    })

    it('shows only the date for an earlier year', () => {
        expect(formatShort(unix(2025, 11, 30, 22, 7, 6))).toBe('2025-11-30')
    })

    it('treats the last second of yesterday as an earlier day', () => {
        vi.setSystemTime(new Date(2026, 11, 15, 0, 0, 1))
        expect(formatShort(unix(2026, 12, 14, 23, 59, 59))).toBe('12-14 23:59')
        expect(formatShort(unix(2026, 12, 15, 0, 0, 0))).toBe('00:00:00')
    })

    it('shows the date for the last day of the previous year just after new year', () => {
        vi.setSystemTime(new Date(2027, 0, 1, 0, 0, 1))
        expect(formatShort(unix(2026, 12, 31, 23, 59, 59))).toBe('2026-12-31')
    })
})

describe('formatLast', () => {
    const { formatLast, formatLastTitle } = usePrettyDates()

    beforeEach(() => {
        vi.useFakeTimers()
        vi.setSystemTime(new Date(2026, 11, 15, 14, 30, 0))
    })
    afterEach(() => {
        vi.useRealTimers()
    })

    const unix = (year: number, month: number, day: number, h: number, m: number, s: number) =>
        dayjs(new Date(year, month - 1, day, h, m, s)).unix()

    it('shows a dash when there was no activity yet', () => {
        expect(formatLast(undefined)).toBe('-')
        expect(formatLast(0)).toBe('-')
    })

    it('shows only the time for activity today', () => {
        expect(formatLast(unix(2026, 12, 15, 9, 5, 7))).toBe('09:05:07')
    })

    it('shows month, day and time for activity earlier this year', () => {
        expect(formatLast(unix(2026, 11, 30, 22, 7, 6))).toBe('11-30 22:07')
    })

    it('shows only the date for activity in an earlier year', () => {
        expect(formatLast(unix(2025, 11, 30, 22, 7, 6))).toBe('2025-11-30')
    })

    it('uses the full timestamp as title', () => {
        expect(formatLastTitle(unix(2025, 11, 30, 22, 7, 6))).toBe('2025-11-30 22:07:06')
    })

    it('has no title when there was no activity yet', () => {
        expect(formatLastTitle(undefined)).toBeUndefined()
        expect(formatLastTitle(0)).toBeUndefined()
    })
})

describe('formatLastOrNever', () => {
    const { formatLastOrNever } = usePrettyDates()

    beforeEach(() => {
        vi.useFakeTimers()
        vi.setSystemTime(new Date(2026, 11, 15, 14, 30, 0))
    })
    afterEach(() => {
        vi.useRealTimers()
    })

    it('says never when there was no activity yet', () => {
        expect(formatLastOrNever(undefined)).toBe('never')
        expect(formatLastOrNever(0)).toBe('never')
    })

    it('shows activity like formatLast does', () => {
        const yesterdayNoon = dayjs(new Date(2026, 11, 14, 12, 0, 0)).unix()

        expect(formatLastOrNever(yesterdayNoon)).toBe('12-14 12:00')
    })
})

describe('duration', () => {
    const { duration } = usePrettyDates()

    it.each([
        [0, '0 [ms]'],
        [999, '999 [ms]'],
        [1000, '1 [sec]'],
        [59999, '59 [sec]'],
        [60000, '1 [min]'],
        [61000, '1 [min]'],
        [3600000, '60 [min]'],
        [5400000, '90 [min]'],
    ])('shows %i ms as %s', (value, expected) => {
        expect(duration(value)).toBe(expected)
    })
})

describe('requestDuration', () => {
    const { requestDuration } = usePrettyDates()

    it('shows the duration of a finished request', () => {
        expect(requestDuration({ duration: 305 } as HttpEventData)).toBe('305 [ms]')
    })

    it('shows open for a request whose feed is still open', () => {
        expect(requestDuration({ duration: 0, open: true } as HttpEventData)).toBe('open')
    })

    it('shows the duration when open is false', () => {
        expect(requestDuration({ duration: 12, open: false } as HttpEventData)).toBe('12 [ms]')
    })
})

describe('fromNow', () => {
    const { fromNow } = usePrettyDates()

    beforeEach(() => {
        vi.useFakeTimers()
        vi.setSystemTime(new Date(2026, 11, 15, 14, 30, 0))
    })
    afterEach(() => {
        vi.useRealTimers()
    })

    const minutesAgo = (minutes: number) => dayjs().subtract(minutes, 'minute').unix()

    it('says how long ago it was', () => {
        expect(fromNow(minutesAgo(38))).toBe('38 minutes ago')
    })

    it('leaves out the suffix if only the length of time is asked for', () => {
        expect(fromNow(minutesAgo(38), true)).toBe('38 minutes')
    })
})

describe('formatClock', () => {
    it('adds the date to a time of another day', () => {
        const today = dayjs('2026-02-14T12:00:00').valueOf()

        expect(formatClock('2026-02-14T09:12:04', today)).toBe('09:12:04')
        expect(formatClock('2026-02-13T09:12:04', today)).toBe('02-13 09:12:04')
    })
})

describe('formatDuration', () => {
    it.each([
        [0, '0 ms'], [999, '999 ms'], [1000, '1.0 s'], [1204, '1.2 s'], [59999, '59.9 s'], [60000, '1 min'], [150000, '2 min'],
    ])('writes %s ms as "%s"', (ms, text) => {
        expect(formatDuration(ms)).toBe(text)
    })
})
