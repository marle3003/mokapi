import { computed } from 'vue'
import { useLocalStorage } from '@/composables/local-storage'
import { groupRows, selectedTags, tagNames, type TagGrouping } from '@/composables/tag-group'
import { useTableFilter } from '@/composables/table-filter'

// The rows of a table of topics or channels: the tag chips, the text filter on what the chips leave,
// and the groups to show. The selection of the chips and the grouping are kept per service
// (`storageKey`, e.g. `kafka-Orders`).
export function useChannelRows<C extends { name: string, summary?: string, tags?: Tag[] }>(
  channels: () => C[] | undefined,
  storageKey: string,
) {
  const tags = useLocalStorage<string[]>(`${storageKey}-tags`, ['__all'])
  const grouping = useLocalStorage<TagGrouping>(`${storageKey}-group`, 'az')

  const allTags = computed(() => {
    const byName = new Map<string, Tag>()
    for (const channel of channels() ?? []) {
      for (const tag of channel.tags ?? []) {
        if (!byName.has(tag.name)) {
          byName.set(tag.name, tag)
        }
      }
    }
    return [...byName.values()]
  })

  const selected = computed(() => {
    const rows = channels() ?? []
    if (tags.value.includes('__all')) {
      return rows
    }
    return rows.filter(row => tagNames(row).some(name => tags.value.includes(name)))
  })

  const filter = useTableFilter(selected, channel => [channel.name, channel.summary])

  const groups = computed(() => groupRows(filter.rows.value, grouping.value, {
    nameOf: channel => channel.name,
    tagsOf: tagNames,
    tags: allTags.value,
    onlyTags: selectedTags(tags.value),
  }))

  return { tags, grouping, allTags, filter, groups }
}
