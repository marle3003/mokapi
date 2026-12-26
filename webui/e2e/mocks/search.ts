import { searchDocuments, protocols, type SearchDocument, type SearchItem } from './search-documents'
import type { MockEvent } from './dashboard-data'

// The mock of GET /api/search/query, a copy of api/handler_search.go and runtime/index_group.go for
// the data of the other mocks (search-documents.ts).
//
// What a query text finds (the real index uses bleve, the mock the same rules in small):
//   - words are whole words without case, `word*` is the start of a word, `"two words"` follow each other in one field
//   - several words find a result with any of them, `+word` needs it, `-word` excludes it
//   - an empty text finds everything
// Answers that the tests ask for:
//   - `"open quote` is a 400 (parse error), a word like `name:` and a lone `+` a 400 (syntax error)
//   - `crash` is a 500 (index closed)
//   - an unknown group is a 400

export interface SearchResultItem extends SearchItem {
    fragments?: string[]
    // only a recorded result, exactly an item of /api/events
    event?: MockEvent
}

interface FacetValue {
    value: string
    count: number
}

export interface SearchResponse {
    // null without a result, the Go slice has no elements then
    results: SearchResultItem[] | null
    facets: Record<string, FacetValue[]>
    total: number
}

export type SearchOutcome =
    | { status: 200, body: SearchResponse }
    | { status: 400 | 500, body: { message: string } }

type SearchQuery = Record<string, string | number | null | undefined>

const groups = ['recorded', 'defined', 'files']
const defaultLimit = 10
const maxFragments = 4
const fragmentSize = 100
// the filters give no matched text
const fieldsWithoutText = ['type', 'traits.namespace']

interface Term {
    tokens: string[]
    // the last token is the start of a word
    prefix: boolean
    mode: 'should' | 'must' | 'mustNot'
}

class InvalidQuery extends Error {}

function readQuery(text: string): Term[] {
    if (text.split('"').length % 2 === 0) {
        throw new InvalidQuery('parse error: unterminated quote')
    }
    const terms: Term[] = []
    const word = /([+-]?)(?:"([^"]*)"|(\S+))/g
    for (let m = word.exec(text); m; m = word.exec(text)) {
        const phrase = m[2] ?? m[3]!
        const tokens = tokensOf(phrase).map(x => x.text)
        if (tokens.length === 0 || (m[3] !== undefined && phrase.slice(-1) === ':')) {
            throw new InvalidQuery('syntax error')
        }
        terms.push({
            tokens,
            prefix: m[3] !== undefined && phrase.slice(-1) === '*',
            mode: m[1] === '+' ? 'must' : m[1] === '-' ? 'mustNot' : 'should'
        })
    }
    return terms
}

interface Token {
    text: string
    start: number
    end: number
}

function tokensOf(text: string): Token[] {
    const tokens: Token[] = []
    const word = /[a-z0-9]+/gi
    for (let m = word.exec(text); m; m = word.exec(text)) {
        tokens.push({ text: m[0].toLowerCase(), start: m.index, end: m.index + m[0].length })
    }
    return tokens
}

// the places in the value where the term matches
function matches(term: Term, value: string): Token[][] {
    const tokens = tokensOf(value)
    const found: Token[][] = []
    for (let i = 0; i + term.tokens.length <= tokens.length; i++) {
        const hit = term.tokens.every((expected, n) => {
            const actual = tokens[i + n]!.text
            return term.prefix && n === term.tokens.length - 1 ? actual.indexOf(expected) === 0 : actual === expected
        })
        if (hit) {
            found.push(tokens.slice(i, i + term.tokens.length))
        }
    }
    return found
}

function matchesDocument(terms: Term[], doc: SearchDocument): boolean {
    const values = Object.values(doc.fields)
    const found = (term: Term) => values.some(value => matches(term, value).length > 0)
    const should = terms.filter(t => t.mode === 'should')
    const must = terms.filter(t => t.mode === 'must')
    return must.every(found)
        && !terms.filter(t => t.mode === 'mustNot').some(found)
        && (must.length > 0 || should.length === 0 || should.some(found))
}

