import { computed, ref } from 'vue'
import { useLocalStorage } from './local-storage'

export interface PlaygroundScriptError {
    message: string
    line?: number
    column?: number
}

// An entry of GET /api/playground/scripts.
export interface PlaygroundScript {
    name: string
    source: string
    status: 'running' | 'error'
    // number of the current run
    run: number
    // when the current run was loaded or failed, missing until then
    loaded?: string
    error?: PlaygroundScriptError
}

// What the user reads about a failed load: the line first, if Mokapi knows it.
export function describeScriptError({ message, line }: PlaygroundScriptError): string {
    return line ? `Line ${line}: ${message}` : message
}

// What the start page and the switcher show of a script.
export interface ScriptSummary {
    name: string
    status: DraftStatus
    // differs from the version that runs in Mokapi
    changed: boolean
    // why a failed script failed
    reason?: string
}

export interface Draft {
    name: string
    source: string
}

export type DraftStatus = PlaygroundScript['status'] | 'stopped'

// The same rule as the server (runtime/runtime_playground.go).
const scriptName = /^[A-Za-z0-9._-]+\.(js|ts)$/

export function validateScriptName(name: string, existing: string[]): string | undefined {
    if (!scriptName.test(name)) {
        return 'The name may contain letters, digits, ".", "_" and "-" and must end with .js or .ts'
    }
    if (existing.includes(name)) {
        return `A script named ${name} already exists`
    }
}

// The proposal, or with a number before the extension (`orders-2.ts`) if the name is taken
export function uniqueScriptName(proposal: string, existing: string[]): string {
    const dot = proposal.lastIndexOf('.')
    let name = proposal
    for (let n = 2; existing.includes(name); n++) {
        name = `${proposal.slice(0, dot)}-${n}${proposal.slice(dot)}`
    }
    return name
}

export function downloadOf(draft: Draft) {
    const contentType = draft.name.endsWith('.ts') ? 'application/typescript' : 'application/javascript'
    return { filename: draft.name, contentType, content: draft.source }
}

// How long a deleted script can be brought back.
const undoMs = 8000

// What the browser keeps of the scripts. It lives in the module and not in the composable, because the dashboard
// mounts the view again with every address and tab switch and the state has to survive that.
const served = ref<PlaygroundScript[]>([])
// whether the first answer of the server arrived, an unknown name is only "not found" after that
const listed = ref(false)
// Every change of the scripts on the server (run, stop, rename, delete, undo) counts up. An answer of the list that was
// asked for before the last change describes the old state and is dropped.
let version = 0
const deleted = ref<{ script: Draft, index: number }>()
// Why the last run, stop, rename or delete of a script was rejected, until the user dismisses it or starts the next one.
// It is per script, and it stays when the view is mounted again.
const rejections = ref<Record<string, string>>({})
let undoTimer: ReturnType<typeof setTimeout> | undefined

interface PlaygroundCalls {
    list: () => Promise<PlaygroundScript[]>
    run: (name: string, source: string) => Promise<void>
    stop: (name: string) => Promise<void>
}

