import dayjs from 'dayjs'
import relativeTime from 'dayjs/plugin/relativeTime'
import duration from 'dayjs/plugin/duration'

dayjs.extend(relativeTime)
dayjs.extend(duration)

export function usePrettyDates() {
    function fromNow(value: number): string {
        return dayjs.unix(value).fromNow()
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
    // Full timestamp for the cell tooltip, undefined when there was no activity yet
    function formatLastTitle(value?: number): string | undefined {
        return value ? format(value) : undefined
    }
    function duration(value: number): string{
        const d = dayjs.duration(value)
        if (d.seconds() < 1){
            return d.milliseconds() + ' [ms]'
        } else if (d.minutes() < 1){
            return d.seconds() + ' [sec]'
        }
        return d.minutes() + ' [min]'
    }
    // An open feed has no duration yet
    function requestDuration(data: HttpEventData): string {
        return data.open ? 'open' : duration(data.duration)
    }

    return {fromNow, format, formatShort, formatLast, formatLastTitle, duration, requestDuration}
}