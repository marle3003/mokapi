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

// `stop` ends a script on the server; it is passed in so this module stays free of HTTP.
export function usePlaygroundDrafts(stop: (name: string) => Promise<void>) {
    const drafts = useLocalStorage<Draft[]>('playground-drafts', [])
    const served = ref<PlaygroundScript[]>([])

    const names = () => drafts.value.map(d => d.name)
    const serverEntry = (name: string) => served.value.find(s => s.name === name)

    function statusOf(name: string): DraftStatus {
        return serverEntry(name)?.status ?? 'stopped'
    }

    function errorOf(name: string) {
        return serverEntry(name)?.error
    }

    // Modified means: differs from the version that runs on the server.
    function isModified(name: string) {
        const script = serverEntry(name)
        return script !== undefined && script.source !== drafts.value.find(d => d.name === name)?.source
    }

    function create(name: string, source = ''): string | undefined {
        const error = validateScriptName(name, names())
        if (error) {
            return error
        }
        drafts.value.push({ name, source })
    }

    function update(name: string, source: string) {
        const draft = drafts.value.find(d => d.name === name)
        if (draft) {
            draft.source = source
        }
    }

    async function stopIfServed(name: string) {
        if (serverEntry(name)) {
            await stop(name)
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
        await stopIfServed(name)
        const draft = drafts.value.find(d => d.name === name)
        if (draft) {
            draft.name = newName
        }
    }

    async function remove(name: string) {
        await stopIfServed(name)
        drafts.value = drafts.value.filter(d => d.name !== name)
    }

    // Takes the list of the server. A script that runs without a draft was started in another
    // tab: it becomes a draft, so this tab shows it and can stop it.
    function sync(scripts: PlaygroundScript[]) {
        served.value = scripts
        for (const script of scripts) {
            if (!names().includes(script.name)) {
                drafts.value.push({ name: script.name, source: script.source })
            }
        }
    }

    return {
        drafts: computed(() => drafts.value),
        statusOf, errorOf, isModified, create, update, rename, remove, sync,
    }
}
