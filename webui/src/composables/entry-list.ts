import { computed } from 'vue'
import { splitTemplate } from '@/composables/channel'
import { useLocalStorage } from '@/composables/local-storage'
import { markdownText } from '@/composables/markdown'
import { groupRows, selectedTags, type TagGrouping, type TagInfo } from '@/composables/tag-group'
import { useTableFilter } from '@/composables/table-filter'

// What a list of a service shows per entry (path, webhook, topic, channel, mailbox) and how it is
// filtered and grouped. The views that show the entries (EntryList.vue and the tables that it replaces)
// share this file, so that a service reads the same wherever it is listed.

export type EntryKind = 'paths' | 'webhooks' | 'topics' | 'channels' | 'mailboxes'

// What the text filter, the tag filter and the groups need of a row.
export interface EntryDescription {
  name: string
  summary?: string
  // the API leaves an empty list out of the JSON
  tags?: TagInfo[]
}

export interface ListEntry extends EntryDescription {
  tags: TagInfo[]
  failed: number
  // none for a webhook, there is no counter for them
  count?: number
  deprecated: boolean
}

function sum<T>(items: T[] | undefined, valueOf: (item: T) => number): number {
  return (items ?? []).reduce((total, item) => total + valueOf(item), 0)
}

function uniqueTags(names: (string[] | undefined)[]): TagInfo[] {
  return [...new Set(names.flatMap(n => n ?? []))].map(name => ({ name }))
}

// A path or webhook with several operations has no summary of its own to show unless it says one.
function summaryOf(own: string | undefined, operations: { summary?: string }[] | undefined): string | undefined {
  return own || (operations?.length === 1 ? operations[0]?.summary || undefined : undefined)
}

function allDeprecated(operations: { deprecated: boolean }[] | undefined): boolean {
  return !!operations?.length && operations.every(o => o.deprecated)
}

const pathSummary = (path: HttpPath) => summaryOf(path.summary, path.operations)

export function pathDescription(path: HttpPath): EntryDescription & { tags: TagInfo[] } {
  return { name: path.path, summary: pathSummary(path), tags: uniqueTags((path.operations ?? []).map(o => o.tags)) }
}

const pathRequests = (path: HttpPath) => sum(path.operations, o => o.metrics.requests_total)
const pathFailures = (path: HttpPath) => sum(path.operations, o => o.metrics.requests_errors_total)
const isPathDeprecated = (path: HttpPath) => allDeprecated(path.operations)

export function pathEntries(service: HttpService): ListEntry[] {
  return (service.paths ?? []).map(path => ({
    ...pathDescription(path),
    count: pathRequests(path),
    failed: pathFailures(path),
    deprecated: isPathDeprecated(path),
  }))
}

// The tags of the service come first, with their description, then those that only an operation names.
// A service without tags of its own offers none, as the table of the paths always did.
export function httpTags(service: HttpService): TagInfo[] {
  if (!service.tags) {
    return []
  }
  const result: TagInfo[] = service.tags.map(t => ({ name: t.name, description: t.description ?? t.summary }))
  const known = new Set(result.map(t => t.name))
  for (const path of service.paths ?? []) {
    for (const tag of pathDescription(path).tags) {
      if (!known.has(tag.name)) {
        known.add(tag.name)
        result.push(tag)
      }
    }
  }
  return result
}

export function webhookEntries(service: HttpService): ListEntry[] {
  return (service.webhooks ?? []).map(webhook => ({
    name: webhook.name,
    summary: summaryOf(webhook.summary, webhook.operations),
    tags: [],
    failed: 0,
    deprecated: allDeprecated(webhook.operations),
  }))
}

type Channel = { name: string, summary?: string, tags?: TagInfo[] }

function channelEntry(channel: Channel, count: number, failed: number): ListEntry {
  return { name: channel.name, summary: channel.summary, tags: channel.tags ?? [], count, failed, deprecated: false }
}

// Kafka and MQTT
export function topicEntries(service: { topics?: (Channel & { metrics: { messages_total: number } })[] }): ListEntry[] {
  return (service.topics ?? []).map(topic => channelEntry(topic, topic.metrics.messages_total, 0))
}

export function channelEntries(service: WebsocketService): ListEntry[] {
  return (service.channels ?? []).map(channel => channelEntry(channel, channel.metrics.messages_total, channel.metrics.messages_error_total))
}

export function mailboxEntries(service: MailService): ListEntry[] {
  return (service.mailboxes ?? []).map(mailbox => ({
    name: mailbox.name,
    summary: markdownText(mailbox.description) || undefined,
    tags: [],
    count: mailbox.numMessages,
    failed: 0,
    deprecated: false,
  }))
}

// The state of one list: the tag chips, the text filter on what the chips leave, and the groups to
// show. The selection of the chips and the grouping are kept per service (`storageKey`, e.g.
// `kafka-Orders`). The text isn't kept, so whoever owns the list owns it too. `knownTags` says which tags
// to offer, by default those of the rows.
export function useEntryList<R>(
  rows: () => R[] | undefined,
  describe: (row: R) => EntryDescription,
  storageKey: string,
  knownTags?: () => TagInfo[],
) {
  const tags = useLocalStorage<string[]>(`${storageKey}-tags`, ['__all'])
  const grouping = useLocalStorage<TagGrouping>(`${storageKey}-group`, 'az')
  const tagInfosOf = (row: R) => describe(row).tags ?? []
  const tagsOf = (row: R) => tagInfosOf(row).map(t => t.name)

  const allTags = computed(() => {
    if (knownTags) {
      return knownTags()
    }
    const byName = new Map<string, TagInfo>()
    for (const row of rows() ?? []) {
      for (const tag of tagInfosOf(row)) {
        if (!byName.has(tag.name)) {
          byName.set(tag.name, tag)
        }
      }
    }
    return [...byName.values()]
  })

  const selected = computed(() => {
    const all = rows() ?? []
    return tags.value.includes('__all') ? all : all.filter(row => tagsOf(row).some(name => tags.value.includes(name)))
  })

  const filter = useTableFilter(selected, row => [describe(row).name, describe(row).summary])

  // the chips alone leave nothing, whatever the text says
  const noTagMatch = computed(() => (rows() ?? []).length > 0 && selected.value.length === 0)

  const groups = computed(() => groupRows(filter.rows.value, grouping.value, {
    nameOf: row => describe(row).name,
    tagsOf,
    tags: allTags.value,
    onlyTags: selectedTags(tags.value),
  }))

  function clearTags() {
    tags.value = ['__all']
  }

  return { tags, grouping, allTags, filter, groups, noTagMatch, clearTags }
}

export type EntryListState<R = ListEntry> = ReturnType<typeof useEntryList<R>>

export interface NameSegment {
  text: string
  // a parameter of a template ("{roomId}")
  param: boolean
}

// A long name breaks after `/` and `.` and is never cut off. A parameter of a template stays in one
// piece. A view puts the break opportunity (`<wbr>`) after each segment.
export function nameSegments(name: string): NameSegment[] {
  return splitTemplate(name).flatMap(({ text, param }): NameSegment[] =>
    param ? [{ text, param }] : text.split(/(?<=[/.])/).map(part => ({ text: part, param: false })))
}

// How far the list has to scroll so that an entry is in view: not at all if it is, otherwise to the
// middle of the list.
export function revealOffset(item: { top: number, bottom: number }, view: { top: number, bottom: number }): number {
  if (item.top >= view.top && item.bottom <= view.bottom) {
    return 0
  }
  return (item.top + item.bottom - view.top - view.bottom) / 2
}
