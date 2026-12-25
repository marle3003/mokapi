import { computed, ref, toValue, type MaybeRefOrGetter } from 'vue'

// Without a text every row matches. Otherwise one field must contain it, as typed and in any case.
export function matchesText(text: string, fields: (string | undefined)[]): boolean {
  const term = text.trim().toLowerCase()
  return term === '' || fields.some(field => field?.toLowerCase().includes(term))
}

// The text filter of a table. `rows` are the rows left after the other filters (tags), `fieldsOf`
// says which texts of a row the user searches (name or path, summary).
export function useTableFilter<T>(rows: MaybeRefOrGetter<T[]>, fieldsOf: (row: T) => (string | undefined)[]) {
  const text = ref('')
  const term = computed(() => text.value.trim())
  const matching = computed(() => toValue(rows).filter(row => matchesText(text.value, fieldsOf(row))))
  // a table without rows has nothing the text could miss
  const noMatch = computed(() => term.value !== '' && toValue(rows).length > 0 && matching.value.length === 0)

  function clear() {
    text.value = ''
  }

  return { text, term, rows: matching, noMatch, clear }
}