// The matched text: the fields in the same order for every search, at most four, the filters give none.
function fragmentsOf(terms: Term[], doc: SearchDocument): string[] | undefined {
    const wanted = terms.filter(t => t.mode !== 'mustNot')
    const fragments: string[] = []
    for (const field of Object.keys(doc.fields).sort()) {
        const value = doc.fields[field]!
        const marked = wanted.flatMap(term => matches(term, value)).reduce((all, tokens) => all.concat(tokens), [] as Token[])
        if (fieldsWithoutText.indexOf(field) >= 0 || marked.length === 0 || fragments.length >= maxFragments) {
            continue
        }
        fragments.push(highlight(value, marked))
    }
    return fragments.length > 0 ? fragments : undefined
}

// Mokapi writes the text of a fragment with html.EscapeString of Go
const escapes: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&#34;', "'": '&#39;' }
const escapeHtml = (text: string) => text.replace(/[&<>"']/g, c => escapes[c])

// The value around its first match with the matches in <mark>, like the fragment of the index.
function highlight(value: string, marked: Token[]): string {
    const first = Math.min(...marked.map(t => t.start))
    const from = Math.max(0, Math.min(first - fragmentSize / 4, value.length - fragmentSize))
    const to = Math.min(value.length, from + fragmentSize)
    const inside = marked.filter(t => t.start >= from && t.end <= to).sort((a, b) => a.start - b.start)
    let text = ''
    let at = from
    for (const token of inside) {
        if (token.start < at) {
            continue
        }
        text += `${escapeHtml(value.slice(at, token.start))}<mark>${escapeHtml(value.slice(token.start, token.end))}</mark>`
        at = token.end
    }
    return text + escapeHtml(value.slice(at, to))
}

function countBy(docs: SearchDocument[], keyOf: (d: SearchDocument) => string | undefined): Record<string, number> {
    const counts: Record<string, number> = {}
    for (const doc of docs) {
        const key = keyOf(doc)
        if (key !== undefined) {
            counts[key] = (counts[key] ?? 0) + 1
        }
    }
    return counts
}

// The number of a group follows the query and the protocol, the number of a protocol only the query,
// so a chip and the select keep their numbers while the other one changes.
function facetsOf(matching: SearchDocument[], protocol: string): Record<string, FacetValue[]> {
    const ofProtocol = protocol ? matching.filter(d => d.protocol === protocol) : matching
    const groupCounts = countBy(ofProtocol, d => d.group)
    const protocolCounts = countBy(matching, d => d.protocol)
    return {
        group: groups.map(value => ({ value, count: groupCounts[value] ?? 0 })),
        protocol: protocols.filter(value => protocolCounts[value]).map(value => ({ value, count: protocolCounts[value]! }))
    }
}

// Mokapi writes an undefined property as null, which the schema of the answer doesn't allow, and the real
// answer leaves such a field out (omitempty).
function withoutUndefined<T extends object>(item: T): T {
    return Object.fromEntries(Object.entries(item).filter(([, value]) => value !== undefined)) as T
}

// Mokapi gives a parameter that is not in the URL as null
function number(value: string | number | null | undefined, fallback: number): number {
    return value === undefined || value === null || value === '' ? fallback : Number(value)
}

export function search(query: SearchQuery): SearchOutcome {
    const text = String(query.q ?? '')
    const group = String(query.group ?? '')
    const protocol = String(query.protocol ?? '').toLowerCase()
    try {
        const terms = readQuery(text)
        if (group && groups.indexOf(group) < 0) {
            return { status: 400, body: { message: `unknown group "${group}"` } }
        }
        if (text.trim() === 'crash') {
            return { status: 500, body: { message: 'index closed' } }
        }

        const matching = searchDocuments.filter(d => matchesDocument(terms, d))
        const results = matching
            .filter(d => (!group || d.group === group) && (!protocol || d.protocol === protocol))
        const limit = number(query.limit, defaultLimit)
        const from = limit * number(query.index, 0)
        const page = results.slice(from, from + limit).map(doc => withoutUndefined<SearchResultItem>({
            ...doc.item,
            fragments: fragmentsOf(terms, doc),
            event: doc.event
        }))
        return {
            status: 200,
            body: { results: page.length > 0 ? page : null, facets: facetsOf(matching, protocol), total: results.length }
        }
    } catch (e) {
        if (e instanceof InvalidQuery) {
            return { status: 400, body: { message: `the query can't be read: ${e.message}` } }
        }
        throw e
    }
}
