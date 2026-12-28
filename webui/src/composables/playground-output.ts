import dayjs from 'dayjs'
import { computed, onUnmounted, ref, watch } from 'vue'
import { useConnection } from './connection'
import { fetchOutput, type PlaygroundLine } from './playground-api'
import type { PlaygroundScriptError } from './playground-drafts'
import { transformPath } from './site-base'
import { fullViewOf } from './timeline'

// The live part of the playground: the list and the output of the selected script, polled while
// the view is open, and the events that lines link to.

// The refresh manager can't do this: its interval is one for the whole dashboard (off unless the
// route has ?refresh), a playground needs its own short one.
const pollIntervalMs = 1000

interface PlaygroundOutputOptions {
    // the server rejects every call while the playground is off
    enabled: () => boolean
    selected: () => string | undefined
    // asks for the list of the scripts and keeps it (`load` of the drafts)
    loadScripts: () => Promise<void>
}

// What the editor marks: the line of the load error
export interface ErrorMarker {
    line: number
    column?: number
    message: string
}

// `next` is the seq to ask for next time. Clear empties `lines` and keeps `next`.
interface ScriptOutput {
    lines: PlaygroundLine[]
    next: number
}

export type EventLink =
    | { state: 'found', view: NonNullable<ReturnType<typeof fullViewOf>> }
    | { state: 'gone' }

// A load error without a line (0) has nothing to mark.
export function markersOf(error?: PlaygroundScriptError): ErrorMarker[] {
    return error?.line ? [{ line: error.line, column: error.column || undefined, message: error.message }] : []
}

export function formatLineTime(time: string): string {
    return dayjs(time).format('HH:mm:ss')
}

export function usePlaygroundOutput({ enabled, selected, loadScripts }: PlaygroundOutputOptions) {
    const outputs = ref<Record<string, ScriptOutput>>({})
    const events = ref<Record<string, EventLink>>({})
    const requested = new Set<string>()
    let polling = false

    function outputOf(name: string): ScriptOutput {
        // read back: an assignment returns the plain object, whose changes the view doesn't see
        outputs.value[name] ??= { lines: [], next: 0 }
        return outputs.value[name]
    }

    const lines = computed(() => outputs.value[selected() ?? '']?.lines ?? [])

    async function loadEvent(id: string) {
        try {
            const res = await useConnection().monitoredFetch(transformPath(`/api/events/${encodeURIComponent(id)}`))
            const view = res.ok ? fullViewOf(await res.json()) : undefined
            events.value[id] = view ? { state: 'found', view } : { state: 'gone' }
        } catch {
            // unreachable: the next poll asks again
            requested.delete(id)
        }
    }

    // Every event is loaded once, also when several lines belong to it.
    async function resolveEvents(shown: PlaygroundLine[]) {
        const ids = new Set(shown.map(l => l.eventId).filter((id): id is string => !!id && !requested.has(id)))
        ids.forEach(id => requested.add(id))
        await Promise.all([...ids].map(loadEvent))
    }

    async function pollOutput(name: string) {
        const output = outputOf(name)
        const result = await fetchOutput(name, output.next)
        if (!result) {
            // stopped: the lines stay, a new run starts counting again
            output.next = 0
            return
        }
        // a handled line has no message to show and its event is not worth a request
        output.lines.push(...result.lines.filter(l => l.kind !== 'handled'))
        output.next = result.next
        await resolveEvents(output.lines)
    }

    async function poll() {
        // a slow answer must not pile up requests
        if (!enabled() || polling) {
            return
        }
        polling = true
        try {
            await loadScripts()
            const name = selected()
            if (name) {
                await pollOutput(name)
            }
        } catch {
            // Mokapi is not reachable or refuses: the connection banner reports it, the next tick tries again
        } finally {
            polling = false
        }
    }

    function clear() {
        const name = selected()
        if (name) {
            outputOf(name).lines.splice(0)
        }
    }

    const timer = setInterval(poll, pollIntervalMs)
    onUnmounted(() => clearInterval(timer))
    watch(selected, poll)
    poll()

    return { lines, clear, refresh: poll, eventOf: (id: string): EventLink | undefined => events.value[id] }
}
