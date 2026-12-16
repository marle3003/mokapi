import { describe, expect, it } from 'vitest'
import { landingPages } from './landing-pages'
import {
  navPaths, normalizeDocPath, protocolEntryPath, relatedCardsOf, relatedKind, selectRelated, unknownRelatedPaths,
  type RelatedCatalog, type RelatedPage,
} from './related-links'

function entry(title: string, extra: { date?: string, tech?: string } = {}) {
  return { title, description: `About ${title}`, ...extra }
}

const catalog: RelatedCatalog = {
  '/kafka': entry('Kafka mock'),
  '/docs/kafka/overview': entry('Kafka overview'),
  '/docs/kafka/scripting': entry('Kafka scripting'),
  '/docs/javascript-api/overview': entry('JavaScript API'),
  '/resources/blogs/kafka-a': entry('Kafka A', { tech: 'kafka', date: '2025-01-01' }),
  '/resources/blogs/kafka-b': entry('Kafka B', { tech: 'kafka', date: '2025-03-01' }),
  '/resources/tutorials/kafka-c': entry('Kafka C', { tech: 'kafka', date: '2024-05-01' }),
  '/resources/tutorials/kafka-d': entry('Kafka D', { tech: 'kafka', date: '2023-05-01' }),
  '/resources/blogs/kafka-e': entry('Kafka E', { tech: 'kafka' }),
  '/resources/blogs/mqtt-a': entry('MQTT A', { tech: 'mqtt', date: '2025-02-01' }),
  '/resources/blogs/core-a': entry('Core A', { tech: 'core', date: '2025-02-01' }),
}

const entryOf = (tech: string) => (tech === 'kafka' ? '/docs/kafka/overview' : undefined)
const paths = (cards: { path: string }[]) => cards.map((card) => card.path)

function resource(overrides: Partial<RelatedPage> = {}): RelatedPage {
  return { path: '/resources/blogs/page', kind: 'resource', tech: 'kafka', ...overrides }
}

