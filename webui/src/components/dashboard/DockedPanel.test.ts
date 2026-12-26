import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick } from 'vue'
import { detailPanelSlotId, panelSlotId, panelSlotKey } from '@/composables/panel-slot'
import { provideLogRole } from '@/composables/log-role'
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

    it('shows the panel of the log that owns the selection in the right side of the service, also beside the place of the layout', async () => {
        slot = document.createElement('div')
        slot.id = panelSlotId
        const detail = document.createElement('div')
        detail.id = detailPanelSlotId
        document.body.append(slot, detail)

        const owner = defineComponent({
            setup() {
                provideLogRole('owner')
                return () => h(DockedPanel, null, { default: () => h('aside', 'details') })
            },
        })
        const wrapper = mount(owner, { global: { provide: { [panelSlotKey as symbol]: `#${panelSlotId}` } } })
        await nextTick()

        expect(detail.querySelector('aside')?.textContent).toBe('details')
        expect(slot.querySelector('aside')).toBeNull()
        expect(wrapper.find('aside').exists()).toBe(false)
        detail.remove()
    })
})
