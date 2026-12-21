import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import Paging from './Paging.vue'

function mountPaging(props: Record<string, unknown> = {}) {
    return mount(Paging, { props: { count: 25, total: 30, size: 25, current: 1, ...props } })
}

describe('Paging', () => {
    it('counts requests by default', () => {
        expect(mountPaging().get('.small.text-muted').text()).toBe('Showing 25 of 30 requests')
    })

    it('counts the items named by itemLabel', () => {
        expect(mountPaging({ itemLabel: 'mails' }).get('.small.text-muted').text()).toBe('Showing 25 of 30 mails')
    })

    it('shows nothing when there are no items', () => {
        expect(mountPaging({ count: 0, total: 0 }).find('.small.text-muted').exists()).toBe(false)
    })
})
