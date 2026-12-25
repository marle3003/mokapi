import { nextTick, watch, type Ref } from 'vue'
import { panelSlotId } from '@/composables/panel-slot'

// Where there is too little room for the dashboard view and the detail panel beside it, the stylesheet
// hides the whole view behind the panel. Closing the panel leads back to the scroll position of the view
// and the row the user came from. `log` is the log in the view, `selectedId` opens its panel.
export function useCoveringPanel(log: Ref<HTMLElement | null>, selectedId: Ref<string | undefined>) {
    let position: number | undefined

    const view = () => log.value?.closest<HTMLElement>('.dashboard-view')
    // the panel is in its place beside the view, without the layout (a log mounted alone) it is in the log
    const panelPlace = () => document.getElementById(panelSlotId) ?? log.value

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
