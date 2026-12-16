import { describe, expect, it } from 'vitest'
import { compareTools, compareToolsByFile, findCompareTool, formatLastChecked } from './compare-tools'
import { maxDescriptionLength, minDescriptionLength } from './description-length'
import { featureRows } from '@/views/compare/types'

const tools = Object.entries(compareToolsByFile)

describe('compare tool data', () => {
  it('has the five tools', () => {
    expect(Object.keys(compareToolsByFile).sort()).toEqual(['microcks', 'mockoon', 'mockserver', 'prism', 'wiremock'])
  })

  it('lists every tool once, in the card order', () => {
    expect(compareTools.map((tool) => tool.id)).toEqual(['wiremock', 'microcks', 'mockserver', 'prism', 'mockoon'])
  })

  describe.each(tools)('%s', (file, tool) => {
    it('has an id equal to the file name', () => {
      expect(tool.id).toBe(file)
    })

    it('has every feature row with a valid support value', () => {
      expect(Object.keys(tool.features).sort()).toEqual([...featureRows].sort())
      for (const row of featureRows) {
        expect(['yes', 'no', 'partial']).toContain(tool.features[row].support)
      }
    })

    it('has 3-5 FAQ entries with question and answer', () => {
      expect(tool.faq.length).toBeGreaterThanOrEqual(3)
      expect(tool.faq.length).toBeLessThanOrEqual(5)
      for (const { question, answer } of tool.faq) {
        expect(question).not.toBe('')
        expect(answer).not.toBe('')
      }
    })

    it('has card texts and docs links', () => {
      expect(tool.theyWin.length).toBeGreaterThan(0)
      expect(tool.weWin.length).toBeGreaterThan(0)
      expect(tool.docs.length).toBeGreaterThan(0)
      for (const doc of tool.docs) {
        expect(doc.path).toMatch(/^\/docs\//)
      }
    })

    it('has a migration example with at least one Mokapi snippet', () => {
      expect(tool.migration.theirs.code).not.toBe('')
      expect(tool.migration.mokapi.length).toBeGreaterThan(0)
      for (const snippet of [tool.migration.theirs, ...tool.migration.mokapi]) {
        expect(snippet.title).not.toBe('')
        expect(snippet.code).not.toBe('')
      }
    })

    it('has lastChecked as YYYY-MM', () => {
      expect(tool.lastChecked).toMatch(/^\d{4}-(0[1-9]|1[0-2])$/)
    })

    it(`has a description of ${minDescriptionLength}-${maxDescriptionLength} characters`, () => {
      expect(tool.meta.description.length).toBeGreaterThanOrEqual(minDescriptionLength)
      expect(tool.meta.description.length).toBeLessThanOrEqual(maxDescriptionLength)
    })

    it('has a title with "alternative" or "Mokapi vs"', () => {
      expect(tool.meta.title).toMatch(/alternative|Mokapi vs/i)
    })
  })
})

describe('findCompareTool', () => {
  it('finds a known tool', () => {
    expect(findCompareTool('wiremock')?.name).toBe('WireMock')
  })

  it('returns undefined for an unknown tool', () => {
    expect(findCompareTool('foo')).toBeUndefined()
  })
})

describe('formatLastChecked', () => {
  it('writes the month name', () => {
    expect(formatLastChecked('2026-12')).toBe('December 2026')
    expect(formatLastChecked('2027-01')).toBe('January 2027')
  })
})
