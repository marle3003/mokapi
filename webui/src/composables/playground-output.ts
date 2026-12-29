import dayjs from 'dayjs'
import { computed, onUnmounted, reactive, watch, type ComputedRef, type WritableComputedRef } from 'vue'
import { useConnection } from './connection'
import { fetchOutput, type PlaygroundLine } from './playground-api'
import { cutLines, dropOldestEntries, entriesOf, type CutLines, type OutputEntry, type OutputLine } from './playground-entries'
import type { PlaygroundScriptError } from './playground-drafts'
import { transformPath } from './site-base'
import type { ReadingPlace } from './use-kept-scroll'
import { outputEventOf, type OutputEvent } from './timeline'

// The live part of the playground: the output of the selected script, polled while the view is open, and the events that its
// entries are about. The state is per script and lives in this module: the view is mounted again with every address and tab
// switch, and output, opened entries and scroll position have to survive that. A reload of the page only brings back what Mokapi
// still has.

// The refresh manager can't do this: its interval is one for the whole dashboard (off unless the route has ?refresh), a
// playground needs its own short one.
const pollIntervalMs = 1000

// Mokapi writes the lines of an entry, but the event of a request is only there when its handler has ended. A 404 is pending
// until this long after the last line of the entry.
const eventWaitMs = 30_000

interface PlaygroundOutputOptions {
    // the server rejects every call while the playground is off
    enabled: () => boolean
    selected: () => string | undefined
    // asks for the list of the scripts and keeps it (`load` of the drafts)
    loadScripts: () => Promise<void>
    // the names of all scripts the view knows. Output of a script that isn't one anymore is forgotten.
    scriptNames: () => string[]
}

// What the editor marks: the line of the load error
export interface ErrorMarker {
    line: number
    column?: number
    message: string
}

// What the browser keeps of a script. `next` is the seq to ask for next time: Mokapi numbers the lines of all scripts and a stop
// doesn't reset it, so it stays across a stop and a run.
interface ScriptOutput {
    lines: OutputLine[]
    next: number
    // how often a restart of Mokapi was seen: run numbers and seq start again then
    restart: number
    // counts every clear, an answer that was asked for before it must not bring back what was cleared
    cleared: number
    opened: Set<string>
    place: ReadingPlace
}

type EventState =
    | { state: 'found', event: OutputEvent }
    // Mokapi doesn't have the event (yet)
    | { state: 'pending' }
    | { state: 'gone' }

// An entry for the view: what the entries say and what is known about their event. Without `event` and `gone` the event is
// pending: the entry shows its time and lines without a title.
export interface ShownEntry extends OutputEntry {
    opened: boolean
    cut: CutLines
    event?: OutputEvent
    gone: boolean
}

const outputs = reactive<Record<string, ScriptOutput>>({})
// by event id: an event belongs to no script, two scripts can handle the same one
const events = reactive<Record<string, EventState>>({})
// when the browser read the last line of an event, to wait for it without comparing the clock of the server with its own
const lastLineRead = new Map<string, number>()
// the poll of every mounted view is the same poll
let polling = false

// A load error without a line (0) has nothing to mark.
export function markersOf(error?: PlaygroundScriptError): ErrorMarker[] {
    return error?.line ? [{ line: error.line, column: error.column || undefined, message: error.message }] : []
}

export function formatLineTime(time: string): string {
    return dayjs(time).format('HH:mm:ss')
}

function outputOf(name: string): ScriptOutput {
    outputs[name] ??= { lines: [], next: 0, restart: 0, cleared: 0, opened: new Set(), place: { top: 0 } }
    return outputs[name]
}

const linesOf = (output: ScriptOutput, eventId: string) => output.lines.filter(l => l.eventId === eventId)

// State that belongs to entries that are not there anymore (cleared, dropped, deleted script) is not kept.
function forgetWhatIsGone(output?: ScriptOutput) {
    if (output) {
        const keys = new Set(entriesOf(output.lines).map(e => e.key))
        output.opened.forEach(key => keys.has(key) || output.opened.delete(key))
    }
    const referenced = new Set(Object.values(outputs).flatMap(o => o.lines.map(l => l.eventId)))
    for (const id of Object.keys(events)) {
        if (!referenced.has(id)) {
            delete events[id]
            lastLineRead.delete(id)
        }
    }
}

