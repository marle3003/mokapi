import { inject, nextTick, watch, type Ref } from 'vue'
import { panelSlotId, panelSlotKey } from '@/composables/panel-slot'

// Where there is too little room for the dashboard view and the detail panel beside it, the stylesheet
// hides the whole view behind the panel. The right side of a service does the same with its own scroll
// area, whatever the room is. Closing the panel leads back to the scroll position of that area and the row
// the user came from. `log` is the log in it, `selectedId` opens its panel.
// the scroll area that a panel can cover: the dashboard view, or the right side of a service
const scrollAreas = '.dashboard-view, .detail-scroll'

export function useCoveringPanel(log: Ref<HTMLElement | null>, selectedId: Ref<string | undefined>) {
    let position: number | undefined

    // the place of the panel: the layout provides it, the right side of a service provides its own
    const place = inject(panelSlotKey, `#${panelSlotId}`)

    const view = () => log.value?.closest<HTMLElement>(scrollAreas)
    // the panel is in its place beside the view, without the layout (a log mounted alone) it is in the log
    const panelPlace = () => document.querySelector<HTMLElement>(place) ?? log.value

    // a hidden view loses its scroll position
    function isCovering(): boolean {
        const scroller = view()
        return !!scroller && getComputedStyle(scroller).display === 'none'
    }

    watch(selectedId, async (id, previous) => {
        // the DOM still shows the previous selection
        const wasCovering = isCovering()
        if (id && !previous) {
            position = view()?.scrollTop
        }
        await nextTick()
        if (!log.value) {
            return
        }
        if (id) {
            if (!previous && isCovering()) {
                panelPlace()?.querySelector<HTMLElement>('.log-detail-back')?.focus({ preventScroll: true })
            }
        // two logs can share a view: a panel that is still open took the selection over, so the
        // scroll position and the focus are its business
        } else if (wasCovering && !document.querySelector('.log-detail-panel')) {
            const scroller = view()
            if (scroller && position !== undefined) {
                scroller.scrollTop = position
            }
            const rows = [...log.value.querySelectorAll<HTMLElement>('[data-event-id]')]
            const row = rows.find(r => r.dataset.eventId === previous)
            // the row itself can't have the focus, its link or button can
            row?.querySelector<HTMLElement>('a, button')?.focus({ preventScroll: true })
        }
    })
}
