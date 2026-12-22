// A line diff of two texts, for the response of a handler before and after it ran.

export type DiffLine = { kind: 'same' | 'added' | 'removed', text: string }
export type DiffRow = DiffLine | { kind: 'skipped', count: number }

// The longest common subsequence needs a table of the size of both changed parts. Above this many
// cells (a few thousand lines each) the changed part is shown as removed and added completely.
const maxCells = 4_000_000

// The lines of both texts in order, each marked as unchanged, removed (only in `before`) or added
// (only in `after`). A removed line comes before the added line that replaces it.
export function diffLines(before: string[], after: string[]): DiffLine[] {
    let start = 0
    while (start < before.length && start < after.length && before[start] === after[start]) {
        start++
    }
    let endBefore = before.length
    let endAfter = after.length
    while (endBefore > start && endAfter > start && before[endBefore - 1] === after[endAfter - 1]) {
        endBefore--
        endAfter--
    }

    return [
        ...before.slice(0, start).map(text => ({ kind: 'same' as const, text })),
        ...diffMiddle(before.slice(start, endBefore), after.slice(start, endAfter)),
        ...before.slice(endBefore).map(text => ({ kind: 'same' as const, text })),
    ]
}

function diffMiddle(before: string[], after: string[]): DiffLine[] {
    const replaceAll = () => [
        ...before.map(text => ({ kind: 'removed' as const, text })),
        ...after.map(text => ({ kind: 'added' as const, text })),
    ]
    if (before.length === 0 || after.length === 0 || (before.length + 1) * (after.length + 1) > maxCells) {
        return replaceAll()
    }

    // lcs[i][j] is the length of the longest common subsequence of before[i:] and after[j:]
    const width = after.length + 1
    const lcs = new Int32Array((before.length + 1) * width)
    for (let i = before.length - 1; i >= 0; i--) {
        for (let j = after.length - 1; j >= 0; j--) {
            lcs[i * width + j] = before[i] === after[j]
                ? lcs[(i + 1) * width + j + 1] + 1
                : Math.max(lcs[(i + 1) * width + j], lcs[i * width + j + 1])
        }
    }

    const result: DiffLine[] = []
    let i = 0
    let j = 0
    while (i < before.length && j < after.length) {
        if (before[i] === after[j]) {
            result.push({ kind: 'same', text: before[i] })
            i++
            j++
        } else if (lcs[(i + 1) * width + j] >= lcs[i * width + j + 1]) {
            result.push({ kind: 'removed', text: before[i++] })
        } else {
            result.push({ kind: 'added', text: after[j++] })
        }
    }
    return [
        ...result,
        ...before.slice(i).map(text => ({ kind: 'removed' as const, text })),
        ...after.slice(j).map(text => ({ kind: 'added' as const, text })),
    ]
}

// Replaces runs of unchanged lines with a note, like a unified diff: `context` lines stay next to
// a change. A run is only replaced when the note hides at least `minSkipped` lines, a note instead
// of two or three lines is no gain.
const minSkipped = 4

export function collapseUnchanged(lines: DiffLine[], context = 3): DiffRow[] {
    const rows: DiffRow[] = []
    let i = 0
    while (i < lines.length) {
        if (lines[i].kind !== 'same') {
            rows.push(lines[i++])
            continue
        }
        let end = i
        while (end < lines.length && lines[end].kind === 'same') {
            end++
        }
        const keepBefore = i === 0 ? 0 : context
        const keepAfter = end === lines.length ? 0 : context
        const skipped = end - i - keepBefore - keepAfter
        if (skipped >= minSkipped) {
            rows.push(...lines.slice(i, i + keepBefore), { kind: 'skipped', count: skipped }, ...lines.slice(end - keepAfter, end))
        } else {
            rows.push(...lines.slice(i, end))
        }
        i = end
    }
    return rows
}
