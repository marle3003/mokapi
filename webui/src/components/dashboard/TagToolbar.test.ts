import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import TagToolbar from './TagToolbar.vue'

const pet = { name: 'pet', description: 'Everything about your pets' }
const store = { name: 'store' }

function mountToolbar(tags: { name: string, description?: string }[], props: Record<string, unknown> = {}, slots: Record<string, string> = {}) {
    return mount(TagToolbar, {
        props: { tags, noun: 'topics', selected: ['__all'], grouping: 'az', ...props },
        slots,
    })
}

describe('TagToolbar visibility', () => {
    it('renders nothing without tags', () => {
        const toolbar = mountToolbar([])

        expect(toolbar.find('fieldset').exists()).toBe(false)
        expect(toolbar.find('[role="group"]').exists()).toBe(false)
    })

    it('shows only the switch with one tag', () => {
        const toolbar = mountToolbar([pet])

        expect(toolbar.find('fieldset').exists()).toBe(false)
        expect(toolbar.find('[aria-label="Group rows"]').exists()).toBe(true)
    })

    it('shows filter and switch with two tags', () => {
        const toolbar = mountToolbar([pet, store])

        expect(toolbar.find('fieldset').exists()).toBe(true)
        expect(toolbar.find('[aria-label="Group rows"]').exists()).toBe(true)
    })
})

describe('TagToolbar filter', () => {
    it('names the list in legend and help text and uses straight quotes', () => {
        const toolbar = mountToolbar([pet, store], { noun: 'paths' })

        expect(toolbar.get('legend').text()).toBe('Filter paths by tags')
        expect(toolbar.get('#tag-help').text()).toBe('Select one or more tags to filter the paths. Selecting "All" enables all tags.')
    })

    it('points aria-describedby of the fieldset to the help text', () => {
        const toolbar = mountToolbar([pet, store])

        expect(toolbar.get('fieldset').attributes('aria-describedby')).toBe('tag-help')
        expect(toolbar.find('#tag-help').exists()).toBe(true)
    })

    it('shows the description of a tag as title and hidden text', () => {
        const toolbar = mountToolbar([pet, store])

        const withDescription = toolbar.get('#tag-list .form-check:nth-child(1)')
        expect(withDescription.attributes('title')).toBe('Everything about your pets')
        expect(withDescription.get('#desc-pet').text()).toBe('Everything about your pets')
        expect(toolbar.get('input[id="pet"]').attributes('aria-describedby')).toBe('desc-pet')

        expect(toolbar.find('#desc-store').exists()).toBe(false)
        expect(toolbar.get('input[id="store"]').attributes('aria-describedby')).toBeUndefined()
    })

    it('checks every box while all tags are selected', () => {
        const toolbar = mountToolbar([pet, store])

        for (const id of ['all', 'pet', 'store']) {
            expect((toolbar.get(`input[id="${id}"]`).element as HTMLInputElement).checked).toBe(true)
        }
    })

    it('checks only the selected tags', () => {
        const toolbar = mountToolbar([pet, store], { selected: ['pet'] })

        expect((toolbar.get('input[id="all"]').element as HTMLInputElement).checked).toBe(false)
        expect((toolbar.get('input[id="pet"]').element as HTMLInputElement).checked).toBe(true)
        expect((toolbar.get('input[id="store"]').element as HTMLInputElement).checked).toBe(false)
    })

    it('emits the new selection when a tag is unchecked', async () => {
        const toolbar = mountToolbar([pet, store])

        await toolbar.get('input[id="store"]').trigger('change')

        expect(toolbar.emitted('update:selected')).toEqual([[['pet']]])
    })

    it('emits "All" when the All box is checked', async () => {
        const toolbar = mountToolbar([pet, store], { selected: ['pet'] })

        await toolbar.get('input[id="all"]').trigger('change')

        expect(toolbar.emitted('update:selected')).toEqual([[['__all']]])
    })
})

describe('TagToolbar switch', () => {
    it('follows the grouping with aria-pressed', () => {
        const toolbar = mountToolbar([pet], { grouping: 'tag' })

        const [az, byTag] = toolbar.findAll('button')
        expect(az.attributes('aria-pressed')).toBe('false')
        expect(byTag.attributes('aria-pressed')).toBe('true')
    })

    it('emits the chosen grouping', async () => {
        const toolbar = mountToolbar([pet])

        await toolbar.findAll('button')[1].trigger('click')

        expect(toolbar.emitted('update:grouping')).toEqual([['tag']])
    })
})

describe('TagToolbar filter slot', () => {
    const filter = { filter: '<input type="search" aria-label="Filter topics">' }

    it('shows the text filter without tags, and no switch that would have nothing to group', () => {
        const toolbar = mountToolbar([], {}, filter)

        expect(toolbar.find('input[type="search"]').exists()).toBe(true)
        expect(toolbar.find('fieldset').exists()).toBe(false)
        expect(toolbar.find('[aria-label="Group rows"]').exists()).toBe(false)
    })

    it('puts text filter, tag filter and switch in one row, the text filter first', () => {
        const toolbar = mountToolbar([pet, store], {}, filter)

        const row = toolbar.element
        expect([...row.children].map(child => child.tagName)).toEqual(['INPUT', 'FIELDSET', 'DIV'])
        expect(row.querySelector('[aria-label="Group rows"]')?.parentElement).toBe(row)
    })
})

