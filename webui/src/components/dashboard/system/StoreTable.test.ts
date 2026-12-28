import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { api, KB, memory, store, unnamedStore, without } from '@/test-support/system-dashboard-api'
import { text } from '@/test-support/dom-queries'
import { storeEntries, type StoreNoun } from '@/composables/system-memory'
import StoreTable from './StoreTable.vue'

const mounted: VueWrapper[] = []

function mountTable(groups: EventStoreGroup[], noun: StoreNoun = 'path') {
  const { apis, withoutApi } = storeEntries(memory(groups))
  const wrapper = mount(StoreTable, { props: { entry: [...apis, ...withoutApi][0], noun } })
  mounted.push(wrapper)
  const rows = () => wrapper.findAll('tbody tr').map(row => row.findAll('td').map(td => text(td.element)))
  return { wrapper, rows, heading: () => wrapper.get('h3').text(), columns: () => wrapper.findAll('th').map(th => th.text()) }
}

// `count` paths with events, the first one the largest
const paths = (count: number) => Array.from({ length: count }, (_, i) => store(KB, 100 - i, 500, 'path', `/p${String(i).padStart(2, '0')}`))

afterEach(() => mounted.splice(0).forEach(w => w.unmount()))

describe('StoreTable', () => {
  it('lists the stores with events largest first, with events, maximum, size and size when full', () => {
    const { rows, columns, heading } = mountTable([api('http', 'Orders', [store(KB, 2, 500, 'path', '/small'), store(KB, 100, 500, 'path', '/large')])])

    expect(heading()).toBe('Paths')
    expect(columns()).toEqual(['Path or webhook', 'Events', 'Maximum', 'Size', 'When full'])
    expect(rows()).toEqual([
      ['/large 100 of 500 events', '100', '500', '100 KB', '500 KB'],
      ['/small 2 of 500 events', '2', '500', '2 KB', '500 KB'],
    ])
  })

  it.each([
    ['kafka', 'topic', 'Topics', 'Topic'],
    ['websocket', 'channel', 'Channels', 'Channel'],
  ] as const)('names the stores of a %s API a %s', (type, noun, heading, column) => {
    const table = mountTable([api(type, 'X', [store(KB, 1, 10, 'topic', 'a')])], noun)

    expect(table.heading()).toBe(heading)
    expect(table.columns()[0]).toBe(column)
  })

  it('says a webhook and the messages of a stream, which are a row of their own with their own maximum', () => {
    const { rows } = mountTable([api('http', 'Orders', [store(KB, 5, 500, 'path', '/events'), store(KB, 3, 1000, 'stream', '/events'), store(KB, 2, 500, 'webhook', 'newOrder')])])

    expect(rows().map(row => row[0])).toEqual(['/events 5 of 500 events', '/events stream messages 3 of 1,000 events', 'newOrder webhook 2 of 500 events'])
    expect(rows()[1].slice(1, 3)).toEqual(['3', '1,000'])
  })

  it('names the events of an API that belong to no path, and the mails of a mail server', () => {
    expect(mountTable([api('http', 'Orders', [unnamedStore(KB, 1, 500)])]).rows()[0][0]).toMatch(/^Requests without a path/)
    expect(mountTable([api('mail', 'Mails', [unnamedStore(KB, 1, 500)])]).rows()[0][0]).toMatch(/^Mails/)
    expect(mountTable([api('ldap', 'Directory', [unnamedStore(KB, 1, 500)])]).rows()[0][0]).toMatch(/^Events/)
  })

  it('writes the numbers with a separator and in the unit that fits', () => {
    const { rows } = mountTable([api('http', 'Orders', [store(KB, 1500, 5000, 'path', '/big')])])

    expect(rows()[0].slice(1)).toEqual(['1,500', '5,000', '1.5 MB', '4.9 MB'])
  })

  describe('more than 20 stores with events', () => {
    it('shows the 20 largest and offers the rest', async () => {
      const { rows, wrapper } = mountTable([api('http', 'Orders', paths(25))])

      expect(rows()).toHaveLength(20)
      expect(rows()[19][0]).toMatch(/^\/p19/)
      expect(wrapper.get('.system-more button').text()).toBe('Show all 25')

      await wrapper.get('.system-more button').trigger('click')

      expect(rows()).toHaveLength(25)
      expect(wrapper.find('.system-more').exists()).toBe(false)
    })

    it('shows exactly 20 without a button to show more', () => {
      const { rows, wrapper } = mountTable([api('http', 'Orders', paths(20))])

      expect(rows()).toHaveLength(20)
      expect(wrapper.find('.system-more').exists()).toBe(false)
    })
  })

  describe('stores without events', () => {
    const groups = () => [api('http', 'Orders', [store(KB, 5, 500, 'path', '/used'), ...['/b', '/a', '/c', '/d', '/e', '/f'].map(name => store(0, 0, 500, 'path', name)), store(0, 0, 1000, 'stream', '/stream')])]

    it('are one line with their number, without the stream that has no messages, and not rows of the table', () => {
      const { wrapper, rows } = mountTable(groups())

      const button = wrapper.get('.system-empty-stores button')
      expect(button.text()).toBe('6 paths without events')
      expect(button.attributes('aria-expanded')).toBe('false')
      expect(rows()).toHaveLength(1)
      expect(wrapper.find('.system-empty-stores ul').exists()).toBe(false)
    })

    it('open to the names by name', async () => {
      const { wrapper } = mountTable(groups())

      await wrapper.get('.system-empty-stores button').trigger('click')

      expect(wrapper.get('.system-empty-stores button').attributes('aria-expanded')).toBe('true')
      expect(wrapper.findAll('.system-empty-stores li').map(li => li.text())).toEqual(['/a', '/b', '/c', '/d', '/e', '/f'])

      await wrapper.get('.system-empty-stores button').trigger('click')
      expect(wrapper.find('.system-empty-stores ul').exists()).toBe(false)
    })

    it('say one path in the singular', () => {
      const { wrapper } = mountTable([api('http', 'Orders', [store(KB, 5, 500, 'path', '/used'), store(0, 0, 500, 'path', '/a')])])

      expect(wrapper.get('.system-empty-stores button').text()).toBe('1 path without events')
    })

    it('leave out the store of requests without a path, it is no path', async () => {
      const { wrapper } = mountTable([api('http', 'Orders', [store(KB, 5, 500, 'path', '/used'), store(0, 0, 500, 'path', '/a'), store(0, 0, 500, 'none', undefined)])])

      expect(wrapper.get('.system-empty-stores button').text()).toBe('1 path without events')
      await wrapper.get('.system-empty-stores button').trigger('click')
      expect(wrapper.findAll('.system-empty-stores li').map(li => li.text())).toEqual(['/a'])
    })

    it('say paths or webhooks if both are there, and webhooks if only they are', () => {
      const used = store(KB, 5, 500, 'path', '/used')
      const mixed = mountTable([api('http', 'Orders', [used, store(0, 0, 500, 'path', '/a'), store(0, 0, 500, 'webhook', 'hook')])])
      const hooks = mountTable([api('http', 'Orders', [used, store(0, 0, 500, 'webhook', 'one'), store(0, 0, 500, 'webhook', 'two')])])
      const hook = mountTable([api('http', 'Orders', [used, store(0, 0, 500, 'webhook', 'one')])])

      expect(mixed.wrapper.get('.system-empty-stores button').text()).toBe('2 paths or webhooks without events')
      expect(hooks.wrapper.get('.system-empty-stores button').text()).toBe('2 webhooks without events')
      expect(hook.wrapper.get('.system-empty-stores button').text()).toBe('1 webhook without events')
    })

    it('are all there is for an API without events, below a note, with no table', () => {
      const { wrapper } = mountTable([api('http', 'Orders', [store(0, 0, 500, 'path', '/a'), store(0, 0, 500, 'path', '/b')])])

      expect(wrapper.find('table').exists()).toBe(false)
      expect(text(wrapper.get('.system-note').element)).toBe('No events yet, so the size when full is unknown.')
      expect(wrapper.get('.system-empty-stores button').text()).toBe('2 paths without events')
    })

    it('are not mentioned if there is none', () => {
      expect(mountTable([api('http', 'Orders', paths(3))]).wrapper.find('.system-empty-stores').exists()).toBe(false)
    })
  })

  it('has the stores of all jobs in one table, one row per job', () => {
    const { rows, heading, columns } = mountTable([
      without('job', [store(KB, 3, 500, 'job', 'stock sync')], 'stock sync'),
      without('job', [store(KB, 9, 500, 'job', 'nightly report')], 'nightly report'),
    ], 'job')

    expect(heading()).toBe('Jobs')
    expect(columns()[0]).toBe('Job')
    expect(rows().map(row => row[0])).toEqual(['nightly report 9 of 500 events', 'stock sync 3 of 500 events'])
  })

  it('has the events and the maximum below the name for a narrow table, which the container query then shows', () => {
    const { wrapper } = mountTable([api('http', 'Orders', [store(KB, 5, 500, 'path', '/a')])])

    expect(wrapper.get('.system-events-below').text()).toBe('5 of 500 events')
    expect(wrapper.findAll('.col-events').map(cell => cell.text())).toEqual(['Events', 'Maximum', '5', '500'])
  })
})
