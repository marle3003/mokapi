// How the dashboard shows the `failure` of an event, for every protocol and the overview.

// The status of a failure whose handler threw an error, as Mokapi writes it in
// engine/common/failure.go. The client may have got a normal response.
export const scriptErrorStatus = 'Script error'

// a 4xx is a mistake of the client, everything else is an error
export type Tone = 'warning' | 'error'

export function failureTone(status: string): Tone {
    return /^4\d\d\b/.test(status) ? 'warning' : 'error'
}

// The reason line of a row: the prefix stands out from the text.
export interface FailureReason {
    prefix?: string
    text: string
}

// What a row says below a failed entry. A status column already names the status, only a script
// error is named as well, because the column can say success then. Undefined if there is nothing to
// add to the column.
export function failureReason({ status, reason }: EventFailure, hasStatusColumn: boolean): FailureReason | undefined {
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
