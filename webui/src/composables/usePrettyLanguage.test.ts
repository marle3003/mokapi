import { describe, expect, it } from 'vitest'
import { usePrettyLanguage } from '@/composables/usePrettyLanguage'

describe('usePrettyLanguage', () => {
    const { formatLanguage, getLanguage } = usePrettyLanguage()

    // Mokapi leaves out the content type of a request body that was sent without one
    it('shows a body without content type as it is', () => {
        expect(formatLanguage('{"a":1}', undefined as unknown as string)).toBe('{"a":1}')
        expect(formatLanguage('{"a":1}', '')).toBe('{"a":1}')
        expect(getLanguage('')).toBe('text')
    })

    it('formats a JSON body', () => {
        expect(formatLanguage('{"a":1}', 'application/json')).toBe('{\n  "a": 1\n}')
        expect(getLanguage('application/json')).toBe('json')
    })
})
