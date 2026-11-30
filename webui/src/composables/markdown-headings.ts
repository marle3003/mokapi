import type { MarkdownIt, Token } from "markdown-it"

export interface DocHeading {
    level: 2 | 3
    id: string
    text: string
}

// Filled while rendering, one env per md.render() so every page starts with fresh counters.
export type HeadingEnv = {
    headings?: DocHeading[]
}

interface HeadingCandidate {
    open: Token
    text: string
    slug: string
    hasAnchor: boolean
    inTabs: boolean
}

export function MarkdownItHeadings(md: MarkdownIt) {

    md.core.ruler.after('inline', 'heading_ids', (state) => {
        const candidates = findHeadings(state.tokens)
        // a hand-written anchor is the target of its heading, other headings must not take its id
        const reserved = new Set(candidates.filter((c) => c.hasAnchor).map((c) => c.slug))
        const usage = new Map<string, number>()
        const headings: DocHeading[] = []

        for (const { open, text, slug, hasAnchor, inTabs } of candidates) {
            const id = hasAnchor ? slug : uniqueId(slug, usage, reserved)
            if (!hasAnchor) {
                open.attrSet('id', id)
            }
            // headings in (inactive) tabs are hidden, so they are no entry of the list
            if (!inTabs && (open.tag === 'h2' || open.tag === 'h3')) {
                headings.push({ level: open.tag === 'h2' ? 2 : 3, id, text })
            }
        }
        (state.env as HeadingEnv).headings = headings
    })
}

function findHeadings(tokens: Token[]): HeadingCandidate[] {
    const candidates: HeadingCandidate[] = []
    let inTabs = false

    tokens.forEach((token, index) => {
        if (token.type === 'container_tabs_open') inTabs = true
        if (token.type === 'container_tabs_close') inTabs = false
        if (token.type !== 'heading_open' || token.tag === 'h1') return

        const inline = tokens[index + 1]!
        const text = plainText(inline)
        const slug = slugify(text)
        if (!slug) return

        candidates.push({ open: token, text, slug, hasAnchor: hasAnchorWithId(inline, slug), inTabs })
    })
    return candidates
}

// Icons (html_inline) and images are no part of the text of a heading.
function plainText(inline: Token): string {
    return (inline.children ?? [])
        .filter((child) => child.type === 'text' || child.type === 'code_inline')
        .map((child) => child.content)
        .join('')
        .trim()
}

// GitHub style: lowercase, no punctuation, every space becomes a hyphen
function slugify(text: string): string {
    return text.toLowerCase().replace(/[^\p{L}\p{M}\p{N}_\- ]/gu, '').replace(/ /g, '-')
}

// examples, examples-1, examples-2, ...
function uniqueId(slug: string, usage: Map<string, number>, reserved: Set<string>): string {
    let id: string
    do {
        const count = usage.get(slug) ?? 0
        usage.set(slug, count + 1)
        id = count === 0 ? slug : `${slug}-${count}`
    } while (reserved.has(id))
    return id
}

function hasAnchorWithId(inline: Token, id: string): boolean {
    return (inline.children ?? []).some((child) => child.type === 'html_inline' && child.content.includes(`id="${id}"`))
}
