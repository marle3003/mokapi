import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import dayjs from 'dayjs'
import LastCell from './LastCell.vue'

function mountCell(timestamp?: number) {
    return mount(LastCell, { props: { timestamp }, attachTo: document.createElement('tr') })
}

describe('LastCell', () => {
    beforeEach(() => {
        vi.useFakeTimers()
        vi.setSystemTime(new Date(2026, 11, 15, 14, 30, 0))
    })
    afterEach(() => {
        vi.useRealTimers()
    })

    it('says never, muted and without a tooltip, when nothing happened yet', () => {
        const cell = mountCell(0)

        expect(cell.text()).toBe('never')
        expect(cell.classes()).toContain('num-muted')
        expect(cell.attributes('title')).toBeUndefined()
    })

    it('can be left out of a narrow view, like its header', () => {
        expect(mountCell(0).classes()).toContain('col-last')
    })

    it('says never without a timestamp', () => {
        expect(mountCell(undefined).text()).toBe('never')
    })

    it('shows the time of the last activity and the full timestamp as tooltip', () => {
        const cell = mountCell(dayjs(new Date(2026, 11, 15, 9, 5, 7)).unix())

        expect(cell.text()).toBe('09:05:07')
        expect(cell.attributes('title')).toBe('2026-12-15 09:05:07')
        expect(cell.classes()).toContain('num')
        expect(cell.classes()).not.toContain('num-muted')
    })
})
