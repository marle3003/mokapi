import { describe, expect, it, vi } from 'vitest'
import { useMarkdown } from './markdown'
import { createLinkChecker, type DocsSite } from './docs-link-check'

// the renderer reads the current route at render time, see docs-link-check.ts
const route = vi.hoisted(() => ({ path: '/' }))
vi.mock('@/router', () => ({
  useRouter: () => ({ currentRoute: { value: route } })
}))
vi.mock('#docs-images', () => ({ images: {} }))

const config: DocConfig = {
  Docs: {
    label: 'Docs',
    type: 'root',
    items: [
      { label: 'Welcome', source: 'welcome.md', path: '/docs/welcome' },
      { label: 'Other', source: 'guide/other.md', path: '/docs/guide/other' },
      { label: 'No file', source: 'no-file.md', path: '/docs/no-file' },
    ]
  }
}

const otherPage = '## Target\n\n<a id="manual"></a>\n\nText'

function renderLikeWebsite(source: string, pagePath: string): string {
  route.path = pagePath
  return useMarkdown(source, false, { headingIds: true }).content ?? ''
}

function checkerFor(site: Partial<DocsSite>) {
  return createLinkChecker({
    config,
    sources: {},
    docsFiles: new Set(),
    publicFiles: new Set(),
    isRoute: () => true,
    render: renderLikeWebsite,
    ...site
  })
}

const welcome = config.Docs!.items![0]!
const other = config.Docs!.items![1]!

// Checks the page /docs/welcome with the given Markdown next to a second page /docs/guide/other.
function check(markdown: string): string[] {
  return checkerFor({
    sources: { 'welcome.md': markdown, 'guide/other.md': otherPage },
    docsFiles: new Set(['guide/image.png']),
    publicFiles: new Set(['logo.png']),
    isRoute: (path) => path === '/dashboard-demo'
  }).brokenLinks(welcome)
}

describe('docs link check', () => {
  it('reports nothing for a page with valid links', () => {
    const problems = check([
      '[other](/docs/guide/other)',
      '[with md](./guide/other.md)',
      '[heading](/docs/guide/other#target)',
      '[hand-written id](/docs/guide/other#manual)',
      '[in page](#intro)',
      '[mokapi.io](https://mokapi.io/docs/guide/other#target)',
      '[www](https://www.mokapi.io/docs/guide/other)',
      '[route](/dashboard-demo)',
      '[external](https://example.com/nope)',
      '[mail](mailto:info@example.com)',
      '![docs image](/docs/guide/image.png)',
      '![public image](/logo.png)',
      '',
      '## Intro'
    ].join('\n\n'))

    expect(problems).toEqual([])
  })

  it('reports a page that is not registered in config.json', () => {
    expect(check('[Missing](/docs/guide/missing)')).toEqual([
      '/docs/guide/missing ("Missing"): page not registered in docs/config.json'
    ])
  })

  it('reports a heading that does not exist on the target page', () => {
    expect(check('[Other](/docs/guide/other#nope)')).toEqual([
      '/docs/guide/other#nope ("Other"): no element with id "nope"'
    ])
  })

  it('reports an in-page anchor that does not exist', () => {
    expect(check('[Intro](#nope)\n\n## Intro')).toEqual([
      '/docs/welcome#nope ("Intro"): no element with id "nope"'
    ])
  })

  it('reports a relative .md link to a page that does not exist', () => {
    expect(check('[Gone](./gone.md)')).toEqual([
      '/docs/gone ("Gone"): page not registered in docs/config.json'
    ])
  })

  it('reports a route that does not exist', () => {
    expect(check('[Unknown](/unknown)')).toEqual([
      '/unknown ("Unknown"): no page or route'
    ])
  })

  it('reports an anchor on a route without Markdown', () => {
    expect(check('[Demo](/dashboard-demo#x)')).toEqual([
      '/dashboard-demo#x ("Demo"): anchor on a route without Markdown'
    ])
  })

  it('reports an anchor on a page whose file is missing', () => {
    expect(check('[Gone](/docs/no-file#x)')).toEqual([
      '/docs/no-file#x ("Gone"): anchor on a page without Markdown'
    ])
  })

  it('reports a redirect route instead of following it', () => {
    expect(check('[Old](/docs/examples/foo)')).toEqual([
      '/docs/examples/foo ("Old"): page not registered in docs/config.json'
    ])
  })

  it('reports an image below /docs that does not exist', () => {
    expect(check('![Chart](/docs/guide/missing.png)')).toEqual([
      '/docs/guide/missing.png ("Chart"): image file not found'
    ])
  })

  it('reports an image of the public folder that does not exist', () => {
    expect(check('![Logo](/missing.png)')).toEqual([
      '/missing.png ("Logo"): image file not found'
    ])
  })

  it('reports a mokapi.io link with a missing anchor like the same path without origin', () => {
    expect(check('[Other](https://mokapi.io/docs/guide/other#nope)')).toEqual([
      '/docs/guide/other#nope ("Other"): no element with id "nope"'
    ])
  })

  it('checks links of a box body and of box url', () => {
    const problems = check([
      '``` box=tip url=[More](/docs/guide/gone.md)',
      'See [text](./other-gone.md)',
      '```'
    ].join('\n'))

    expect(problems).toEqual([
      '/docs/other-gone ("text"): page not registered in docs/config.json',
      '/docs/guide/gone ("More"): page not registered in docs/config.json'
    ])
  })

  it('checks a link written as HTML', () => {
    expect(check('<a href="/docs/guide/missing">Raw</a>')).toEqual([
      '/docs/guide/missing ("Raw"): page not registered in docs/config.json'
    ])
  })

  it('resolves a link without leading slash against the base of the site', () => {
    expect(check('<a href="docs/guide/other">Raw</a>')).toEqual([])
  })

  it('ignores a link inside a code block', () => {
    expect(check('```\n[Missing](/docs/guide/missing)\n```\n\n`[x](/missing)`')).toEqual([])
  })

  it('lists every broken link of the page', () => {
    expect(check('[A](/docs/a)\n\n[B](/docs/b)')).toHaveLength(2)
  })

  it('reports a page that renders to nothing', () => {
    const checker = checkerFor({ sources: { 'welcome.md': 'text' }, render: () => '' })

    expect(checker.brokenLinks(welcome)).toEqual(['page renders no HTML'])
  })

  it('renders every page once', () => {
    const render = vi.fn((source: string) => `<h2 id="x">${source}</h2><a href="/docs/guide/other#x">a</a>`)
    const checker = checkerFor({ sources: { 'welcome.md': 'a', 'guide/other.md': 'b' }, render })

    checker.brokenLinks(welcome)
    checker.brokenLinks(other)

    expect(render).toHaveBeenCalledTimes(2)
  })
})
