import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { removeToolbarItem, useToolbarItem } from '@/composables/toolbar-items'

const route = reactive<{ query: Record<string, string> }>({ query: {} })

vi.mock('@/router', () => ({ useRoute: () => route }))

import ExportMenu from './ExportMenu.vue'

let itemIds: number[] = []

// what the view of a service registers
function addItems(onClick = vi.fn()) {
    itemIds = useToolbarItem(
        { label: 'OpenAPI specification', icon: 'bi-filetype-json', onClick },
        { label: 'Bruno collection', icon: 'bi-box-arrow-down', onClick },
    )
    return onClick
}

const mountMenu = () => mount(ExportMenu, { attachTo: document.body })

afterEach(() => {
    itemIds.forEach(removeToolbarItem)
    itemIds = []
    route.query = {}
    document.body.innerHTML = ''
})

describe('ExportMenu', () => {
    it('shows nothing for a service without export entries', () => {
        const wrapper = mountMenu()

        expect(wrapper.find('button').exists()).toBe(false)
        expect(wrapper.find('.dropdown').exists()).toBe(false)
    })

    it('shows a labeled Export button with an icon', () => {
        addItems()
        const button = mountMenu().find('button.dropdown-toggle')

        expect(button.text()).toBe('Export')
        expect(button.find('i.bi-box-arrow-up').attributes('aria-hidden')).toBe('true')
    })

    it('lists the item labels as menu entries, right-aligned', () => {
        addItems()
        const wrapper = mountMenu()

        expect(wrapper.findAll('.dropdown-menu .dropdown-item').map(e => e.text())).toEqual(['OpenAPI specification', 'Bruno collection'])
        expect(wrapper.find('.dropdown-menu').classes()).toContain('dropdown-menu-end')
    })

    it('runs onClick once per click on an entry', async () => {
        const onClick = addItems()
        const wrapper = mountMenu()

        await wrapper.findAll('.dropdown-item')[1]!.trigger('click')

        expect(onClick).toHaveBeenCalledTimes(1)
    })

    describe('for a link of the demo (?demo=bruno)', () => {
        it('opens the menu and highlights Bruno collection', async () => {
            addItems()
            route.query = { demo: 'bruno' }
            const wrapper = mountMenu()
            await flushPromises()

            expect(wrapper.find('.dropdown-menu').classes()).toContain('show')
            expect(wrapper.findAll('.menu-highlight').map(e => e.text())).toEqual(['Bruno collection'])
        })

        it('highlights nothing for another demo value', async () => {
            addItems()
            route.query = { demo: 'other' }
            const wrapper = mountMenu()
            await flushPromises()

            expect(wrapper.find('.dropdown-menu').classes()).not.toContain('show')
            expect(wrapper.find('.menu-highlight').exists()).toBe(false)
        })
    })
})
