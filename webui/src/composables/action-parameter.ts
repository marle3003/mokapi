import { usePrettyBytes } from '@/composables/usePrettyBytes'

const { format: formatBytes } = usePrettyBytes()

function isTruncated(v: unknown): v is Truncated {
    return v !== null && typeof v === 'object' && (v as Truncated).truncated === true
}

// A parameter of an action is the JSON Mokapi stored when the handler ran. A value that was too
// large is a `Truncated` object there, which is shown as its preview and the missing size.
// `pick` selects what to show of the parsed parameter, by default all of it.
export function formatParameter(raw: string, pick: (value: unknown) => unknown = value => value): string {
    const truncated: Truncated[] = []
    const token = `__TRUNCATED_${crypto.randomUUID()}_`
    const value = JSON.parse(raw, (_key, v) => {
        if (isTruncated(v)) {
            truncated.push(v)
            return `${token}${truncated.length - 1}__`
        }
        return v
    })

    return JSON.stringify(pick(value), null, 2).replace(
        new RegExp(`"${token}(\\d+)__"`, 'g'),
        (_m, i) => {
            const t = truncated[Number(i)]
            return `"${t.preview}…"  ⟨${formatBytes(t.size - t.preview.length)} more, truncated⟩`
        }
    )
}
