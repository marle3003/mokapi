// How the dashboard shows the `failure` of an event, for every protocol and the overview.

import { firstViolationReason, type EventValidation } from '@/composables/validation-errors'

// The status of a failure whose handler threw an error, as Mokapi writes it in
// engine/common/failure.go. The client may have got a normal response.
export const scriptErrorStatus = 'Script error'

// a 4xx is a mistake of the client, everything else is an error
export type Tone = 'warning' | 'error'

export function failureTone(status: string): Tone {
    return /^4\d\d\b/.test(status) ? 'warning' : 'error'
}

// The failure of an event with the reason that a row shows: of a failed validation the first violation.
export function rowFailure(event: ServiceEvent): EventFailure | undefined {
    const { failure } = event
    const data = event.data as EventValidation | undefined
    if (!failure || !data?.validationErrors) {
        return failure
    }
    return { ...failure, reason: firstViolationReason(data) }
}

// The reason line of a row: the prefix stands out from the text.
export interface FailureReason {
    prefix?: string
    text: string
}

// What a row says below a failed entry. A status column already names the status, only a script
// error is named as well, because the column can say success then. Undefined if there is nothing to
// add to the column.
// `failedIn` is the protocol of an effect that failed while its root did not: it stands in front, the column
// belongs to the root and says nothing about the effect. A failure is never invisible then, without a reason
// the status takes its place.
export function failureReason({ status, reason }: EventFailure, hasStatusColumn: boolean, failedIn?: string): FailureReason | undefined {
    if (failedIn) {
        const named = reason && status !== scriptErrorStatus ? failedIn : `${failedIn}: ${status}`
        return reason ? { prefix: `${named}:`, text: reason } : { prefix: named, text: '' }
    }
    if (hasStatusColumn && status !== scriptErrorStatus) {
        return reason ? { text: reason } : undefined
    }
    return reason ? { prefix: `${status}:`, text: reason } : { prefix: status, text: '' }
}

// The reason line as one text, e.g. for a tooltip.
export function reasonLine({ prefix, text }: FailureReason): string {
    return [prefix, text].filter(Boolean).join(' ')
}

// The color of a status column: only where the status itself is the failure, so not after a script
// error.
export function failedStatusTone(failure: EventFailure | undefined): Tone | undefined {
    return failure && failure.status !== scriptErrorStatus ? failureTone(failure.status) : undefined
}
