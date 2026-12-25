import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { matchesText, useTableFilter } from './table-filter'

describe('matchesText', () => {
  it('matches every row for an empty text', () => {
    expect(matchesText('', ['/pets'])).toBe(true)
    expect(matchesText('   ', [])).toBe(true)
  })

  it('finds the text anywhere in a field, ignoring case', () => {
    expect(matchesText('PET', ['/store/pets/{id}'])).toBe(true)
    expect(matchesText('{id}', ['/store/pets/{id}'])).toBe(true)
  })

  it('looks at every field and skips the ones a row doesn\'t have', () => {
    expect(matchesText('stock', ['/warehouse', undefined, 'Stock of a warehouse'])).toBe(true)
    expect(matchesText('stock', ['/warehouse', undefined])).toBe(false)
  })

  it('ignores spaces around the text', () => {
    expect(matchesText('  pets ', ['/pets'])).toBe(true)
  })

  it('matches the text as typed, not as a pattern', () => {
    expect(matchesText('.*', ['/pets'])).toBe(false)
    expect(matchesText('{id', ['/pets/{id}'])).toBe(true)
  })
})

describe('useTableFilter', () => {
  interface Row { path: string, summary?: string }
  const rows = ref<Row[]>([
    { path: '/pets', summary: 'All pets' },
    { path: '/store', summary: 'The store' },
    { path: '/users' },
  ])
  const fieldsOf = (row: Row) => [row.path, row.summary]

  function filter() {
    return useTableFilter(rows, fieldsOf)
  }

  it('starts without a filter: all rows, no empty result', () => {
    const { text, rows: shown, noMatch } = filter()

    expect(text.value).toBe('')
    expect(shown.value).toHaveLength(3)
    expect(noMatch.value).toBe(false)
  })

  it('keeps the rows with the text in a field', () => {
    const { text, rows: shown } = filter()

    text.value = 'store'

    expect(shown.value.map(r => r.path)).toEqual(['/store'])
  })

  it('has no match for a text no row contains, and keeps the text for the message', () => {
    const { text, rows: shown, noMatch, term } = filter()

    text.value = '  nothing '

    expect(shown.value).toEqual([])
    expect(noMatch.value).toBe(true)
    expect(term.value).toBe('nothing')
  })

  it('has no match only because of the text: without rows there is nothing to match', () => {
    const none = ref<Row[]>([])
    const { text, noMatch } = useTableFilter(none, fieldsOf)

    expect(noMatch.value).toBe(false)
    text.value = 'pets'
    expect(noMatch.value).toBe(false)
  })

  it('follows the rows while the text stays', async () => {
    const { text, rows: shown } = filter()
    text.value = 'pets'
    expect(shown.value).toHaveLength(1)

    rows.value = [...rows.value, { path: '/pets/{id}' }]
    await nextTick()

    expect(shown.value.map(r => r.path)).toEqual(['/pets', '/pets/{id}'])
    rows.value = rows.value.slice(0, 3)
  })

  it('clears the filter', () => {
    const { text, rows: shown, noMatch, clear } = filter()
    text.value = 'nothing'

    clear()

    expect(text.value).toBe('')
    expect(shown.value).toHaveLength(3)
    expect(noMatch.value).toBe(false)
  })
})
