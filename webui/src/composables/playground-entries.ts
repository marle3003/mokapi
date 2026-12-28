import type { PlaygroundLine } from './playground-api'
import { describeScriptError, type DraftStatus, type PlaygroundScriptError } from './playground-drafts'

// The output of a script as the dashboard shows it: one entry per load, request, message and job run. Pure functions, the
// state is in playground-output.ts.

// A line with the restart of Mokapi it was read in. Run numbers (and seq) start again after a restart.
export interface OutputLine extends PlaygroundLine {
    restart: number
}

// `loaded` and `failed` are the load entries of a run, `event` is what a handler was called for.
export type EntryKind = 'loaded' | 'failed' | 'event'

export interface OutputEntry {
    // the same for an entry as long as it exists, also when lines are added: the key of its opened state
    key: string
    kind: EntryKind
    run: number
    eventId?: string
    // the time of its first line, which also gives the place of the entry
    time: string
    // what the entry shows: not the lines that Mokapi writes itself to say `loaded` or `handled`
    lines: OutputLine[]
    errors: number
}

// Mokapi keeps 500 lines per script, the browser the newest 500 entries.
export const maxEntries = 500

// A cut entry shows this many lines first. One more is still shown in full, `Show 1 more` would save nothing.
const shownLines = 5

// A line of a handler belongs to its event, everything else to the load of its run. A late line of an older run stays in the
// entry of that run, which is why the restart is part of the key.
function keyOf(line: OutputLine): string {
    return line.eventId ? `event:${line.eventId}` : `load:${line.restart}:${line.run}`
}

// The lines of each entry in the order of their first line, which is also the order they arrived in.
function groupLines(lines: OutputLine[]): Map<string, OutputLine[]> {
    const groups = new Map<string, OutputLine[]>()
    for (const line of lines) {
        const key = keyOf(line)
        const group = groups.get(key)
        if (group) {
            group.push(line)
        } else {
            groups.set(key, [line])
        }
    }
    return groups
}

function entryOf(key: string, group: OutputLine[]): OutputEntry {
    const first = group[0]
    const failed = group.some(l => l.kind === 'failed')
    const lines = group.filter(l => l.kind !== 'loaded' && l.kind !== 'handled')
    return {
        key,
        // a load result that has not arrived yet doesn't show: a line before it is the load of its run for now
        kind: first.eventId ? 'event' : failed ? 'failed' : 'loaded',
        run: first.run,
        eventId: first.eventId,
        time: first.time,
        lines,
        errors: lines.filter(l => l.level === 'error').length,
    }
}

// Newest first. An entry never moves, because its place is the one of its first line.
export function entriesOf(lines: OutputLine[]): OutputEntry[] {
    return [...groupLines(lines)].map(([key, group]) => entryOf(key, group)).reverse()
}

// The lines without the entries that are older than the newest `maxEntries`.
export function dropOldestEntries(lines: OutputLine[]): OutputLine[] {
    const groups = groupLines(lines)
    if (groups.size <= maxEntries) {
        return lines
    }
    const dropped = new Set([...groups.keys()].slice(0, groups.size - maxEntries))
    return lines.filter(l => !dropped.has(keyOf(l)))
}

export interface CutRow {
    line: OutputLine
    // the lines left out right before this one, which is an error
    hiddenBefore: number
}

export interface CutLines {
    rows: CutRow[]
    // everything that is left out now, what `Show 22 more` says
    hidden: number
    // more than 6 lines: there is a button to open and close
    expandable: boolean
}

// Up to 6 lines are shown in full. Longer, the first 5 and every error are shown.
export function cutLines(lines: OutputLine[], opened: boolean): CutLines {
    const isLeftOut = (line: OutputLine, index: number) => index >= shownLines && line.level !== 'error'
    // nothing to open if the errors are all that would be left out
    const expandable = lines.length > shownLines + 1 && lines.some(isLeftOut)
    const rows: CutRow[] = []
    let last = -1
    lines.forEach((line, index) => {
        if (expandable && !opened && isLeftOut(line, index)) {
            return
        }
        rows.push({ line, hiddenBefore: index - last - 1 })
        last = index
    })
    return { rows, hidden: lines.length - rows.length, expandable }
}

// What the output says without an entry. A script that is off or in the demo can't write anything.
export function emptyOutputOf(mode: 'ready' | 'off' | 'demo', status: DraftStatus): { title: string, text: string } {
    if (mode !== 'ready') {
        return { title: 'No output', text: 'Output appears when a script runs.' }
    }
    return status === 'running'
        ? { title: 'Waiting for a request', text: 'The script is active. Send a request to one of your mocks and see here what the script did with it.' }
        : { title: 'Not running', text: 'Run the script. What it logs and every error shows up here.' }
}

// Whether the output tells a running script to wait for a request: nothing was handled since the load. A failed or stopped script
// is not active, it doesn't say so.
export function waitsForRequest(status: DraftStatus, newest?: EntryKind): boolean {
    return status === 'running' && newest === 'loaded'
}

// Mokapi writes the message of a failed load, the position is only known to the script. It belongs to the newest failed load.
export function failureText(line: OutputLine, error?: PlaygroundScriptError): string {
    return error && error.message === line.message ? describeScriptError(error) : line.message
}