// The calls are passed in so this module stays free of HTTP.
export function usePlaygroundDrafts({ list, run, stop }: PlaygroundCalls) {
    const drafts = useLocalStorage<Draft[]>('playground-drafts', [])

    const serverEntry = (name: string) => served.value.find(s => s.name === name)

    // The scripts of this browser, then the ones that run in Mokapi without a draft (started in another tab or
    // browser). The latter are not stored until the user edits, stops or renames them here: if they are stopped
    // elsewhere before, they are gone, and a deleted script can't come back with the next answer of the list.
    const scripts = computed<Draft[]>(() => {
        const stored = new Set(drafts.value.map(d => d.name))
        const unstored = served.value.filter(s => !stored.has(s.name)).map(({ name, source }) => ({ name, source }))
        return [...drafts.value, ...unstored]
    })

    const names = () => scripts.value.map(s => s.name)
    const find = (name: string) => scripts.value.find(s => s.name === name)

    // A script of the server becomes a draft of this browser, at the end of the drafts.
    function adopt(name: string): Draft | undefined {
        const stored = drafts.value.find(d => d.name === name)
        if (stored) {
            return stored
        }
        const shown = find(name)
        if (shown) {
            drafts.value.push({ ...shown })
            return drafts.value[drafts.value.length - 1]
        }
    }

    function statusOf(name: string): DraftStatus {
        return serverEntry(name)?.status ?? 'stopped'
    }

    function errorOf(name: string) {
        return serverEntry(name)?.error
    }

    // when the version that runs was loaded, missing for a script that another tab started or whose load isn't over
    const loadedOf = (name: string) => serverEntry(name)?.loaded

    // Changed means: differs from the version that runs on the server.
    function isChanged(name: string) {
        const entry = serverEntry(name)
        return entry !== undefined && entry.source !== find(name)?.source
    }

    function summaryOf({ name }: Draft): ScriptSummary {
        const error = errorOf(name)
        return { name, status: statusOf(name), changed: isChanged(name), ...(error ? { reason: describeScriptError(error) } : {}) }
    }

    const summaries = computed(() => scripts.value.map(summaryOf))

    function endUndo() {
        clearTimeout(undoTimer)
        deleted.value = undefined
    }

    // A script with the name of the deleted one makes the undo impossible.
    function claim(name: string) {
        if (deleted.value?.script.name === name) {
            endUndo()
        }
    }

    function create(name: string, source = ''): string | undefined {
        const error = validateScriptName(name, names())
        if (error) {
            return error
        }
        claim(name)
        drafts.value.push({ name, source })
    }

    function update(name: string, source: string) {
        const draft = adopt(name)
        if (draft) {
            draft.source = source
        }
    }

    // Puts the version that runs in Mokapi back into the script.
    function discard(name: string) {
        const running = serverEntry(name)
        if (running) {
            update(name, running.source)
        }
    }

    const rejectionOf = (name: string) => rejections.value[name]
    const reject = (name: string, reason: string) => { rejections.value[name] = reason }
    const dismiss = (name: string) => { delete rejections.value[name] }

    // Runs the source that is shown. The server answers the run before it knows the result, the next list has it.
    async function runScript(name: string) {
        const script = find(name)
        if (!script) {
            return
        }
        version++
        try {
            await run(name, script.source)
        } finally {
            version++
        }
    }

    // Keeps the script as a draft, it is stopped afterwards.
    async function stopScript(name: string) {
        adopt(name)
        await stopOnServer(name)
    }

    // Counts as a change of the server also when nothing runs, so no answer from before it is taken.
    async function stopOnServer(name: string) {
        version++
        try {
            if (serverEntry(name)) {
                await stop(name)
                served.value = served.value.filter(s => s.name !== name)
            }
        } finally {
            version++
        }
    }

    async function rename(name: string, newName: string): Promise<string | undefined> {
        if (name === newName) {
            return
        }
        const error = validateScriptName(newName, names())
        if (error) {
            return error
        }
        const draft = adopt(name)
        await stopOnServer(name)
        if (draft) {
            claim(newName)
            draft.name = newName
        }
    }

    // Stops the script and removes it. It stays if stopping fails. `undo` brings it back for 8 seconds,
    // a second delete ends the undo of the first.
    async function remove(name: string) {
        const script = find(name)
        if (!script) {
            return
        }
        const index = names().indexOf(name)
        await stopOnServer(name)
        const removed = { ...script }
        drafts.value = drafts.value.filter(d => d.name !== name)
        endUndo()
        deleted.value = { script: removed, index }
        undoTimer = setTimeout(endUndo, undoMs)
    }

    // Brings the deleted script back at its place, stopped. Returns its name, undefined if there is nothing to bring
    // back or the name is taken by now.
    function undo(): string | undefined {
        const last = deleted.value
        endUndo()
        if (!last || find(last.script.name)) {
            return undefined
        }
        version++
        drafts.value.splice(Math.min(last.index, drafts.value.length), 0, last.script)
        return last.script.name
    }

    // Asks the server for the list and takes the answer, unless something changed in the meantime.
    async function load() {
        const asked = version
        const answer = await list()
        if (asked === version) {
            served.value = answer
            listed.value = true
        }
    }

    return {
        scripts, summaries, listed, undoable: computed(() => deleted.value?.script.name),
        find, statusOf, errorOf, loadedOf, isChanged, create, update, discard, rename, remove, undo, load,
        rejectionOf, reject, dismiss,
        run: runScript, stop: stopScript,
    }
}