describe('TagToolbar as menu', () => {
  const filter = { filter: '<input type="search" aria-label="Filter topics">' }
  const menu = (tags = [pet, store], props: Record<string, unknown> = {}) => mountToolbar(tags, { menu: true, ...props }, filter)
  const tagsButton = (toolbar: ReturnType<typeof menu>) => toolbar.findAll('button').find(b => b.text().startsWith('Tags'))!

  it('has a Tags button instead of the checkboxes', () => {
    const toolbar = menu()

    expect(tagsButton(toolbar).attributes('aria-expanded')).toBe('false')
    expect(toolbar.find('fieldset').exists()).toBe(false)
  })

  it('puts text filter, Tags and the switch in one row, in this order', () => {
    const toolbar = menu()

    const row = toolbar.get('.tag-toolbar-row').element
    expect([...row.children].map(child => child.tagName)).toEqual(['INPUT', 'DIV', 'DIV'])
    expect(row.children[1].contains(tagsButton(toolbar).element)).toBe(true)
    expect(row.children[2].getAttribute('aria-label')).toBe('Group rows')
  })

  it('has no Tags button with fewer than two tags, but the switch', () => {
    const one = menu([pet])

    expect(one.findAll('button').some(b => b.text().startsWith('Tags'))).toBe(false)
    expect(one.find('[aria-label="Group rows"]').exists()).toBe(true)
    expect(menu([]).find('[aria-label="Group rows"]').exists()).toBe(false)
  })

  it('opens and closes the checkboxes with the button', async () => {
    const toolbar = menu()

    await tagsButton(toolbar).trigger('click')
    expect(tagsButton(toolbar).attributes('aria-expanded')).toBe('true')
    expect(toolbar.get('fieldset legend').text()).toBe('Filter topics by tags')
    expect(toolbar.findAll('fieldset input').map(i => i.attributes('id'))).toEqual(['all', 'pet', 'store'])

    await tagsButton(toolbar).trigger('click')
    expect(toolbar.find('fieldset').exists()).toBe(false)
  })

  it('closes the checkboxes with Escape and gives the focus back to the button', async () => {
    const toolbar = mount(TagToolbar, { props: { tags: [pet, store], noun: 'topics', selected: ['__all'], grouping: 'az', menu: true }, attachTo: document.body })
    await tagsButton(toolbar).trigger('click')

    await toolbar.get('fieldset').trigger('keydown', { key: 'Escape' })

    expect(toolbar.find('fieldset').exists()).toBe(false)
    expect(document.activeElement).toBe(tagsButton(toolbar).element)
    toolbar.unmount()
  })

  it('closes the checkboxes with Escape while the focus is on the button', async () => {
    const toolbar = mount(TagToolbar, { props: { tags: [pet, store], noun: 'topics', selected: ['__all'], grouping: 'az', menu: true }, attachTo: document.body })
    await tagsButton(toolbar).trigger('click')

    await tagsButton(toolbar).trigger('keydown', { key: 'Escape' })

    expect(toolbar.find('fieldset').exists()).toBe(false)
    toolbar.unmount()
  })

  it('closes the checkboxes with a click outside of the menu, but not with one inside', async () => {
    const toolbar = mount(TagToolbar, { props: { tags: [pet, store], noun: 'topics', selected: ['__all'], grouping: 'az', menu: true }, attachTo: document.body })
    await tagsButton(toolbar).trigger('click')

    await toolbar.get('fieldset legend').trigger('pointerdown')
    expect(toolbar.find('fieldset').exists()).toBe(true)

    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await toolbar.vm.$nextTick()

    expect(toolbar.find('fieldset').exists()).toBe(false)
    expect(tagsButton(toolbar).attributes('aria-expanded')).toBe('false')
    toolbar.unmount()
  })

  it('emits the selection of a checkbox', async () => {
    const toolbar = menu()
    await tagsButton(toolbar).trigger('click')

    await toolbar.get('input[id="store"]').trigger('change')

    expect(toolbar.emitted('update:selected')).toEqual([[['pet']]])
  })

  describe('chip', () => {
    it('is not there while all tags are selected', () => {
      expect(menu().find('.tag-chip').exists()).toBe(false)
    })

    it('names the selected tags, and the × selects all again', async () => {
      const toolbar = menu([pet, store], { selected: ['pet'] })

      expect(toolbar.get('.tag-chip').text()).toContain('Tags: pet')
      const remove = toolbar.get('.tag-chip button')
      expect(remove.attributes('aria-label')).toBe('Remove the tag filter')
      await remove.trigger('click')

      expect(toolbar.emitted('update:selected')).toEqual([[['__all']]])
    })

    it('lists several tags with a comma', () => {
      const toolbar = menu([pet, store, { name: 'user' }], { selected: ['pet', 'user'] })

      expect(toolbar.get('.tag-chip').text()).toContain('Tags: pet, user')
    })

    it('says none when every tag is deselected', () => {
      const toolbar = menu([pet, store], { selected: [] })

      expect(toolbar.get('.tag-chip').text()).toContain('Tags: none')
    })

    it('is not part of the table version', () => {
      expect(mountToolbar([pet, store], { selected: ['pet'] }).find('.tag-chip').exists()).toBe(false)
    })
  })
})
