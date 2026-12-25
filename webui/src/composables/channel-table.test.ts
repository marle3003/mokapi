import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { useChannelRows } from './channel-table'

type Row = { name: string, summary?: string, tags?: Tag[] }

const orders: Row = { name: 'shop.orders', summary: 'New orders', tags: [{ name: 'orders', description: 'Everything about orders' }] }
const payments: Row = { name: 'shop.payments', summary: 'Payments of the shop', tags: [{ name: 'billing', description: '' }, { name: 'orders', description: '' }] }
const shipments: Row = { name: 'shipments' }

const names = (rows: Row[]) => rows.map(r => r.name)
// the selection is kept per key in a store of the module: every test has a service of its own
let services = 0
const service = () => `kafka-Service${++services}`

describe('useChannelRows', () => {
  it('lists the tags of all rows once', () => {
    const { allTags } = useChannelRows(() => [orders, payments, shipments], service())

    expect(allTags.value.map(t => t.name)).toEqual(['orders', 'billing'])
  })

  it('has no tags and no rows for a service without them', () => {
    const { allTags, filter, groups } = useChannelRows(() => undefined, service())

    expect(allTags.value).toEqual([])
    expect(filter.rows.value).toEqual([])
    expect(groups.value).toEqual([])
  })

  it('shows every row while all tags are selected, sorted by name', () => {
    const { groups } = useChannelRows(() => [shipments, payments, orders], service())

    expect(groups.value).toHaveLength(1)
    expect(names(groups.value[0].rows)).toEqual(['shipments', 'shop.orders', 'shop.payments'])
  })

  it('shows only the rows with a selected tag', () => {
    const { tags, groups } = useChannelRows(() => [orders, payments, shipments], service())

    tags.value = ['billing']

    expect(names(groups.value[0].rows)).toEqual(['shop.payments'])
  })

  it('applies the text filter to what the tag chips leave', () => {
    const { tags, filter, groups } = useChannelRows(() => [orders, payments, shipments], service())
    tags.value = ['orders']

    filter.text.value = 'payments of'

    expect(names(groups.value[0].rows)).toEqual(['shop.payments'])
    filter.text.value = 'shipments'
    expect(filter.noMatch.value).toBe(true)
  })

  it('groups by tag with the description of the tag', () => {
    const { grouping, groups } = useChannelRows(() => [orders, payments, shipments], service())

    grouping.value = 'tag'

    expect(groups.value.map(g => g.heading)).toEqual(['billing', 'orders', 'Untagged'])
    expect(groups.value.find(g => g.heading === 'orders')?.description).toBe('Everything about orders')
  })

  it('keeps the selection of the tags and the grouping per service and protocol', () => {
    const kafka = useChannelRows(() => [orders], 'kafka-Persisted')
    kafka.tags.value = ['orders']
    kafka.grouping.value = 'tag'

    const again = useChannelRows(() => [orders], 'kafka-Persisted')
    const other = useChannelRows(() => [orders], 'mqtt-Persisted')

    expect(again.tags.value).toEqual(['orders'])
    expect(again.grouping.value).toBe('tag')
    expect(other.tags.value).toEqual(['__all'])
    expect(other.grouping.value).toBe('az')
  })

  it('follows rows that change', async () => {
    const rows = ref<Row[]>([orders])
    const { groups } = useChannelRows(() => rows.value, service())

    rows.value = [orders, shipments]
    await nextTick()

    expect(names(groups.value[0].rows)).toEqual(['shipments', 'shop.orders'])
  })
})
