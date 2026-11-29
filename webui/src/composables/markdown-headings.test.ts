import { describe, expect, it, vi } from 'vitest'
import { useMarkdown } from './markdown'

// markdown-links.ts reads the current route; the real router pulls in most views
vi.mock('@/router', () => ({
  useRouter: () => ({ currentRoute: { value: { path: '/docs/page' } } })
}))

function render(markdown: string, options: { headingIds?: boolean } = { headingIds: true }) {
  const { content, headings } = useMarkdown(markdown, false, options)
  const root = document.createElement('div')
  root.innerHTML = content ?? ''
  return { root, headings }
}

function headingIds(markdown: string): string[] {
  const { root } = render(markdown)
  return [...root.querySelectorAll('h1, h2, h3, h4, h5, h6')].map((h) => h.id)
}

function idOf(heading: string): string {
  return headingIds(`## ${heading}`)[0]!
}

describe('heading ids', () => {
  it.each([
    ['What\'s new?', 'whats-new'],
    ['Validate a request and response', 'validate-a-request-and-response'],
    ['TempDir', 'tempdir'],
    ['log_level and some-thing', 'log_level-and-some-thing'],
    ['1. Define a Mail Server', '1-define-a-mail-server'],
    ['Foo & Bar', 'foo--bar'],
    ['Über uns', 'über-uns'],
    ['Cafe\u0301 menu', 'cafe\u0301-menu'],
  ])('%s becomes %s', (heading, id) => {
    expect(idOf(heading)).toBe(id)
  })

  it('keeps the text of inline code and drops its markup', () => {
    expect(idOf('Handle `javascript.modules` option')).toBe('handle-javascriptmodules-option')
  })

  it('ignores icons and other inline HTML', () => {
    expect(idOf('<span class="bi bi-gear"></span> Settings')).toBe('settings')
  })

  it('ignores a hand-written anchor without id', () => {
    expect(idOf('<a name="environments"></a>Environments')).toBe('environments')
  })

  it('ignores images', () => {
    expect(idOf('![logo](logo.png) Branding')).toBe('branding')
  })

  it('keeps the text of a link', () => {
    expect(idOf('[Partial responses](other.md)')).toBe('partial-responses')
  })

  it('gives h2 to h6 an id and h1 none', () => {
    const ids = headingIds('# One\n\n## Two\n\n### Three\n\n#### Four\n\n##### Five\n\n###### Six')

    expect(ids).toEqual(['', 'two', 'three', 'four', 'five', 'six'])
  })

  it('numbers duplicates on the same page', () => {
    const ids = headingIds('## Examples\n\n## Other\n\n## Examples\n\n### Examples')

    expect(ids).toEqual(['examples', 'other', 'examples-1', 'examples-2'])
  })

  it('starts counting again for every render', () => {
    render('## Examples\n\n## Examples')

    expect(headingIds('## Examples')).toEqual(['examples'])
  })

  it('gives no id to a heading without text', () => {
    const { root, headings } = render('## <span class="bi bi-gear"></span>\n\n## Next')

    expect([...root.querySelectorAll('h2')].map((h) => h.id)).toEqual(['', 'next'])
    expect(headings).toEqual([{ level: 2, id: 'next', text: 'Next' }])
  })

  it('does not add a second id when the heading has a hand-written anchor with that id', () => {
    const { root, headings } = render('## <a id="log-level" name="log-level"></a>log-level')

    const heading = root.querySelector('h2')!
    expect(heading.id).toBe('')
    expect(root.querySelectorAll('[id="log-level"]')).toHaveLength(1)
    expect(headings).toEqual([{ level: 2, id: 'log-level', text: 'log-level' }])
  })

  it('leaves the id of a hand-written anchor to its heading, also when another heading has the same text', () => {
    const { root, headings } = render('### Certificates\n\n## <a id="certificates" name="certificates"></a>certificates')

    expect(root.querySelectorAll('[id="certificates"]')).toHaveLength(1)
    expect(root.querySelector('a#certificates')).not.toBeNull()
    expect(headings.map((h) => h.id)).toEqual(['certificates-1', 'certificates'])
    expect(root.querySelector('h3')!.id).toBe('certificates-1')
  })

  it('gives headings in tabs an id', () => {
    const { root } = render('::: tabs\n@tab "One"\n### Inside\n:::')

    expect(root.querySelector('h3')!.id).toBe('inside')
  })
})

describe('headings list', () => {
  it('lists h2 and h3 in document order with level, id and text', () => {
    const { headings } = render('# Title\n\n## First\n\n### Nested\n\n#### Deep\n\n## Second')

    expect(headings).toEqual([
      { level: 2, id: 'first', text: 'First' },
      { level: 3, id: 'nested', text: 'Nested' },
      { level: 2, id: 'second', text: 'Second' },
    ])
  })

  it('has the plain text of the heading: no icons, inline code text kept', () => {
    const { headings } = render('## <span class="bi bi-gear"></span> Use `mokapi.http` & more')

    expect(headings).toEqual([{ level: 2, id: 'use-mokapihttp--more', text: 'Use mokapi.http & more' }])
  })

  it('lists duplicates with their numbered ids', () => {
    const { headings } = render('## Examples\n\n## Examples')

    expect(headings.map((h) => h.id)).toEqual(['examples', 'examples-1'])
  })

  it('does not list headings in tabs', () => {
    const { headings } = render('## Before\n\n::: tabs\n@tab "One"\n### Inside\n:::\n\n## After')

    expect(headings.map((h) => h.text)).toEqual(['Before', 'After'])
  })

  it('starts empty for every render', () => {
    render('## First')

    expect(render('## Second').headings).toEqual([{ level: 2, id: 'second', text: 'Second' }])
  })
})

describe('without the headingIds option', () => {
  it('adds no ids and lists no headings', () => {
    const { root, headings } = render('## First\n\n### Second', {})

    expect([...root.querySelectorAll('h2, h3')].map((h) => h.id)).toEqual(['', ''])
    expect(headings).toEqual([])
  })

  it('returns no headings for empty content', () => {
    expect(useMarkdown('', false, { headingIds: true }).headings).toEqual([])
  })
})
