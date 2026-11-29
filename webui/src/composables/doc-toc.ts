export interface HeadingPosition {
    id: string
    top: number
}

// The section the reader is in: the last heading (in document order) that has reached the offset
// below the fixed header. Before the first heading reaches it, the first entry is active.
export function activeHeadingId(positions: HeadingPosition[], offset: number): string | undefined {
    const reached = positions.filter((heading) => heading.top <= offset)
    return (reached[reached.length - 1] ?? positions[0])?.id
}
