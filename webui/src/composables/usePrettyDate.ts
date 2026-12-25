import dayjs from 'dayjs'
import relativeTime from 'dayjs/plugin/relativeTime'

dayjs.extend(relativeTime)

// the time of day, with the date if it isn't today
export function formatClock(time: string | number, now: number): string {
    const date = dayjs(time)
    return date.format(date.isSame(now, 'day') ? 'HH:mm:ss' : 'MM-DD HH:mm:ss')
}

// `305 ms`, `1.2 s` or `2 min`, truncated like the other durations
export function formatDuration(ms: number): string {
    if (ms < 1000) {
        return `${ms} ms`
    }
    if (ms < 60000) {
        return `${(Math.floor(ms / 100) / 10).toFixed(1)} s`
    }
    return `${Math.floor(ms / 60000)} min`
}

export function usePrettyDates() {
    // `withoutSuffix` leaves out "ago": the length of time alone, such as an uptime
    function fromNow(value: number, withoutSuffix?: boolean): string {
        return dayjs.unix(value).fromNow(withoutSuffix)
    }
    function format(value: number | string): string {
        if (typeof value == 'string') {
            return dayjs(value).format('YYYY-MM-DD HH:mm:ss')
        }
        return dayjs.unix(value).format('YYYY-MM-DD HH:mm:ss')
    }
    // Compact form for table cells: the closer the request, the less date is needed.
    function formatShort(value: number): string {
        const date = dayjs.unix(value)
        const now = dayjs()
        if (date.isSame(now, 'day')) {
            return date.format('HH:mm:ss')
        }
        if (date.isSame(now, 'year')) {
            return date.format('MM-DD HH:mm')
        }
        return date.format('YYYY-MM-DD')
    }
    // '-' when there was no activity yet (falsy timestamp), otherwise the short form
    function formatLast(value?: number): string {
        return value ? formatShort(value) : '-'
    }
    // `never` where a service list or a table says that nothing happened yet, otherwise the short form
    function formatLastOrNever(value?: number): string {
        return value ? formatShort(value) : 'never'
    }
    // Full timestamp for the cell tooltip, undefined when there was no activity yet
    function formatLastTitle(value?: number): string | undefined {
        return value ? format(value) : undefined
    }
    // The unit follows the total length, values are truncated to whole units.
    function duration(value: number): string{
        if (value < 1000){
            return value + ' [ms]'
        } else if (value < 60000){
            return Math.floor(value / 1000) + ' [sec]'
        }
        return Math.floor(value / 60000) + ' [min]'
    }
    // An open feed has no duration yet
    function requestDuration(data: HttpEventData): string {
        return data.open ? 'open' : duration(data.duration)
    }

    return {fromNow, format, formatShort, formatLast, formatLastOrNever, formatLastTitle, duration, requestDuration}
}