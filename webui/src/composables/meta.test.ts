import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  collectedHead,
  removeArticleMeta,
  removeStructuredData,
  resetCollectedHead,
  useArticleMeta,
  useMeta,
  useStructuredData,
} from './meta'
import { graph, websiteNode } from './structured-data'

const article = { published: '2025-06-25', modified: '2026-06-07T08:12:00.000Z', author: 'Marcel Lehmann' }

function content(property: string) {
  return document.head.querySelector(`meta[property="${property}"]`)?.getAttribute('content')
}

afterEach(() => {
  document.head.innerHTML = ''
  vi.unstubAllEnvs()
})

describe('useStructuredData', () => {
  it('writes the graph into one ld+json script', () => {
    useStructuredData(graph(websiteNode()))

    const scripts = document.head.querySelectorAll('script[type="application/ld+json"]')
    expect(scripts).toHaveLength(1)
    expect(JSON.parse(scripts[0]!.textContent!)['@graph'].map((n: { '@type': string }) => n['@type'])).toEqual(['Organization', 'WebSite'])
  })

  it('replaces the script of the previous page', () => {
    useStructuredData(graph(websiteNode()))
    useStructuredData(graph())

    const scripts = document.head.querySelectorAll('script[type="application/ld+json"]')
    expect(scripts).toHaveLength(1)
    expect(JSON.parse(scripts[0]!.textContent!)['@graph']).toHaveLength(1)
  })

  it('removes the script', () => {
    useStructuredData(graph())
    removeStructuredData()

    expect(document.head.querySelector('script[type="application/ld+json"]')).toBeNull()
  })
})

describe('article meta', () => {
  beforeEach(() => {
    useMeta('Title', 'Description', 'https://mokapi.io/x')
  })

  it('sets og:type article and the article tags', () => {
    useArticleMeta(article)

    expect(content('og:type')).toBe('article')
    expect(content('article:published_time')).toBe('2025-06-25')
    expect(content('article:modified_time')).toBe('2026-06-07T08:12:00.000Z')
    expect(content('article:author')).toBe('Marcel Lehmann')
  })

  it('removes the article tags', () => {
    useArticleMeta(article)
    removeArticleMeta()

    expect(document.head.querySelectorAll('meta[property^="article:"]')).toHaveLength(0)
  })

  it('has og:type website again after useMeta', () => {
    useArticleMeta(article)
    removeArticleMeta()
    useMeta('Title', 'Description', 'https://mokapi.io/y')

    expect(content('og:type')).toBe('website')
  })
})

describe('on the server', () => {
  beforeEach(() => {
    vi.stubEnv('SSR', true)
    resetCollectedHead()
  })

  afterEach(() => {
    resetCollectedHead()
  })

  it('collects the structured data and the article tags of the page', () => {
    useMeta('Title', 'Description', 'https://mokapi.io/x')
    useArticleMeta(article)
    useStructuredData(graph())

    const tags = collectedHead().tags
    expect(tags.find((t) => t.selector === 'meta[property="og:type"]')?.attributes.content).toBe('article')
    expect(tags.find((t) => t.selector === 'meta[property="article:author"]')?.attributes.content).toBe('Marcel Lehmann')
    const script = tags.find((t) => t.selector === 'script[type="application/ld+json"]')
    expect(JSON.parse(script!.text!)['@graph']).toHaveLength(1)
    expect(document.head.children).toHaveLength(0)
  })

  it('collects no article tags once they are removed', () => {
    useArticleMeta(article)
    removeArticleMeta()

    expect(collectedHead().tags.filter((t) => t.selector.includes('article:'))).toHaveLength(0)
  })
})
