import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import {
  channelEntries, httpTags, mailboxEntries, nameSegments, pathDescription, pathEntries, revealOffset, topicEntries,
  useEntryList, webhookEntries,
} from './entry-list'

const noTraffic = { requests_total: 0, requests_errors_total: 0, request_timestamp: 0 }

function operation(method: string, extra: Partial<HttpOperationInfo> = {}): HttpOperationInfo {
  return {
    method, summary: '', description: '', operationId: '', deprecated: false, tags: [], status: 'valid',
    metrics: noTraffic, ...extra,
  }
}

function path(name: string, operations: HttpOperationInfo[] | undefined, extra: Partial<HttpPath> = {}): HttpPath {
  return { path: name, summary: '', description: '', status: 'valid', operations, ...extra }
}

function httpService(paths: HttpPath[], tags?: HttpTag[]): HttpService {
  return { name: 'Shop', paths, tags, servers: [] } as unknown as HttpService
}

const withTraffic = (total: number, errors: number) => ({ requests_total: total, requests_errors_total: errors, request_timestamp: 1 })

describe('entries of HTTP', () => {
  it('shows a path with the requests and failures of all its operations', () => {
    const service = httpService([path('/orders', [
      operation('get', { metrics: withTraffic(9, 0) }),
      operation('post', { metrics: withTraffic(3, 1) }),
    ])])

    const [entry] = pathEntries(service)

    expect(entry).toMatchObject({ name: '/orders', count: 12, failed: 1, deprecated: false })
  })

  it('shows a path without operations with zeros', () => {
    const [entry] = pathEntries(httpService([path('/empty', undefined)]))

    expect(entry).toMatchObject({ name: '/empty', count: 0, failed: 0, deprecated: false, tags: [] })
  })

  it('has no paths when the API leaves them out', () => {
    expect(pathEntries({ name: 'Shop' } as unknown as HttpService)).toEqual([])
  })

  it('takes the summary of the path, or of its only operation', () => {
    const entries = pathEntries(httpService([
      path('/a', [operation('get', { summary: 'of the operation' })], { summary: 'of the path' }),
      path('/b', [operation('get', { summary: 'of the only operation' })]),
      path('/c', [operation('get', { summary: 'one' }), operation('post', { summary: 'two' })]),
    ]))

    expect(entries.map(e => e.summary)).toEqual(['of the path', 'of the only operation', undefined])
  })

  it('marks a path as deprecated when every operation is', () => {
    const entries = pathEntries(httpService([
      path('/all', [operation('get', { deprecated: true }), operation('post', { deprecated: true })]),
      path('/some', [operation('get', { deprecated: true }), operation('post')]),
    ]))

    expect(entries.map(e => e.deprecated)).toEqual([true, false])
  })

  it('takes the tags of the operations, once each', () => {
    const [entry] = pathEntries(httpService([
      path('/pets', [operation('get', { tags: ['pet'] }), operation('post', { tags: ['pet', 'admin'] })]),
    ]))

    expect(entry.tags.map(t => t.name)).toEqual(['pet', 'admin'])
  })

  it('describes a path for the filter by its path, summary and tags', () => {
    const description = pathDescription(path('/pets', [operation('get', { summary: 'List pets', tags: ['pet'] })]))

    expect(description).toEqual({ name: '/pets', summary: 'List pets', tags: [{ name: 'pet' }] })
  })

  describe('tags', () => {
    it('offers the tags of the service with their description or summary, then those of the operations', () => {
      const service = httpService(
        [path('/pets', [operation('get', { tags: ['pet', 'extra'] })])],
        [{ name: 'order', description: 'Orders' }, { name: 'pet', summary: 'All about pets' }] as HttpTag[],
      )

      expect(httpTags(service)).toEqual([
        { name: 'order', description: 'Orders' },
        { name: 'pet', description: 'All about pets' },
        { name: 'extra' },
      ])
    })

    // the API leaves an empty list out of the JSON, and so far a service without tags had no tag filter
    it('offers none while the service has no tags of its own', () => {
      const service = httpService([path('/pets', [operation('get', { tags: ['pet'] })])], undefined)

      expect(httpTags(service)).toEqual([])
    })

    it('does not change the tags of the service', () => {
      const service = httpService([path('/pets', [operation('get', { tags: ['pet'] })])], [{ name: 'order' }] as HttpTag[])

      httpTags(service)

      expect(service.tags).toEqual([{ name: 'order' }])
    })
  })
})

