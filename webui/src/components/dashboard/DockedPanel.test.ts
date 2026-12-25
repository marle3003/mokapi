import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { panelSlotId, panelSlotKey } from '@/composables/panel-slot'
import DockedPanel from './DockedPanel.vue'

describe('DockedPanel', () => {
    let slot: HTMLElement | undefined
    afterEach(() => slot?.remove())

    it('shows its content in the place of the layout, not where it is written', async () => {
        slot = document.createElement('div')
        slot.id = panelSlotId
        document.body.append(slot)

        const wrapper = mount(DockedPanel, {
            slots: { default: '<aside>details</aside>' },
            global: { provide: { [panelSlotKey as symbol]: `#${panelSlotId}` } },
        })
        await nextTick()

        expect(slot.querySelector('aside')?.textContent).toBe('details')
        expect(wrapper.find('aside').exists()).toBe(false)
    })

    it('keeps its content in place where there is no place of the layout', () => {
        const wrapper = mount(DockedPanel, { slots: { default: '<aside>details</aside>' } })

        expect(wrapper.get('aside').text()).toBe('details')
    })
})