describe('selectRelated', () => {
  it('lists curated entries in front matter order, then landing page, entry page and the newest resources', () => {
    const cards = selectRelated(resource({ related: ['/docs/kafka/scripting', '/docs/javascript-api/overview'] }), catalog, entryOf)

    expect(paths(cards)).toEqual([
      '/docs/kafka/scripting',
      '/docs/javascript-api/overview',
      '/kafka',
      '/docs/kafka/overview',
      '/resources/blogs/kafka-b',
      '/resources/blogs/kafka-a',
      // cap of 6 cuts the third resource
    ])
  })

  it('takes title and description of the catalog', () => {
    const [card] = selectRelated(resource(), catalog, entryOf)

    expect(card).toEqual({ path: '/kafka', title: 'Kafka mock', description: 'About Kafka mock' })
  })

  it('adds at most 3 resources of the same tech, newest first, a missing date last', () => {
    const cards = selectRelated(resource({ related: [] }), { ...catalog, '/kafka': entry('Kafka mock') }, entryOf)

    expect(paths(cards).filter((path) => path.startsWith('/resources/'))).toEqual([
      '/resources/blogs/kafka-b',
      '/resources/blogs/kafka-a',
      '/resources/tutorials/kafka-c',
    ])
  })

  it('sorts resources with the same date by title and without date after the dated ones', () => {
    const same: RelatedCatalog = {
      '/resources/blogs/z': entry('Zeta', { tech: 'kafka' }),
      '/resources/blogs/b': entry('Beta', { tech: 'kafka', date: '2025-01-01' }),
      '/resources/blogs/a': entry('Alpha', { tech: 'kafka', date: '2025-01-01' }),
      '/resources/blogs/n': entry('Nu', { tech: 'kafka' }),
    }

    expect(paths(selectRelated(resource(), same, entryOf))).toEqual([
      '/resources/blogs/a', '/resources/blogs/b', '/resources/blogs/n',
    ])
  })

  it('caps the list at 6 cards, curated entries first', () => {
    const many = ['/docs/kafka/scripting', '/docs/javascript-api/overview', '/docs/kafka/overview', '/kafka', '/resources/blogs/kafka-a', '/resources/blogs/kafka-b', '/resources/blogs/kafka-e']

    const cards = selectRelated(resource({ related: many }), catalog, entryOf)

    expect(paths(cards)).toEqual(many.slice(0, 6))
  })

  it('removes duplicates, the first occurrence wins', () => {
    const cards = selectRelated(resource({ related: ['/docs/kafka/overview', '/docs/kafka/overview', '/kafka'] }), catalog, entryOf)

    expect(paths(cards).slice(0, 3)).toEqual(['/docs/kafka/overview', '/kafka', '/resources/blogs/kafka-b'])
    expect(new Set(paths(cards)).size).toBe(cards.length)
  })

  it('never links to the current page', () => {
    const page = resource({ path: '/resources/blogs/kafka-b', related: ['/resources/blogs/kafka-b'] })

    expect(paths(selectRelated(page, catalog, entryOf))).not.toContain('/resources/blogs/kafka-b')
  })

  it('does not count the current page as one of the 3 resources', () => {
    const page = resource({ path: '/resources/blogs/kafka-b' })

    const resources = paths(selectRelated(page, catalog, entryOf)).filter((path) => path.startsWith('/resources/'))

    expect(resources).toEqual(['/resources/blogs/kafka-a', '/resources/tutorials/kafka-c', '/resources/tutorials/kafka-d'])
  })

  it('skips unknown paths', () => {
    const cards = selectRelated(resource({ related: ['/docs/does-not-exist', '/docs/kafka/scripting'] }), catalog, entryOf)

    expect(paths(cards)[0]).toBe('/docs/kafka/scripting')
    expect(paths(cards)).not.toContain('/docs/does-not-exist')
  })

  it('skips a protocol without entry page or landing page', () => {
    const cards = selectRelated(resource({ tech: 'mqtt' }), catalog, entryOf)

    expect(paths(cards)).toEqual(['/resources/blogs/mqtt-a'])
  })

  it('matches paths without regard to case and trailing slash', () => {
    const cards = selectRelated(resource({ related: ['/DOCS/Kafka/Scripting/'] }), catalog, entryOf)

    expect(paths(cards)[0]).toBe('/docs/kafka/scripting')
  })

  it('adds no automatic entries for a resource without protocol', () => {
    const page: RelatedPage = { path: '/resources/blogs/core', kind: 'resource', related: ['/docs/javascript-api/overview'] }

    expect(paths(selectRelated(page, catalog, entryOf))).toEqual(['/docs/javascript-api/overview'])
    expect(selectRelated({ ...page, related: undefined }, catalog, entryOf)).toEqual([])
  })

  it('matches by tech only, a page of a protocol docs folder gets resources but no landing page', () => {
    const page: RelatedPage = { path: '/docs/kafka/quick-start', kind: 'protocol', tech: 'kafka', related: ['/docs/kafka/scripting'] }

    expect(paths(selectRelated(page, catalog, entryOf))).toEqual([
      '/docs/kafka/scripting',
      '/resources/blogs/kafka-b',
      '/resources/blogs/kafka-a',
      '/resources/tutorials/kafka-c',
    ])
  })

  it('shows only curated entries on any other docs page', () => {
    const page: RelatedPage = { path: '/docs/get-started/running', kind: 'other', related: ['/docs/kafka/scripting'] }

    expect(paths(selectRelated(page, catalog, entryOf))).toEqual(['/docs/kafka/scripting'])
    expect(selectRelated({ ...page, related: undefined }, catalog, entryOf)).toEqual([])
  })
})

