import type { RouteLocationNormalizedLoaded } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const catalog = { '/docs/kafka/overview': { title: 'Kafka overview', description: 'Mock Kafka' } }

// docs-content keeps its caches at module level
async function loadModule(website: 'true' | 'false') {
  vi.stubEnv('VITE_WEBSITE', website)
  return await import('./docs-content')
}

// The real loaders read the copy in src/assets/docs, which doesn't exist in the CI unit test job.
const markdown: { [key: string]: string } = {
  '/src/assets/docs/kafka/overview.md': '# Kafka',
  '/src/assets/docs/resources/blogs/mokapi-meets-msw.md': '# Mokapi meets msw',
}

beforeEach(() => {
  vi.resetModules()
  vi.doMock('./docs-loaders', () => ({
    loaders: Object.fromEntries(Object.entries(markdown).map(([key, content]) => [key, async () => content])),
  }))
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
})

afterEach(() => {
  vi.unstubAllEnvs()
  vi.doUnmock('virtual:docs-related')
  vi.doUnmock('virtual:docs-dates')
  vi.doUnmock('./docs-loaders')
  vi.restoreAllMocks()
})

describe('related catalog', () => {
  it('is empty before a page is loaded', async () => {
    const { getRelatedCatalog } = await loadModule('true')

    expect(getRelatedCatalog()).toEqual({})
  })

  it('is loaded with the Markdown on the website', async () => {
    vi.doMock('virtual:docs-related', () => ({ default: catalog }))
    const { loadMarkdown, getRelatedCatalog } = await loadModule('true')

    await loadMarkdown('kafka/overview.md')

    expect(getRelatedCatalog()).toEqual(catalog)
  })

  it('is not loaded in the dashboard build', async () => {
    const factory = vi.fn(() => ({ default: catalog }))
    vi.doMock('virtual:docs-related', factory)
    const { loadMarkdown, getRelatedCatalog } = await loadModule('false')

    await loadMarkdown('kafka/overview.md')

    expect(factory).not.toHaveBeenCalled()
    expect(getRelatedCatalog()).toEqual({})
  })

  it('does not stop the page when the chunk can not be loaded, and the next page tries again', async () => {
    let fail = true
    vi.doMock('virtual:docs-related', () => {
      if (fail) {
        throw new Error('chunk gone')
      }
      return { default: catalog }
    })
    const { loadMarkdown, getRelatedCatalog } = await loadModule('true')

    await loadMarkdown('kafka/overview.md')
    expect(getRelatedCatalog()).toEqual({})
    expect(console.error).toHaveBeenCalled()

    fail = false
    await loadMarkdown('kafka/overview.md')
    expect(getRelatedCatalog()).toEqual(catalog)
  })
})

describe('Markdown of a page', () => {
  const route = { path: '/docs/kafka/overview' } as RouteLocationNormalizedLoaded
  const nav: DocConfig = { Kafka: { path: '/docs/kafka/overview', source: 'kafka/overview.md', label: 'Overview' } }

  it('is not available before it is loaded', async () => {
    const { getLoadedMarkdown } = await loadModule('false')

    expect(getLoadedMarkdown('kafka/overview.md')).toBeUndefined()
  })

  it('is loaded by the route and then available without waiting', async () => {
    const { preloadPageContent, getLoadedMarkdown } = await loadModule('false')

    await preloadPageContent(nav, route)

    expect(getLoadedMarkdown('kafka/overview.md')).toContain('Kafka')
  })

  it('is not loaded for a route outside the navigation', async () => {
    const { preloadPageContent, getLoadedMarkdown } = await loadModule('false')

    await preloadPageContent(nav, { path: '/docs/unknown' } as RouteLocationNormalizedLoaded)

    expect(getLoadedMarkdown('kafka/overview.md')).toBeUndefined()
  })

  it('has no last modified date for a page that is not a resource', async () => {
    const { loadMarkdown, getLastModified } = await loadModule('false')

    await loadMarkdown('kafka/overview.md')

    expect(getLastModified('kafka/overview.md')).toBeUndefined()
  })

  it('has the Git date of a resource', async () => {
    vi.doMock('virtual:docs-dates', () => ({ default: { 'resources/blogs/mokapi-meets-msw.md': '2026-01-02T03:04:05Z' } }))
    const { loadMarkdown, getLastModified } = await loadModule('true')

    await loadMarkdown('resources/blogs/mokapi-meets-msw.md')

    expect(getLastModified('resources/blogs/mokapi-meets-msw.md')).toBe('2026-01-02T03:04:05Z')
  })

  it('still renders a resource when its dates can not be loaded', async () => {
    vi.doMock('virtual:docs-dates', () => { throw new Error('chunk gone') })
    const { loadMarkdown } = await loadModule('true')

    expect(await loadMarkdown('resources/blogs/mokapi-meets-msw.md')).toContain('msw')
  })
})