describe('entries of webhooks', () => {
  const webhook = (name: string, operations: Partial<HttpWebhookOperationInfo>[], extra: Partial<HttpWebhook> = {}): HttpWebhook => ({
    name, operations: operations.map(o => ({ method: 'post', deprecated: false, ...o })), ...extra,
  })

  it('has a name and no counter, because webhooks have none', () => {
    const [entry] = webhookEntries({ webhooks: [webhook('newPet', [{}])] } as HttpService)

    expect(entry).toMatchObject({ name: 'newPet', failed: 0, deprecated: false, tags: [] })
    expect(entry.count).toBeUndefined()
  })

  it('takes the summary of the webhook, or of its only operation', () => {
    const entries = webhookEntries({
      webhooks: [
        webhook('a', [{ summary: 'operation' }], { summary: 'webhook' }),
        webhook('b', [{ summary: 'only operation' }]),
        webhook('c', [{ summary: 'one' }, { method: 'put', summary: 'two' }]),
      ],
    } as HttpService)

    expect(entries.map(e => e.summary)).toEqual(['webhook', 'only operation', undefined])
  })

  it('marks a webhook as deprecated when every operation is', () => {
    const entries = webhookEntries({
      webhooks: [webhook('a', [{ deprecated: true }]), webhook('b', [{ deprecated: true }, {}])],
    } as HttpService)

    expect(entries.map(e => e.deprecated)).toEqual([true, false])
  })

  it('has no webhooks when the API leaves them out', () => {
    expect(webhookEntries({ name: 'Shop' } as HttpService)).toEqual([])
  })
})

describe('entries of topics, channels and mailboxes', () => {
  const orders = { name: 'shop.orders', summary: 'New orders', tags: [{ name: 'orders', description: 'Everything about orders' }], metrics: { messages_total: 7, message_timestamp: 1 } }

  it('counts the messages of a topic', () => {
    const [entry] = topicEntries({ topics: [orders] } as unknown as KafkaService)

    expect(entry).toEqual({ name: 'shop.orders', summary: 'New orders', tags: orders.tags, count: 7, failed: 0, deprecated: false })
  })

  it('counts the failed messages of a channel', () => {
    const channel = { ...orders, name: '/chat', metrics: { messages_total: 5, messages_error_total: 2, message_timestamp: 1 } }

    const [entry] = channelEntries({ channels: [channel] } as unknown as WebsocketService)

    expect(entry).toMatchObject({ name: '/chat', count: 5, failed: 2 })
  })

  it('has no topics or channels when the API leaves them out', () => {
    expect(topicEntries({} as KafkaService)).toEqual([])
    expect(channelEntries({} as WebsocketService)).toEqual([])
  })

  it('counts the mails of a mailbox and takes its description as summary', () => {
    const service = { mailboxes: [{ name: 'alice@mokapi.io', description: 'Alice', numMessages: 4, username: 'alice', password: 'x' }] } as MailService

    expect(mailboxEntries(service)).toEqual([
      { name: 'alice@mokapi.io', summary: 'Alice', tags: [], count: 4, failed: 0, deprecated: false },
    ])
  })

  it('shows the description of a mailbox as plain text in the summary, not as Markdown', () => {
    const service = {
      mailboxes: [{ name: 'a', description: 'Mail of **Alice**, see [the docs](https://mokapi.io/docs) and `code`.\n\nSecond paragraph', numMessages: 0, username: '', password: '' }],
    } as MailService

    expect(mailboxEntries(service)[0].summary).toBe('Mail of Alice, see the docs and code. Second paragraph')
  })

  it('has no mailbox summary when the description is empty', () => {
    const service = { mailboxes: [{ name: 'a', description: '', numMessages: 0, username: '', password: '' }] } as MailService

    expect(mailboxEntries(service)[0].summary).toBeUndefined()
  })

  it('has no mailboxes when the API leaves them out', () => {
    expect(mailboxEntries({} as MailService)).toEqual([])
  })
})

type Row = { name: string, summary?: string, tags?: Tag[] }