describe('relatedKind', () => {
  it('is a resource with the tech of its front matter', () => {
    expect(relatedKind('resources/blogs/x.md', { title: 'x', description: 'x', tech: 'kafka' } as DocMeta)).toEqual({ kind: 'resource', tech: 'kafka' })
  })

  it('has no protocol for core or a missing tech', () => {
    expect(relatedKind('resources/blogs/x.md', { tech: 'core' } as DocMeta)).toEqual({ kind: 'resource', tech: undefined })
    expect(relatedKind('resources/examples/x.md', {} as DocMeta)).toEqual({ kind: 'resource', tech: undefined })
  })

  it('is a protocol page in the folder of a protocol, whatever the front matter says', () => {
    expect(relatedKind('ldap/intro.md', {} as DocMeta)).toEqual({ kind: 'protocol', tech: 'ldap' })
    expect(relatedKind('websocket/quick-start.md', {} as DocMeta)).toEqual({ kind: 'protocol', tech: 'websocket' })
  })

  it('is other for the rest of the docs', () => {
    expect(relatedKind('get-started/running.md', {} as DocMeta)).toEqual({ kind: 'other' })
    expect(relatedKind('javascript-api/mokapi-kafka/produce.md', {} as DocMeta)).toEqual({ kind: 'other' })
  })
})

const nav: DocConfig = {
  Docs: {
    label: 'Docs',
    type: 'root',
    items: [
      { label: 'Get Started', source: 'get-started/welcome.md', path: '/docs/welcome', items: [
        { label: 'Running', source: 'get-started/running.md', path: '/docs/get-started/running' },
      ] },
      { label: 'LDAP', source: 'ldap/intro.md', path: '/docs/ldap/overview', items: [
        { label: 'Quick Start', source: 'ldap/quick-start.md', path: '/docs/ldap/quick-start' },
      ] },
      { label: 'Kafka', source: 'kafka/overview.md', path: '/docs/kafka/overview' },
    ],
  },
}

describe('protocolEntryPath', () => {
  it('is the first page of the protocol in the navigation', () => {
    expect(protocolEntryPath(nav, 'kafka')).toBe('/docs/kafka/overview')
    expect(protocolEntryPath(nav, 'ldap')).toBe('/docs/ldap/overview')
  })

  it('is undefined for a protocol without docs', () => {
    expect(protocolEntryPath(nav, 'mqtt')).toBeUndefined()
  })
})

describe('navPaths and unknownRelatedPaths', () => {
  it('lists every path of the navigation', () => {
    expect(navPaths(nav)).toEqual(['/docs/welcome', '/docs/get-started/running', '/docs/ldap/overview', '/docs/ldap/quick-start', '/docs/kafka/overview'])
  })

  it('returns the paths that are not in the navigation, with case and trailing slash ignored', () => {
    const unknown = unknownRelatedPaths(['/docs/Kafka/Overview/', '/docs/kafka/overviw'], navPaths(nav))

    expect(unknown).toEqual(['/docs/kafka/overviw'])
  })

  it('normalizes a path', () => {
    expect(normalizeDocPath('/Docs/Kafka/')).toBe('/docs/kafka')
  })
})

describe('relatedCardsOf', () => {
  const resources: RelatedCatalog = {
    '/docs/ldap/quick-start': entry('LDAP quick start'),
    '/resources/tutorials/ldap-a': entry('LDAP tutorial', { tech: 'ldap', date: '2025-01-01' }),
  }

  it('adds the landing page of the protocol and its entry page for a resource', () => {
    const meta = { related: ['/docs/ldap/quick-start'] } as DocMeta
    const resourceEntry: DocEntry = { label: 'x', source: 'resources/blogs/x.md', path: '/resources/blogs/x' }

    const cards = relatedCardsOf(resourceEntry, { ...meta, tech: 'ldap' }, nav, { ...resources, '/docs/ldap/overview': entry('LDAP overview') })

    expect(cards[1]).toEqual({ path: '/ldap', title: landingPages.ldap.cardTitle, description: landingPages.ldap.description })
    expect(paths(cards)).toEqual(['/docs/ldap/quick-start', '/ldap', '/docs/ldap/overview', '/resources/tutorials/ldap-a'])
  })

  it('has no cards for a page without a nav path', () => {
    expect(relatedCardsOf({ label: 'x' }, { related: ['/docs/ldap/quick-start'] } as DocMeta, nav, resources)).toEqual([])
  })
})
