// What the Configs view says about a file with a load error
import type { ConfigEntry } from '@/composables/config-provider'
import { formatClock } from '@/composables/usePrettyDate'

export interface ConfigErrorText {
    title: string
    // the first line of the reason, for the list
    summary: string
    // why it failed, all lines
    reason: string
    // what Mokapi does now and how to go on
    text: string
    // of the first error, missing if unknown
    line?: number
}

const script = /\.(js|cjs|mjs|ts|lua)$/i

export function configError({ config, name }: ConfigEntry, now: number): ConfigErrorText | undefined {
    const error = config.error
    if (!error) {
        return undefined
    }
    const reason = (error.line ? `Line ${error.line}: ` : '') + error.message
    return {
        ...state(script.test(name.split('?')[0]), error.activeSince, now),
        summary: reason.split('\n')[0],
        reason,
        ...(error.line ? { line: error.line } : {}),
    }
}

function state(isScript: boolean, activeSince: string | undefined, now: number): { title: string, text: string } {
    if (isScript) {
        return {
            title: 'Script failed',
            text: 'Only what the script registered before the error is active. Fix the file and save it, Mokapi runs it again.',
        }
    }
    if (activeSince) {
        return {
            title: 'Last change not applied',
            text: `Mokapi still uses the version of ${formatClock(activeSince, now)}. Fix the file and save it, Mokapi reloads it.`,
        }
    }
    return { title: 'Not loaded', text: 'Nothing in this file is active. Fix the file and save it, Mokapi reloads it.' }
}
