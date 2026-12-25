import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import NumberCell from './NumberCell.vue'

// a cell lives in a row of a table
function mountCell(props: { value: number, failure?: boolean, identifier?: boolean }) {
    return mount(NumberCell, { props, attachTo: document.createElement('tr') })
}

describe('NumberCell', () => {
    it('shows the number in a cell of the numeric column', () => {
        const cell = mountCell({ value: 12 })

        expect(cell.element.tagName).toBe('TD')
        expect(cell.text()).toBe('12')
        expect(cell.classes()).toContain('num')
    })

    it('mutes a zero', () => {
        expect(mountCell({ value: 0 }).classes()).toContain('num-muted')
        expect(mountCell({ value: 3 }).classes()).not.toContain('num-muted')
    })

    it('does not mute the zero of an identifier, a partition 0 is no empty count', () => {
        const cell = mountCell({ value: 0, identifier: true })

        expect(cell.classes()).toContain('num')
        expect(cell.classes()).not.toContain('num-muted')
    })

    it('marks a number of failures in the error color', () => {
        const cell = mountCell({ value: 4, failure: true })

        expect(cell.classes()).toContain('num-failure')
        expect(cell.classes()).not.toContain('num-muted')
    })

    it('mutes no failures like any zero, without the error color', () => {
        const cell = mountCell({ value: 0, failure: true })

        expect(cell.classes()).toContain('num-muted')
        expect(cell.classes()).not.toContain('num-failure')
    })
})