// Mokapi doesn't tell how old an event is. The entry is old enough if its last line is that much older than the newest line
// (both times are Mokapi's), or if the browser read it that long ago.
function isOldEnough(output: ScriptOutput, eventId: string): boolean {
    const own = linesOf(output, eventId)
    const newest = output.lines[output.lines.length - 1]
    return Date.parse(newest.time) - Date.parse(own[own.length - 1].time) > eventWaitMs
        || Date.now() - lastLineRead.get(eventId)! > eventWaitMs
}

async function loadEvent(output: ScriptOutput, id: string) {
    try {
        const res = await useConnection().monitoredFetch(transformPath(`/api/events/${encodeURIComponent(id)}`))
        // cleared or dropped while the request was on its way. Another script that has the event asks for itself.
        if (linesOf(output, id).length === 0) {
            return
        }
        if (res.ok) {
            events[id] = { state: 'found', event: outputEventOf(await res.json()) }
        } else if (res.status === 404) {
            events[id] = { state: isOldEnough(output, id) ? 'gone' : 'pending' }
        }
        // every other answer: the next poll asks again, it never means that the event is gone
    } catch {
        // unreachable: the next poll asks again
    }
}

// An event is loaded until it is found or gone, once it is there it stays as it is.
async function resolveEvents(output: ScriptOutput) {
    const ids = new Set(output.lines.map(l => l.eventId).filter((id): id is string => !!id && (!events[id] || events[id].state === 'pending')))
    await Promise.all([...ids].map(id => loadEvent(output, id)))
}

function append(output: ScriptOutput, lines: PlaygroundLine[]) {
    const now = Date.now()
    lines.forEach(l => l.eventId && lastLineRead.set(l.eventId, now))
    output.lines = dropOldestEntries([...output.lines, ...lines.map(l => ({ ...l, restart: output.restart }))])
    forgetWhatIsGone(output)
}

export function usePlaygroundOutput({ enabled, selected, loadScripts, scriptNames }: PlaygroundOutputOptions) {
    const output = computed(() => {
        const name = selected()
        return name ? outputs[name] : undefined
    })

    const entries: ComputedRef<ShownEntry[]> = computed(() => {
        const shown = output.value
        return entriesOf(shown?.lines ?? []).map((entry): ShownEntry => {
            const opened = !!shown?.opened.has(entry.key)
            const state = entry.eventId ? events[entry.eventId] : undefined
            return { ...entry, opened, cut: cutLines(entry.lines, opened), event: state?.state === 'found' ? state.event : undefined, gone: state?.state === 'gone' }
        })
    })

    async function pollOutput(name: string) {
        const state = outputOf(name)
        const cleared = state.cleared
        const result = await fetchOutput(name, state.next)
        // deleted or renamed while the request was on its way
        if (!scriptNames().includes(name)) {
            return
        }
        if (result && result.next < state.next) {
            // Mokapi was restarted and counts from the start: what the browser has stays, the script is read again
            state.restart++
            state.next = 0
            return pollOutput(name)
        }
        // a script that doesn't run (anymore) keeps its output, Mokapi drops it with the stop
        if (result) {
            state.next = result.next
            append(state, cleared === state.cleared ? result.lines : [])
        }
        await resolveEvents(state)
    }

    async function poll() {
        // a slow answer must not pile up requests
        if (!enabled() || polling) {
            return
        }
        polling = true
        try {
            await loadScripts()
            forgetScripts()
            const name = selected()
            if (name && scriptNames().includes(name)) {
                await pollOutput(name)
            }
        } catch {
            // Mokapi is not reachable or refuses: the connection banner reports it, the next tick tries again
        } finally {
            polling = false
        }
    }

    function forgetScripts() {
        const names = scriptNames()
        Object.keys(outputs).filter(name => !names.includes(name)).forEach(name => delete outputs[name])
        forgetWhatIsGone()
    }

    function clear() {
        const cleared = output.value
        if (cleared) {
            cleared.lines = []
            cleared.cleared++
            forgetWhatIsGone(cleared)
        }
    }

    function toggle(key: string) {
        const opened = output.value?.opened
        if (opened && !opened.delete(key)) {
            opened.add(key)
        }
    }

    const place: WritableComputedRef<ReadingPlace> = computed({
        get: () => output.value?.place ?? { top: 0 },
        set: (value) => { if (output.value) output.value.place = value },
    })

    const timer = setInterval(poll, pollIntervalMs)
    onUnmounted(() => clearInterval(timer))
    watch(selected, poll)
    poll()

    return {
        entries,
        errors: computed(() => entries.value.reduce((sum, e) => sum + e.errors, 0)),
        place,
        toggle,
        clear,
        refresh: poll,
    }
}
