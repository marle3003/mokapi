import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, RouterLinkStub, type VueWrapper } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import EntryList from './EntryList.vue'
import { useEntryList, type ListEntry } from '@/composables/entry-list'

// the tabs of the dashboard need the router and all views; the list only asks which tab is active
const activeTab = ref<number | null>(4)
vi.mock('@/composables/use-tabs', () => ({ useTabs: () => ({ activeId: activeTab }) }))

const entry = (name: string, extra: Partial<ListEntry> = {}): ListEntry => ({ name, tags: [], failed: 0, count: 0, deprecated: false, ...extra })

const pet = { name: 'pet' }
const store = { name: 'store' }

const petstore = () => [
  entry('/pet', { count: 14, failed: 2, summary: 'Everything about your pets', tags: [pet] }),
  entry('/pet/{petId}', { count: 112, failed: 9, tags: [pet, store] }),
  entry('/store/inventory', { count: 21, tags: [store] }),
  entry('/legacy', { count: 0, deprecated: true }),
]

// the selection of tags and grouping is kept per key in a store of the module: every test has a key of its own
let keys = 0
const mounted: VueWrapper[] = []

function mountList(entries: ListEntry[], props: Record<string, unknown> = {}, kind: 'paths' | 'webhooks' = 'paths') {
  const list = useEntryList(() => entries, row => row, `http-Test${++keys}`)
  const wrapper = mount(EntryList, {
    props: { list, kind, to: (e: ListEntry) => ({ name: 'httpEndpoint', params: { endpoint: [e.name] } }), ...props },
    global: { stubs: { RouterLink: RouterLinkStub } },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  return { wrapper, list }
}

afterEach(() => {
  activeTab.value = 4
  mounted.splice(0).forEach(w => w.unmount())
  vi.restoreAllMocks()
})

const links = (wrapper: VueWrapper) => wrapper.findAll('a.entry-link')
const last = <T,>(items: T[] | undefined) => items?.[items.length - 1]
const nameOf = (link: { text(): string }) => link.text().replace(/\s+/g, ' ')

describe('EntryList', () => {
  describe('entries', () => {
    it('is named by what it lists', () => {
      const { wrapper } = mountList(petstore())

      expect(wrapper.get('section').attributes('aria-label')).toBe('Paths')
      expect(wrapper.get('ul').attributes('aria-label')).toBe('Paths')
    })

    it('shows one line per entry, from A to Z', () => {
      const { wrapper } = mountList(petstore())

      expect(links(wrapper)).toHaveLength(4)
      expect(wrapper.findAll('li')).toHaveLength(4)
      expect(links(wrapper).map(l => l.get('.entry-name').text())).toEqual(['/legacy deprecated', '/pet', '/pet/{petId}', '/store/inventory'])
    })

    it('shows the name, the failures and the count in one link over the whole line', () => {
      const { wrapper } = mountList(petstore())

      const link = links(wrapper)[1]
      expect(nameOf(link)).toBe('/pet 2 failed 14')
      expect(link.get('.entry-failed').text()).toBe('2 failed')
      expect(link.get('.entry-count').text()).toBe('14')
      expect(link.attributes('class')).toContain('entry-link')
    })

    it('links to the route the view gives', () => {
      const { wrapper } = mountList(petstore())

      const target = wrapper.findAllComponents(RouterLinkStub)[1].props('to')
      expect(target).toMatchObject({ name: 'httpEndpoint', params: { endpoint: ['/pet'] } })
    })

    it('stays in the dashboard tab of the click, whatever other tab shows the entry', () => {
      const { wrapper } = mountList(petstore())

      const target = wrapper.findAllComponents(RouterLinkStub)[1].props('to')
      expect(target).toEqual({ name: 'httpEndpoint', params: { endpoint: ['/pet'] }, state: { dashboardTab: 4 } })
    })

    it('names no tab while none is active', () => {
      activeTab.value = null
      const { wrapper } = mountList(petstore())

      expect(wrapper.findAllComponents(RouterLinkStub)[1].props('to')).toEqual({ name: 'httpEndpoint', params: { endpoint: ['/pet'] } })
    })

    it('shows no failures for an entry without any, and mutes a count of zero', () => {
      const { wrapper } = mountList(petstore())

      const legacy = links(wrapper)[0]
      expect(legacy.find('.entry-failed').exists()).toBe(false)
      expect(legacy.get('.entry-count').classes()).toContain('entry-count-zero')
      expect(links(wrapper)[1].get('.entry-count').classes()).not.toContain('entry-count-zero')
    })

    it('shows no count for an entry that has none', () => {
      const { wrapper } = mountList([entry('newPet', { count: undefined })], {}, 'webhooks')

      expect(links(wrapper)[0].find('.entry-count').exists()).toBe(false)
      expect(nameOf(links(wrapper)[0])).toBe('newPet')
    })

    it('has no method badges', () => {
      const { wrapper } = mountList(petstore())

      expect(wrapper.find('.badge').exists()).toBe(false)
    })

    it('breaks a long name after a slash and a dot, and never cuts it off', () => {
      const { wrapper } = mountList([entry('/pet/findByStatus'), entry('shop.orders.created')])

      const [paths, topic] = wrapper.findAll('.entry-name')
      const withBreaks = (name: Element) => [...name.childNodes].filter(n => n.nodeType !== Node.COMMENT_NODE).map(n => n.nodeName === 'WBR' ? '|' : n.textContent).join('')
      expect(withBreaks(paths.element)).toBe('/|pet/|findByStatus')
      expect(withBreaks(topic.element)).toBe('shop.|orders.|created')
      expect(paths.text()).toBe('/pet/findByStatus')
    })

    it('shows the parameters of a template in color', () => {
      const { wrapper } = mountList([entry('/chats/{roomId}')])

      expect(wrapper.findAll('.entry-name .param').map(p => p.text())).toEqual(['{roomId}'])
    })

    it('says in the tooltip what the entry is', () => {
      const { wrapper } = mountList(petstore())

      expect(wrapper.findAll('li')[1].attributes('title')).toBe('Everything about your pets')
      expect(wrapper.findAll('li')[0].attributes('title')).toBeUndefined()
    })

    it('strikes through a deprecated entry, and says so to screen readers', () => {
      const { wrapper } = mountList(petstore())

      const name = links(wrapper)[0].get('.entry-name')
      expect(name.classes()).toContain('deprecated')
      expect(name.get('.visually-hidden').text()).toBe('deprecated')
      expect(links(wrapper)[1].find('.visually-hidden').exists()).toBe(false)
    })

    it('shows many entries', () => {
      const many = Array.from({ length: 500 }, (_, i) => entry(`/service/with/a/long/path/${String(i).padStart(3, '0')}`))

      const { wrapper } = mountList(many)

      expect(links(wrapper)).toHaveLength(500)
      expect(links(wrapper)[499].text()).toContain('499')
    })
  })

  describe('selected entry', () => {
    it('is marked with aria-current and a class', () => {
      const { wrapper } = mountList(petstore(), { current: '/pet' })

      const current = wrapper.findAll('[aria-current]')
      expect(current).toHaveLength(1)
      expect(current[0].text()).toContain('/pet')
      expect(current[0].attributes('aria-current')).toBe('page')
      expect(wrapper.findAll('li.current')).toHaveLength(1)
    })

    it('marks nothing without a selection or for an entry that is not in the list', () => {
      expect(mountList(petstore()).wrapper.find('[aria-current]').exists()).toBe(false)
      expect(mountList(petstore(), { current: '/unknown' }).wrapper.find('[aria-current]').exists()).toBe(false)
    })

    it('is marked in each group it is in', async () => {
      const { wrapper, list } = mountList(petstore(), { current: '/pet/{petId}' })

      list.grouping.value = 'tag'
      await nextTick()

      expect(wrapper.findAll('h3').map(h => h.text())).toEqual(['pet', 'store', 'Untagged'])
      const current = wrapper.findAll('[aria-current]')
      expect(current).toHaveLength(2)
      expect(wrapper.findAll('ul').map(ul => ul.findAll('[aria-current]').length)).toEqual([1, 1, 0])
    })
  })

  describe('groups', () => {
    it('shows a heading and a list per tag, named by the tag', async () => {
      const { wrapper, list } = mountList(petstore())

      list.grouping.value = 'tag'
      await nextTick()

      expect(wrapper.findAll('ul').map(ul => ul.attributes('aria-label'))).toEqual(['pet', 'store', 'Untagged'])
    })

    it('has no heading without grouping', () => {
      const { wrapper } = mountList(petstore())

      expect(wrapper.find('h3').exists()).toBe(false)
    })
  })

  describe('toolbar', () => {
    it('has the text filter, the tags and the switch', () => {
      const { wrapper } = mountList(petstore())

      expect(wrapper.get('input[type="search"]').attributes('aria-label')).toBe('Filter paths')
      expect(wrapper.findAll('button').map(b => b.text())).toEqual(['Tags', 'A-Z', 'By tag'])
    })

    it('has only the text filter for a list without tags', () => {
      const { wrapper } = mountList([entry('newPet')], {}, 'webhooks')

      expect(wrapper.get('input[type="search"]').attributes('aria-label')).toBe('Filter webhooks')
      expect(wrapper.findAll('button')).toHaveLength(0)
    })

    it('filters while the user types', async () => {
      const { wrapper } = mountList(petstore())

      await wrapper.get('input[type="search"]').setValue('STORE')

      expect(links(wrapper).map(l => l.get('.entry-name').text())).toEqual(['/store/inventory'])
    })

    it('shows the tag filter as a chip', async () => {
      const { wrapper, list } = mountList(petstore())

      list.tags.value = ['store']
      await nextTick()

      expect(wrapper.get('.tag-chip').text()).toContain('Tags: store')
      expect(links(wrapper).map(l => l.get('.entry-name').text())).toEqual(['/pet/{petId}', '/store/inventory'])
    })
  })

  describe('states', () => {
    it('says so when the service has no entries, without a toolbar', () => {
      const { wrapper } = mountList([])

      expect(wrapper.get('h3').text()).toBe('No paths')
      expect(wrapper.text()).toContain('The specification of this service defines no paths.')
      expect(wrapper.find('input').exists()).toBe(false)
    })

    it('has an empty message for each kind', () => {
      const texts = (['paths', 'webhooks', 'topics', 'channels', 'mailboxes'] as const).map(kind => {
        const { wrapper } = mountList([], {}, kind as 'paths')
        return wrapper.get('h3').text()
      })

      expect(texts).toEqual(['No paths', 'No webhooks', 'No topics', 'No channels', 'No mailboxes'])
    })

    it('says that nothing matches the text, and keeps the filter to correct it', async () => {
      const { wrapper } = mountList(petstore())

      await wrapper.get('input[type="search"]').setValue('zzz')

      expect(wrapper.get('h3').text()).toBe('No match for "zzz"')
      expect(links(wrapper)).toHaveLength(0)
      expect(wrapper.find('input[type="search"]').exists()).toBe(true)
    })

    it('brings the entries back with Clear filter', async () => {
      const { wrapper, list } = mountList(petstore())
      await wrapper.get('input[type="search"]').setValue('zzz')

      await wrapper.findAll('button').find(b => b.text() === 'Clear filter')!.trigger('click')

      expect(list.filter.text.value).toBe('')
      expect(links(wrapper)).toHaveLength(4)
    })

    it('says so when no tag is selected', async () => {
      const { wrapper, list } = mountList(petstore())

      list.tags.value = []
      await nextTick()

      expect(wrapper.get('h3').text()).toBe('No match for the selected tags')
      expect(links(wrapper)).toHaveLength(0)
    })

    it('selects all tags again with Clear filter', async () => {
      const { wrapper, list } = mountList(petstore())
      list.tags.value = []
      await nextTick()

      await wrapper.findAll('button').find(b => b.text() === 'Clear filter')!.trigger('click')

      expect(list.tags.value).toEqual(['__all'])
      expect(links(wrapper)).toHaveLength(4)
    })
  })

  describe('keyboard', () => {
    const press = (target: Element, key: string, init: KeyboardEventInit = {}) => {
      const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init })
      target.dispatchEvent(event)
      return event
    }

    it('has one stop for the Tab key: the selected entry, otherwise the first', () => {
      const first = mountList(petstore())
      expect(links(first.wrapper).map(l => l.attributes('tabindex'))).toEqual(['0', '-1', '-1', '-1'])

      const selected = mountList(petstore(), { current: '/store/inventory' })
      expect(links(selected.wrapper).map(l => l.attributes('tabindex'))).toEqual(['-1', '-1', '-1', '0'])
    })

    it('moves the focus down and up', () => {
      const { wrapper } = mountList(petstore())
      const all = links(wrapper).map(l => l.element as HTMLElement)
      all[1].focus()

      press(all[1], 'ArrowDown')
      expect(document.activeElement).toBe(all[2])
      press(all[2], 'ArrowUp')
      press(all[1], 'ArrowUp')
      expect(document.activeElement).toBe(all[0])
    })

    it('stops at both ends', () => {
      const { wrapper } = mountList(petstore())
      const all = links(wrapper).map(l => l.element as HTMLElement)

      all[0].focus()
      press(all[0], 'ArrowUp')
      expect(document.activeElement).toBe(all[0])

      all[3].focus()
      press(all[3], 'ArrowDown')
      expect(document.activeElement).toBe(all[3])
    })

    it('prevents the default of an arrow key, also at the end, so that a log beside it stays', () => {
      const { wrapper } = mountList(petstore())
      const all = links(wrapper).map(l => l.element as HTMLElement)

      expect(press(all[3], 'ArrowDown').defaultPrevented).toBe(true)
      expect(press(all[0], 'ArrowUp').defaultPrevented).toBe(true)
    })

    it('opens the entry with Enter, and leaves Ctrl+Enter to the browser', () => {
      const { wrapper } = mountList(petstore())
      const target = links(wrapper)[1].element as HTMLElement
      const click = vi.fn()
      target.addEventListener('click', click)

      press(target, 'Enter', { ctrlKey: true })
      expect(click).not.toHaveBeenCalled()

      press(target, 'Enter')
      expect(click).toHaveBeenCalledTimes(1)
    })

    it('does not take the keys of the text filter', async () => {
      const { wrapper } = mountList(petstore())
      const input = wrapper.get('input[type="search"]').element

      const event = press(input, 'ArrowDown')

      expect(event.defaultPrevented).toBe(false)
    })
  })

  describe('scroll position and focus, kept by the owner', () => {
    function scrollable(wrapper: VueWrapper) {
      const scroller = wrapper.get('.entry-scroll').element as HTMLElement
      let top = 0
      Object.defineProperty(scroller, 'scrollTop', { get: () => top, set: (v: number) => { top = v }, configurable: true })
      return scroller
    }

    it('tells the owner how far the list is scrolled', async () => {
      const { wrapper } = mountList(petstore())
      const scroller = scrollable(wrapper)

      scroller.scrollTop = 120
      await wrapper.get('.entry-scroll').trigger('scroll')

      expect(last(wrapper.emitted('update:scrollTop'))).toEqual([120])
    })

    it('scrolls to the position the owner has when it appears', () => {
      const top = vi.spyOn(HTMLElement.prototype, 'scrollTop', 'set')

      mountList(petstore(), { scrollTop: 80 })

      expect(top).toHaveBeenCalledWith(80)
    })

    // the scroll area is 100 to 300 px high, the selected entry lies at `top`
    function selectedEntryAt(top: number) {
      vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
        const rect = this.classList.contains('entry-scroll') ? { top: 100, bottom: 300 }
          : this.hasAttribute('aria-current') ? { top, bottom: top + 30 } : { top: 0, bottom: 0 }
        return rect as DOMRect
      })
    }

    it('scrolls to the selected entry when it opens without a position, as after a link to it', () => {
      selectedEntryAt(400)
      const top = vi.spyOn(HTMLElement.prototype, 'scrollTop', 'set')

      mountList(petstore(), { current: '/store/inventory' })

      expect(top).toHaveBeenCalledWith(215)
    })

    it('keeps the position of the owner, also when the selected entry is out of view', () => {
      selectedEntryAt(400)
      const top = vi.spyOn(HTMLElement.prototype, 'scrollTop', 'set')

      mountList(petstore(), { current: '/store/inventory', scrollTop: 80 })

      expect(top).toHaveBeenCalledWith(80)
      expect(top).not.toHaveBeenCalledWith(215)
    })

    it('scrolls to another selected entry that is out of view, as after Back', async () => {
      const { wrapper } = mountList(petstore(), { current: '/pet' })
      const scroller = scrollable(wrapper)
      selectedEntryAt(400)

      await wrapper.setProps({ current: '/store/inventory' })

      expect(scroller.scrollTop).toBe(215)
    })

    it('tells the owner which entry has the focus', async () => {
      const { wrapper } = mountList(petstore())

      await links(wrapper)[2].trigger('focus')

      expect(last(wrapper.emitted('update:focused'))).toEqual(['/pet/{petId}'])
    })

    it('forgets the focus when it moves to something outside of the list', async () => {
      const { wrapper } = mountList(petstore(), { focused: '/pet' })
      const outside = document.createElement('button')
      document.body.append(outside)

      await wrapper.get('.entry-scroll').trigger('focusout', { relatedTarget: outside })

      expect(last(wrapper.emitted('update:focused'))).toEqual([undefined])
      outside.remove()
    })

    it('keeps the focus when the list is just removed, the owner puts it back', async () => {
      const { wrapper } = mountList(petstore(), { focused: '/pet' })

      await wrapper.get('.entry-scroll').trigger('focusout', { relatedTarget: null })

      expect(wrapper.emitted('update:focused')).toBeUndefined()
    })

    it('keeps the focus on an entry that moves to another entry of the list', async () => {
      const { wrapper } = mountList(petstore(), { focused: '/pet' })

      await wrapper.get('.entry-scroll').trigger('focusout', { relatedTarget: links(wrapper)[2].element })

      expect(wrapper.emitted('update:focused')).toBeUndefined()
    })

    it('puts the focus on the entry the owner remembers when it appears', () => {
      const { wrapper } = mountList(petstore(), { focused: '/pet/{petId}' })

      expect(document.activeElement).toBe(links(wrapper)[2].element)
    })

    it('gives the focus to the stop of the Tab key on request', () => {
      const { wrapper } = mountList(petstore(), { current: '/store/inventory' })

      ;(wrapper.vm as unknown as { focus(): void }).focus()

      expect(document.activeElement).toBe(links(wrapper)[3].element)
    })

    it('scrolls the selected entry into view when asked', () => {
      const { wrapper } = mountList(petstore(), { current: '/store/inventory' })
      const scroller = scrollable(wrapper)
      scroller.getBoundingClientRect = () => ({ top: 100, bottom: 300 }) as DOMRect
      links(wrapper)[3].element.getBoundingClientRect = () => ({ top: 400, bottom: 430 }) as DOMRect

      ;(wrapper.vm as unknown as { revealCurrent(): void }).revealCurrent()

      expect(scroller.scrollTop).toBe(215)
    })

    it('leaves the list alone when the selected entry is in view in one of its groups', async () => {
      const { wrapper, list } = mountList(petstore(), { current: '/pet/{petId}' })
      list.grouping.value = 'tag'
      await nextTick()
      const scroller = scrollable(wrapper)
      scroller.getBoundingClientRect = () => ({ top: 100, bottom: 300 }) as DOMRect
      const [first, second] = links(wrapper).filter(l => l.attributes('aria-current') === 'page')
      first.element.getBoundingClientRect = () => ({ top: -400, bottom: -370 }) as DOMRect
      second.element.getBoundingClientRect = () => ({ top: 200, bottom: 230 }) as DOMRect

      ;(wrapper.vm as unknown as { revealCurrent(): void }).revealCurrent()

      expect(scroller.scrollTop).toBe(0)
    })

    it('leaves the list alone when the selected entry is in view, or there is none', () => {
      const { wrapper } = mountList(petstore())
      const scroller = scrollable(wrapper)

      ;(wrapper.vm as unknown as { revealCurrent(): void }).revealCurrent()

      expect(scroller.scrollTop).toBe(0)
    })
  })
})