const ordersRow: Row = { name: 'shop.orders', summary: 'New orders', tags: [{ name: 'orders', description: 'Everything about orders' }] }
const paymentsRow: Row = { name: 'shop.payments', summary: 'Payments of the shop', tags: [{ name: 'billing', description: '' }, { name: 'orders', description: '' }] }
const shipmentsRow: Row = { name: 'shipments' }

const describeRow = (row: Row) => ({ name: row.name, summary: row.summary, tags: row.tags ?? [] })
const names = (rows: Row[]) => rows.map(r => r.name)
// the selection is kept per key in a store of the module: every test has a key of its own
let keys = 0
const key = () => `kafka-Service${++keys}`
const useRows = (rows: () => Row[] | undefined, storageKey = key(), tags?: () => TagInfo[]) => useEntryList(rows, describeRow, storageKey, tags)
type TagInfo = { name: string, description?: string }

describe('useEntryList', () => {
  it('lists the tags of all rows once', () => {
    const { allTags } = useRows(() => [ordersRow, paymentsRow, shipmentsRow])

    expect(allTags.value.map(t => t.name)).toEqual(['orders', 'billing'])
  })

  // the API leaves an empty list out of the JSON
  it('takes a row without tags', () => {
    const { allTags, groups, grouping, tags } = useEntryList(() => [{ name: 'a' }, { name: 'b' }], row => row, key())

    grouping.value = 'tag'
    expect(allTags.value).toEqual([])
    expect(groups.value.map(g => g.heading)).toEqual(['Untagged'])
    tags.value = ['x']
    expect(groups.value).toEqual([])
  })

  it('has no tags and no rows for a service without them', () => {
    const { allTags, filter, groups } = useRows(() => undefined)

    expect(allTags.value).toEqual([])
    expect(filter.rows.value).toEqual([])
    expect(groups.value).toEqual([])
  })

  it('shows every row while all tags are selected, sorted by name', () => {
    const { groups } = useRows(() => [shipmentsRow, paymentsRow, ordersRow])

    expect(groups.value).toHaveLength(1)
    expect(names(groups.value[0].rows)).toEqual(['shipments', 'shop.orders', 'shop.payments'])
  })

  it('shows only the rows with a selected tag', () => {
    const { tags, groups } = useRows(() => [ordersRow, paymentsRow, shipmentsRow])

    tags.value = ['billing']

    expect(names(groups.value[0].rows)).toEqual(['shop.payments'])
  })

  it('applies the text filter to what the tag chips leave', () => {
    const { tags, filter, groups } = useRows(() => [ordersRow, paymentsRow, shipmentsRow])
    tags.value = ['orders']

    filter.text.value = 'payments of'

    expect(names(groups.value[0].rows)).toEqual(['shop.payments'])
    filter.text.value = 'shipments'
    expect(filter.noMatch.value).toBe(true)
  })

  it('filters by the name and the summary, in any case', () => {
    const { filter } = useRows(() => [ordersRow, paymentsRow, shipmentsRow])

    filter.text.value = 'NEW ORDERS'
    expect(names(filter.rows.value)).toEqual(['shop.orders'])
    filter.text.value = 'SHIP'
    expect(names(filter.rows.value)).toEqual(['shipments'])
  })

  it('groups by tag with the description of the tag', () => {
    const { grouping, groups } = useRows(() => [ordersRow, paymentsRow, shipmentsRow])

    grouping.value = 'tag'

    expect(groups.value.map(g => g.heading)).toEqual(['billing', 'orders', 'Untagged'])
    expect(groups.value.find(g => g.heading === 'orders')?.description).toBe('Everything about orders')
  })

  it('puts a row with several tags into each of its groups', () => {
    const { grouping, groups } = useRows(() => [ordersRow, paymentsRow])

    grouping.value = 'tag'

    expect(groups.value.map(g => [g.heading, names(g.rows)])).toEqual([
      ['billing', ['shop.payments']],
      ['orders', ['shop.orders', 'shop.payments']],
    ])
  })

  it('takes the tags to offer from outside, when told to', () => {
    const { allTags, groups, grouping } = useRows(
      () => [ordersRow], key(), () => [{ name: 'orders', description: 'From the service' }, { name: 'unused' }],
    )

    grouping.value = 'tag'

    expect(allTags.value.map(t => t.name)).toEqual(['orders', 'unused'])
    expect(groups.value[0].description).toBe('From the service')
  })

  it('keeps the selection of the tags and the grouping per service and protocol', () => {
    const kafka = useRows(() => [ordersRow], 'kafka-Persisted')
    kafka.tags.value = ['orders']
    kafka.grouping.value = 'tag'

    const again = useRows(() => [ordersRow], 'kafka-Persisted')
    const other = useRows(() => [ordersRow], 'mqtt-Persisted')

    expect(again.tags.value).toEqual(['orders'])
    expect(again.grouping.value).toBe('tag')
    expect(other.tags.value).toEqual(['__all'])
    expect(other.grouping.value).toBe('az')
  })

  it('reads the selection that the tables saved before', () => {
    localStorage.setItem('http-Saved-tags', JSON.stringify(['pet']))
    localStorage.setItem('http-Saved-group', JSON.stringify('tag'))

    const { tags, grouping } = useRows(() => [ordersRow], 'http-Saved')

    expect(tags.value).toEqual(['pet'])
    expect(grouping.value).toBe('tag')
    localStorage.clear()
  })

  it('follows rows that change', async () => {
    const rows = ref<Row[]>([ordersRow])
    const { groups } = useRows(() => rows.value)

    rows.value = [ordersRow, shipmentsRow]
    await nextTick()

    expect(names(groups.value[0].rows)).toEqual(['shipments', 'shop.orders'])
  })

  describe('when the tags leave nothing', () => {
    it('is told apart from a text that matches nothing', () => {
      const { tags, filter, noTagMatch } = useRows(() => [ordersRow, shipmentsRow])
      expect(noTagMatch.value).toBe(false)

      filter.text.value = 'zzz'
      expect(filter.noMatch.value).toBe(true)
      expect(noTagMatch.value).toBe(false)

      filter.clear()
      tags.value = []
      expect(noTagMatch.value).toBe(true)
    })

    it('is not the case for a service without rows', () => {
      const { tags, noTagMatch } = useRows(() => [])

      tags.value = []

      expect(noTagMatch.value).toBe(false)
    })

    it('is over after the tags are cleared, the text stays', () => {
      const { tags, filter, noTagMatch, clearTags } = useRows(() => [ordersRow, shipmentsRow])
      tags.value = []
      filter.text.value = 'ship'

      clearTags()

      expect(tags.value).toEqual(['__all'])
      expect(noTagMatch.value).toBe(false)
      expect(filter.text.value).toBe('ship')
    })
  })
})

