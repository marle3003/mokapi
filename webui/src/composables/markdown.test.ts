import { describe, expect, it } from 'vitest'
import { useMarkdown } from './markdown'

describe('useMarkdown', () => {
  it('adds lazy loading to an image whose alt text contains ">"', () => {
    const { content } = useMarkdown('![a > b](/docs/x/y.png)')
    expect(content).toContain('alt="a > b"')
    expect(content).toMatch(/alt="a > b"[^>]* loading="lazy" decoding="async"/)
  })
})
