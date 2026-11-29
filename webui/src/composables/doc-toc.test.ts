import { describe, expect, it } from 'vitest'
import { activeHeadingId } from './doc-toc'

const offset = 80

function at(...tops: number[]) {
  return tops.map((top, i) => ({ id: `h${i + 1}`, top }))
}

describe('active heading of the table of contents', () => {
  it('is the first heading while all headings are below the header', () => {
    expect(activeHeadingId(at(300, 800, 1200), offset)).toBe('h1')
  })

  it('is the last heading that reached the header', () => {
    expect(activeHeadingId(at(-900, -200, 40, 600), offset)).toBe('h3')
  })

  it('includes a heading exactly at the offset', () => {
    expect(activeHeadingId(at(-200, 80, 500), offset)).toBe('h2')
  })

  it('is the last heading when the page is scrolled past all of them', () => {
    expect(activeHeadingId(at(-900, -500, -100), offset)).toBe('h3')
  })

  it('is undefined without headings', () => {
    expect(activeHeadingId([], offset)).toBeUndefined()
  })
})