describe('nameSegments', () => {
  const texts = (name: string) => nameSegments(name).map(s => s.text)

  it('allows a break after a slash and a dot', () => {
    expect(texts('/pet/findByStatus')).toEqual(['/', 'pet/', 'findByStatus'])
    expect(texts('shop.orders.created')).toEqual(['shop.', 'orders.', 'created'])
  })

  it('keeps the text together as it was', () => {
    expect(texts('/user/{username}/orders').join('')).toBe('/user/{username}/orders')
  })

  it('marks the parameters of a template and keeps each in one piece', () => {
    expect(nameSegments('/chats/{roomId}.log')).toEqual([
      { text: '/', param: false },
      { text: 'chats/', param: false },
      { text: '{roomId}', param: true },
      { text: '.', param: false },
      { text: 'log', param: false },
    ])
  })

  it('has one segment for a name without separators', () => {
    expect(nameSegments('orders')).toEqual([{ text: 'orders', param: false }])
  })
})

describe('revealOffset', () => {
  const view = { top: 100, bottom: 300 }

  it('leaves an entry that is in view', () => {
    expect(revealOffset({ top: 150, bottom: 180 }, view)).toBe(0)
  })

  it('scrolls an entry below the view to its middle', () => {
    expect(revealOffset({ top: 400, bottom: 430 }, view)).toBe(215)
  })

  it('scrolls an entry above the view to its middle', () => {
    expect(revealOffset({ top: 20, bottom: 50 }, view)).toBe(-165)
  })

  it('scrolls an entry that is cut off at the edge', () => {
    expect(revealOffset({ top: 280, bottom: 310 }, view)).not.toBe(0)
  })
})
