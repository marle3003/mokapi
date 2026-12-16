import { describe, expect, it } from 'vitest'
import { addLazyLoading } from './markdown-text'

describe('addLazyLoading', () => {
  it('adds loading and decoding to an image', () => {
    expect(addLazyLoading('<img src="a.png" alt="A">')).toBe('<img src="a.png" alt="A" loading="lazy" decoding="async">')
  })

  it('keeps a self-closing ending', () => {
    expect(addLazyLoading('<img src="a.png" />')).toBe('<img src="a.png" loading="lazy" decoding="async" />')
  })

  it('handles attributes before and after src', () => {
    expect(addLazyLoading('<img width="700" src="a.png" title="t">')).toBe(
      '<img width="700" src="a.png" title="t" loading="lazy" decoding="async">',
    )
  })

  it('leaves an image with its own loading attribute unchanged', () => {
    const html = '<img src="a.png" loading="eager">'
    expect(addLazyLoading(html)).toBe(html)
  })

  it('handles several images and keeps the text around them', () => {
    expect(addLazyLoading('<p><img src="a.png"> text <img src="b.png" loading="eager"><img src="c.png"/></p>')).toBe(
      '<p><img src="a.png" loading="lazy" decoding="async"> text <img src="b.png" loading="eager"><img src="c.png" loading="lazy" decoding="async"/></p>',
    )
  })

  it('does not touch other tags that start with img', () => {
    const html = '<imgx src="a.png">'
    expect(addLazyLoading(html)).toBe(html)
  })

  it('does not end the tag at a ">" inside a double-quoted attribute value', () => {
    expect(addLazyLoading('<img src="a.png" alt="a > b">')).toBe('<img src="a.png" alt="a > b" loading="lazy" decoding="async">')
  })

  it('does not end the tag at a ">" inside a single-quoted attribute value', () => {
    expect(addLazyLoading("<img src='a.png' alt='a > b'>")).toBe("<img src='a.png' alt='a > b' loading=\"lazy\" decoding=\"async\">")
  })

  it('adds lazy loading when "loading=" only appears inside another attribute value', () => {
    expect(addLazyLoading('<img src="a.png" alt="x loading=y">')).toBe('<img src="a.png" alt="x loading=y" loading="lazy" decoding="async">')
  })

  it('keeps a self-closing ending when a value contains ">"', () => {
    expect(addLazyLoading('<img src="a.png" alt="a > b" />')).toBe('<img src="a.png" alt="a > b" loading="lazy" decoding="async" />')
  })

  it('leaves a real loading attribute unchanged when another value contains ">"', () => {
    const html = '<img src="a.png" alt="a > b" loading="eager">'
    expect(addLazyLoading(html)).toBe(html)
  })

  it('leaves an unquoted loading attribute unchanged', () => {
    const html = '<img src="a.png" loading=eager>'
    expect(addLazyLoading(html)).toBe(html)
  })

  it('handles unquoted attribute values', () => {
    expect(addLazyLoading('<img src=a.png width=100>')).toBe('<img src=a.png width=100 loading="lazy" decoding="async">')
  })
})
