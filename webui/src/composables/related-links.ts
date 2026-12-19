import { landingPages } from './landing-pages.ts'

// The "Related" block at the end of a docs page, see RelatedLinks.vue. The data of the cards comes
// from virtual:docs-related (vite-plugin-docs-index.ts), the rules are pure functions here.

export const protocols = Object.keys(landingPages)

const resourcesPath = '/resources/'
const maxCards = 6
const maxSameTech = 3

export interface RelatedEntry {
  title: string
  description: string
  // YYYY-MM-DD, only for resources
  date?: string
  // only for resources
  tech?: string
}

// docs path (as in docs/config.json) to the data of its card
export type RelatedCatalog = { [path: string]: RelatedEntry }

export interface RelatedCard {
  path: string
  title: string
  description: string
}

export type RelatedKind = 'resource' | 'protocol' | 'other'

export interface RelatedPage {
  path: string
  kind: RelatedKind
  // protocol of the page, undefined for "core" and pages without one
  tech?: string
  // curated entries of the front matter
  related?: string[]
}

// Same matching as the file resolver: no case, no trailing slash.
export function normalizeDocPath(path: string): string {
  const lower = path.toLowerCase()
  return lower.endsWith('/') ? lower.substring(0, lower.length - 1) : lower
}

export function relatedKind(source: string, meta: DocMeta): { kind: RelatedKind, tech?: string } {
  if (source.startsWith('resources/')) {
    return { kind: 'resource', tech: protocolOf(meta.tech) }
  }
  const folder = source.split('/')[0]!
  if (protocols.includes(folder)) {
    return { kind: 'protocol', tech: folder }
  }
  return { kind: 'other' }
}

// "core" and a missing tech both mean that the page belongs to no protocol.
function protocolOf(tech: string | undefined): string | undefined {
  return tech && protocols.includes(tech) ? tech : undefined
}

// The first page of a protocol in the navigation, e.g. /docs/ldap/overview for ldap/intro.md.
export function protocolEntryPath(nav: DocConfig, tech: string): string | undefined {
  const prefix = `${tech}/`
  const find = (entries: DocEntry[]): string | undefined => {
    for (const entry of entries) {
      if (entry.path && entry.source?.startsWith(prefix)) {
        return entry.path
      }
      const found = find(entry.items ?? [])
      if (found) {
        return found
      }
    }
    return undefined
  }
  return find(Object.values(nav))
}

export function navPaths(nav: DocConfig): string[] {
  const collect = (entries: DocEntry[]): string[] =>
    entries.flatMap((entry) => [...(entry.path ? [entry.path] : []), ...collect(entry.items ?? [])])
  return collect(Object.values(nav))
}

export function unknownRelatedPaths(related: string[], knownPaths: string[]): string[] {
  const known = new Set(knownPaths.map(normalizeDocPath))
  return related.filter((path) => !known.has(normalizeDocPath(path)))
}

// Curated entries first, then for a resource of a protocol its landing page and entry page, then
// up to 3 resources of the same protocol (newest first). Unknown paths are skipped.
export function selectRelated(page: RelatedPage, catalog: RelatedCatalog, entryOf: (tech: string) => string | undefined): RelatedCard[] {
  const known = new Map(Object.entries(catalog).map(([path, entry]) => [normalizeDocPath(path), { path, ...entry }]))
  const self = normalizeDocPath(page.path)

  const wanted = [
    ...(page.related ?? []),
    ...(page.kind === 'resource' && page.tech ? [`/${page.tech}`, entryOf(page.tech) ?? ''] : []),
    ...(page.tech ? newestResources(known.values(), page.tech, self) : []),
  ]

  const cards = new Map<string, RelatedCard>()
  for (const path of wanted) {
    const key = normalizeDocPath(path)
    const entry = known.get(key)
    if (entry && key !== self && !cards.has(key)) {
      cards.set(key, { path: entry.path, title: entry.title, description: entry.description })
    }
  }
  return [...cards.values()].slice(0, maxCards)
}

function newestResources(entries: Iterable<RelatedEntry & { path: string }>, tech: string, self: string): string[] {
  return [...entries]
    .filter((entry) => entry.path.startsWith(resourcesPath) && entry.tech === tech && normalizeDocPath(entry.path) !== self)
    .sort(byDateDescThenTitle)
    .slice(0, maxSameTech)
    .map((entry) => entry.path)
}

function byDateDescThenTitle(a: RelatedEntry, b: RelatedEntry): number {
  if (a.date !== b.date) {
    if (!a.date || !b.date) {
      return a.date ? -1 : 1
    }
    return a.date < b.date ? 1 : -1
  }
  return a.title.localeCompare(b.title)
}

// The landing pages have no Markdown, so they are added to the catalog of the plugin.
const landingPageEntries: RelatedCatalog = Object.fromEntries(
  Object.values(landingPages).map(({ path, cardTitle, description }) => [path, { title: cardTitle, description }]),
)

export function relatedCardsOf(entry: DocEntry, meta: DocMeta, nav: DocConfig, catalog: RelatedCatalog): RelatedCard[] {
  if (!entry.path || !entry.source) {
    return []
  }
  const page: RelatedPage = { path: entry.path, ...relatedKind(entry.source, meta), related: meta.related }
  return selectRelated(page, { ...catalog, ...landingPageEntries }, (tech) => protocolEntryPath(nav, tech))
}
