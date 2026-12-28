import { describeScriptError, type PlaygroundScriptError } from './playground-drafts'
import { formatLineTime } from './playground-output'

// What the user is told above the editor, in the order of the table of the spec. A pure function of what the view knows.

export interface NoticeInput {
    // whether Mokapi can run scripts: the option is off, or this is the recorded demo
    mode: 'ready' | 'off' | 'demo'
    // the load error of the running version
    error?: PlaygroundScriptError
    // the script differs from the version that runs
    changed: boolean
    // when the running version was loaded, unknown for a script that another tab started
    loaded?: string
    // why the last run, stop or delete was rejected
    rejection?: string
}

// `alert` interrupts, `status` says that something changed, `note` is a standing fact
interface Base { role: 'alert' | 'status' | 'note', text: string }
export type Notice =
    | (Base & { kind: 'failed', title: string, line?: number })
    | (Base & { kind: 'changed' })
    | (Base & { kind: 'rejected' })
    | (Base & { kind: 'off', command: string })
    | (Base & { kind: 'demo' })

export const optionCommand = 'mokapi --api-playground'

function changedText(loaded?: string): string {
    const version = loaded ? `the version of ${formatLineTime(loaded)}` : 'the version before your changes'
    return `You changed the script. Mokapi still runs ${version}.`
}

export function noticesOf({ mode, error, changed, loaded, rejection }: NoticeInput): Notice[] {
    const notices: Notice[] = []
    if (error) {
        // a line 0 is how the server says that it doesn't know the line
        notices.push({ kind: 'failed', role: 'alert', title: 'Script failed', text: describeScriptError(error), ...(error.line ? { line: error.line } : {}) })
    } else if (changed) {
        notices.push({ kind: 'changed', role: 'status', text: changedText(loaded) })
    }
    if (rejection) {
        notices.push({ kind: 'rejected', role: 'alert', text: rejection })
    }
    if (mode === 'off') {
        notices.push({ kind: 'off', role: 'note', text: 'Running scripts is turned off. Restart Mokapi with', command: optionCommand })
    }
    if (mode === 'demo') {
        notices.push({ kind: 'demo', role: 'note', text: "Scripts can't run in the demo. You can edit and download them." })
    }
    return notices
}
