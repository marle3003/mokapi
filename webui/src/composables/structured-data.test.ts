import { describe, expect, it } from 'vitest'
import {
  articleNode,
  articleType,
  breadcrumbNode,
  graph,
  organizationNode,
  softwareApplicationNode,
  websiteNode,
} from './structured-data'

const organizationId = 'https://mokapi.io/#organization'

describe('articleType', () => {
  it('is BlogPosting for blogs', () => {
    expect(articleType('/resources/blogs/acceptance-testing')).toBe('BlogPosting')
  })

  it('is TechArticle for tutorials', () => {
    expect(articleType('/resources/tutorials/simple-http-api')).toBe('TechArticle')
  })

  it.each(['/resources', '/resources/examples', '/resources/blogs', '/docs/http/overview', '/'])(
    'is undefined for %s',
    (path) => {
      expect(articleType(path)).toBeUndefined()
    },
  )
})

describe('articleNode', () => {
  const article = {
    path: '/resources/blogs/acceptance-testing',
    title: 'Acceptance Testing with Mokapi',
    description: 'How Mokapi simplifies acceptance testing.',
    published: '2025-06-25',
    modified: '2026-06-07T08:12:00.000Z',
    image: { url: '/acceptance-testing.png', alt: 'Diagram' },
  }

  it('describes a blog post with all fields', () => {
    expect(articleNode(article)).toEqual({
      '@type': 'BlogPosting',
      headline: 'Acceptance Testing with Mokapi',
      description: 'How Mokapi simplifies acceptance testing.',
      datePublished: '2025-06-25',
      dateModified: '2026-06-07T08:12:00.000Z',
      image: 'https://mokapi.io/acceptance-testing.png',
      author: { '@type': 'Person', name: 'Marcel Lehmann', url: 'https://github.com/marle3003' },
      publisher: { '@id': organizationId },
      mainEntityOfPage: 'https://mokapi.io/resources/blogs/acceptance-testing',
    })
  })

  it('describes a tutorial as TechArticle', () => {
    const node = articleNode({ ...article, path: '/resources/tutorials/simple-http-api' })
    expect(node?.['@type']).toBe('TechArticle')
    expect(node?.mainEntityOfPage).toBe('https://mokapi.io/resources/tutorials/simple-http-api')
  })

  it('falls back to the logo when the front matter has no image', () => {
    expect(articleNode({ ...article, image: undefined })?.image).toBe('https://mokapi.io/og-logo.png')
  })

  it('writes a front matter date parsed by YAML as day', () => {
    const node = articleNode({ ...article, published: new Date('2025-06-25T00:00:00Z') })
    expect(node?.datePublished).toBe('2025-06-25')
  })

  it('is undefined for a page that is not an article', () => {
    expect(articleNode({ ...article, path: '/docs/http/overview' })).toBeUndefined()
  })
})

describe('breadcrumbNode', () => {
  it('numbers the crumbs from 1 and links them', () => {
    const node = breadcrumbNode([
      { label: 'Resources', type: 'root', path: '/resources' },
      { label: 'Blogs', path: '/resources/blogs' },
      { label: 'Acceptance Testing', path: '/resources/blogs/acceptance-testing' },
    ])
    expect(node).toEqual({
      '@type': 'BreadcrumbList',
      itemListElement: [
        { '@type': 'ListItem', position: 1, name: 'Resources', item: 'https://mokapi.io/resources' },
        { '@type': 'ListItem', position: 2, name: 'Blogs', item: 'https://mokapi.io/resources/blogs' },
        { '@type': 'ListItem', position: 3, name: 'Acceptance Testing', item: 'https://mokapi.io/resources/blogs/acceptance-testing' },
      ],
    })
  })

  it('links the Docs root, which has no path, to /docs', () => {
    const node = breadcrumbNode([
      { label: 'Docs', type: 'root' },
      { label: 'HTTP', path: '/docs/http' },
    ])
    expect(node?.itemListElement[0]).toMatchObject({ position: 1, name: 'Docs', item: 'https://mokapi.io/docs' })
  })

  it('leaves out groups without a path and keeps the positions gap free', () => {
    const node = breadcrumbNode([
      { label: 'Docs', type: 'root' },
      { label: 'Protocol' },
      { label: 'HTTP', path: '/docs/http' },
      { label: 'Overview', path: '/docs/http/overview' },
    ])
    expect(node?.itemListElement.map((i) => [i.position, i.name])).toEqual([
      [1, 'Docs'],
      [2, 'HTTP'],
      [3, 'Overview'],
    ])
  })

  it('covers an example', () => {
    const node = breadcrumbNode([
      { label: 'Resources', type: 'root', path: '/resources' },
      { label: 'Examples', path: '/resources/examples' },
      { label: 'Mokapi Petstore', path: '/resources/examples/petstore' },
    ])
    expect(node?.itemListElement[2]).toMatchObject({ position: 3, item: 'https://mokapi.io/resources/examples/petstore' })
  })
})

describe('graph', () => {
  it('adds the full organization to every graph', () => {
    const result = graph(websiteNode())
    expect(result['@context']).toBe('https://schema.org')
    expect(result['@graph'][0]).toEqual({
      '@type': 'Organization',
      '@id': organizationId,
      name: 'Mokapi',
      url: 'https://mokapi.io',
      logo: 'https://mokapi.io/logo.png',
      sameAs: [
        'https://github.com/marle3003/mokapi',
        'https://hub.docker.com/r/mokapi/mokapi',
        'https://www.npmjs.com/package/go-mokapi',
      ],
    })
    expect(result['@graph']).toHaveLength(2)
  })

  it('does not repeat an organization that is passed in', () => {
    const result = graph(organizationNode(), websiteNode())
    expect(result['@graph'].filter((n) => n['@type'] === 'Organization')).toHaveLength(1)
  })

  it('builds the home graph with publisher references', () => {
    const result = graph(organizationNode(), websiteNode(), softwareApplicationNode('1.2.3'))
    const [organization, website, software] = result['@graph']
    expect(organization?.['@type']).toBe('Organization')
    expect(website).toEqual({
      '@type': 'WebSite',
      '@id': 'https://mokapi.io/#website',
      name: 'Mokapi',
      url: 'https://mokapi.io',
      publisher: { '@id': organizationId },
    })
    expect(software).toMatchObject({
      '@type': 'SoftwareApplication',
      name: 'Mokapi',
      softwareVersion: '1.2.3',
      publisher: { '@id': organizationId },
    })
    expect(JSON.stringify(result)).not.toContain('SearchAction')
  })

  it('has one @context for the whole graph', () => {
    const [, software] = graph(softwareApplicationNode('1.0.0'))['@graph']
    expect(software).not.toHaveProperty('@context')
  })
})
