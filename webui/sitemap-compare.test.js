// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { comparePages } from './sitemap-compare.js'

describe('comparePages', () => {
  it('has one page per tool data file', () => {
    expect(comparePages().map((page) => page.url)).toEqual([
      'https://mokapi.io/compare/microcks',
      'https://mokapi.io/compare/mockoon',
      'https://mokapi.io/compare/mockserver',
      'https://mokapi.io/compare/prism',
      'https://mokapi.io/compare/wiremock',
    ])
  })

  it('points at the data file, so lastmod comes from it', () => {
    expect(comparePages().map((page) => page.file)).toContain('./src/views/compare/wiremock.ts')
  })

  it('leaves out types.ts', () => {
    expect(comparePages().some((page) => page.file.endsWith('types.ts'))).toBe(false)
  })
})
