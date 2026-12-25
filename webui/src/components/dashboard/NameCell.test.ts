import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import NameCell from './NameCell.vue'

// a cell lives in a row of a table; the star is a stub, it needs the router and the pinned tabs
function mountCell() {
    return mount(NameCell, {
        props: { to: '/dashboard/http/services/Shop/paths/pets', label: '/pets' },
        slots: { default: '<a href="/pets">/pets</a>' },
        global: { stubs: { PinButton: { props: ['to', 'label'], template: '<button :data-to="to" :aria-label="`Pin ${label}`" />' } } },
        attachTo: document.createElement('tr'),
    })
}

describe('NameCell', () => {
    it('shows the name from the slot with the star that pins it', () => {
        const cell = mountCell()

        expect(cell.element.tagName).toBe('TD')
        expect(cell.get('a').text()).toBe('/pets')
        expect(cell.get('button').attributes('aria-label')).toBe('Pin /pets')
        expect(cell.get('button').attributes('data-to')).toBe('/dashboard/http/services/Shop/paths/pets')
    })

    // a float would let a long name run under the star in its second line
    it('keeps the name and the star in columns of their own', () => {
        const cell = mountCell()

        expect(cell.get('.name-cell-text').element.contains(cell.get('a').element)).toBe(true)
        expect(cell.get('.name-cell-text').element.contains(cell.get('button').element)).toBe(false)
    })
})
