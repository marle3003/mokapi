import { nextTick, watch, type Ref } from 'vue'
import { panelSlotId } from '@/composables/panel-slot'

// Where there is too little room for the dashboard view and the detail panel beside it, the stylesheet
// hides the whole view behind the panel. The right side of a service does the same with its own scroll
// area, whatever the room is. Closing the panel leads back to the scroll position of that area and the row
// the user came from.

// What differs between the places a panel can cover.
interface Covering {
    // false once the log is gone, then there is nothing to restore
    mounted: () => boolean
    // the scroll area that the panel hides
    area: () => HTMLElement | null | undefined
    // where the rows are that the focus goes back to
    rows: () => HTMLElement | null | undefined
    // where the panel is shown
    panelPlace: () => HTMLElement | null | undefined
    // whether the panel takes the focus when it opens: the row that had it may be gone with the area
    takesFocus: (area: HTMLElement | null | undefined) => boolean
}

// `selectedId` opens the panel.
function restoreAfterPanel(selectedId: Ref<string | undefined>, covering: Covering) {
    let position: number | undefined

    // a hidden view loses its scroll position
    function isCovering(): boolean {
        const scroller = covering.area()
        return !!scroller && getComputedStyle(scroller).display === 'none'
    }

    watch(selectedId, async (id, previous) => {
        // the DOM still shows the previous selection
        const wasCovering = isCovering()
        const opening = !!id && !previous
        const focusInside = opening && covering.takesFocus(covering.area())
        if (opening) {
            position = covering.area()?.scrollTop
        }
        await nextTick()
        if (!covering.mounted()) {
            return
        }
        if (id) {
            if (focusInside && isCovering()) {
                covering.panelPlace()?.querySelector<HTMLElement>('.log-detail-back')?.focus({ preventScroll: true })
            }
        // two logs can share a view: a panel that is still open took the selection over, so the
        // scroll position and the focus are its business
        } else if (wasCovering && !document.querySelector('.log-detail-panel')) {
            const scroller = covering.area()
            if (scroller && position !== undefined) {
                scroller.scrollTop = position
            }
            // what has the focus keeps it: the log from which the request was opened is beside the panel
            if (!document.activeElement || document.activeElement === document.body) {
                const rows = [...covering.rows()?.querySelectorAll<HTMLElement>('[data-event-id]') ?? []]
                const row = rows.find(r => r.dataset.eventId === previous)
                // the row itself can't have the focus, its link or button can
                row?.querySelector<HTMLElement>('a, button')?.focus({ preventScroll: true })
            }
        }
    })
}

// A log in the dashboard view (outside of the frame of a service): the panel covers the view around the log.
// `log` is the log, `selectedId` opens its panel.
export function useCoveringPanel(log: Ref<HTMLElement | null>, selectedId: Ref<string | undefined>) {
    restoreAfterPanel(selectedId, {
        mounted: () => !!log.value,
        area: () => log.value?.closest<HTMLElement>('.dashboard-view'),
        rows: () => log.value,
        // the panel is in its place beside the view, without the layout (a log mounted alone) it is in the log
        panelPlace: () => document.querySelector<HTMLElement>(`#${panelSlotId}`) ?? log.value,
        takesFocus: () => true,
    })
}

// The frame of a service: the log on the left owns the selection, its panel covers the entry on the right, which keeps
// its own log with the row that was clicked. `frame` is the frame, `selectedId` the selected row of the log on the left.
export function useCoveredDetail(frame: Ref<HTMLElement | null>, selectedId: Ref<string | undefined>) {
    const area = () => frame.value?.querySelector<HTMLElement>('.detail-scroll')
    restoreAfterPanel(selectedId, {
        mounted: () => !!frame.value,
        area,
        rows: area,
        panelPlace: () => frame.value?.querySelector<HTMLElement>('.detail-panel-place'),
        // a click in the entry hides the row that has the focus, one in the log on the left doesn't
        takesFocus: scroller => !!scroller?.contains(document.activeElement),
    })
}
