import { useConnection } from './connection'
import { requestFailure } from './http-override'
import type { PlaygroundScript } from './playground-drafts'
import { transformPath } from './site-base'

// The REST calls of the script playground (api/handler_playground.go).

// A line of the output of a running script. `eventId` is the event that was handled when the
// script wrote it. `run` is the run that wrote the line, also a late line of an older run.
// `kind` is set for the lines Mokapi writes itself: `handled` has an eventId and no message, it
// says a handler was called without logging anything. A line the script logged has no kind.
export interface PlaygroundLine {
    seq: number
    run: number
    time: string
    level: string
    kind?: 'loaded' | 'failed' | 'handled'
    message: string
    eventId?: string
}

export interface PlaygroundOutput {
    lines: PlaygroundLine[]
    // the seq to ask for next time
    next: number
}

const jsonHeaders = { 'Content-Type': 'application/json' }

function scriptUrl(name: string, suffix = ''): string {
    return transformPath(`/api/playground/scripts/${encodeURIComponent(name)}${suffix}`)
}

async function request(url: string, init?: RequestInit): Promise<Response> {
    const res = await useConnection().monitoredFetch(url, init)
    if (!res.ok) {
        throw await requestFailure(res)
    }
    return res
}

export async function listScripts(): Promise<PlaygroundScript[]> {
    return (await request(transformPath('/api/playground/scripts'))).json()
}

export async function runScript(name: string, source: string): Promise<void> {
    await request(scriptUrl(name), { method: 'PUT', body: JSON.stringify({ source }), headers: jsonHeaders })
}

export async function stopScript(name: string): Promise<void> {
    await request(scriptUrl(name), { method: 'DELETE' })
}

// undefined: the script is not running (anymore)
export async function fetchOutput(name: string, since: number): Promise<PlaygroundOutput | undefined> {
    const res = await useConnection().monitoredFetch(scriptUrl(name, `/output?since=${since}`))
    if (res.status === 404) {
        return undefined
    }
    if (!res.ok) {
        throw await requestFailure(res)
    }
    return res.json()
}
