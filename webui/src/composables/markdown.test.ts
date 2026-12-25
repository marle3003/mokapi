import { describe, expect, it } from 'vitest'
import { markdownText, useMarkdown } from './markdown'

describe('useMarkdown', () => {
  it('adds lazy loading to an image whose alt text contains ">"', () => {
    const { content } = useMarkdown('![a > b](/docs/x/y.png)')
    expect(content).toContain('alt="a &gt; b"')
    expect(content).toMatch(/alt="a &gt; b"[^>]* loading="lazy" decoding="async"/)
  })

  describe('image attributes', () => {
    const render = (markdown: string) => {
      const { content } = useMarkdown(markdown)
      return new DOMParser().parseFromString(content!, 'text/html')
    }

    it('keeps a double quote in the alt text inside the alt attribute', () => {
      const img = render('![a "q" b](/docs/x/y.png)').querySelector('img')!
      expect(img.getAttribute('alt')).toBe('a "q" b')
      expect(img.getAttributeNames()).not.toContain('q"')
    })

    it('keeps a double quote in the title inside the title attribute and caption', () => {
      const doc = render('![a](/docs/x/y.png "say \\"hi\\" > bye")')
      expect(doc.querySelector('img')!.getAttribute('title')).toBe('say "hi" > bye')
      expect(doc.querySelector('.image-caption')!.textContent).toBe('say "hi" > bye')
    })

    it('escapes "&" and "<" in the alt text', () => {
      const { content } = useMarkdown('![a & b < c](/docs/x/y.png)')
      expect(content).toContain('alt="a &amp; b &lt; c"')
    })

    it('does not escape an entity in the alt text twice', () => {
      const img = render('![a &amp; b](/docs/x/y.png)').querySelector('img')!
      expect(img.getAttribute('alt')).toBe('a & b')
    })

    it('renders a plain image unchanged', () => {
      const { content } = useMarkdown('![logo](/docs/x/y.png)')
      expect(content).toBe('<p><img   src="/docs/x/y.png" alt="logo" loading="lazy" decoding="async" /></p>\n')
    })
  })

  describe('carousel', () => {
    const markdown = `---
carousel:
  - title: 'He said "hi"'
    description: 'Tom & "Jerry" <b>'
    alt: 'a "q" b'
    img: /docs/x/y.png
---
{{ carousel key="carousel" }}
`

    it('keeps quotes in alt inside the alt attribute', () => {
      const { content } = useMarkdown(markdown)
      const doc = new DOMParser().parseFromString(content!, 'text/html')
      expect(doc.querySelector('.carousel-item img')!.getAttribute('alt')).toBe('a "q" b')
    })

    it('renders title and description as text', () => {
      const { content } = useMarkdown(markdown)
      const doc = new DOMParser().parseFromString(content!, 'text/html')
      expect(doc.querySelector('.carousel-caption h6')!.textContent).toBe('He said "hi"')
      expect(doc.querySelector('.carousel-caption p')!.textContent).toBe('Tom & "Jerry" <b>')
    })

    it('uses the title as alt when an item has no alt', () => {
      const { content } = useMarkdown(markdown.replace("    alt: 'a \"q\" b'\n", ''))
      const doc = new DOMParser().parseFromString(content!, 'text/html')
      expect(doc.querySelector('.carousel-item img')!.getAttribute('alt')).toBe('He said "hi"')
    })
  })
})

describe('markdownText', () => {
  it('is empty for no content', () => {
    expect(markdownText(undefined)).toBe('')
    expect(markdownText('')).toBe('')
  })

  it('drops the markup and keeps the text', () => {
    expect(markdownText('a <b>bold</b> word')).toBe('a bold word')
  })
})
