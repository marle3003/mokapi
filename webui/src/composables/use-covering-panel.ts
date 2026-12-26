import { nextTick, watch, type Ref } from 'vue'
import { panelSlotId } from '@/composables/panel-slot'

// Where there is too little room for the dashboard view and the detail panel beside it, the stylesheet
// hides the whole view behind the panel. The right side of a service does the same with its own scroll
// area, whatever the room is. The list of the Timeline is the third place: below 760 px it is hidden while a
// chain is open. Closing the panel leads back to the scroll position of that area and the row the user came from.

// What differs between the places a panel can cover.
interface Covering {
    // false once the log is gone, then there is nothing to restore
    mounted: () => boolean
    // the scroll area that the panel hides
    area: () => HTMLElement | null | undefined
    // the element that is hidden (display: none), the area itself if left out. A hidden parent of the area works too.
    hidden?: () => HTMLElement | null | undefined
    // where the rows are that the focus goes back to
    rows: () => HTMLElement | null | undefined
    // the id of the row that a selected id belongs to, the id itself if left out: the row of a
    // chain carries the id of its root, the selection can be an effect
    rowId?: (selectedId: string) => string | undefined
    // the attribute of a row that carries its id, `data-event-id` if left out. The search names its rows by the key of the result.
    rowAttribute?: string
    // the button back in the panel that the focus goes to
    backButton: () => HTMLElement | null | undefined
    // two logs can share a view: whether the panel of another log is still open and took the selection over
    anotherPanelOpen: () => boolean
    // whether the panel takes the focus when it opens: the row that had it may be gone with the area
    takesFocus: (area: HTMLElement | null | undefined) => boolean
}

const logPanelOpen = () => !!document.querySelector('.log-detail-panel')

// `selectedId` opens the panel.
function restoreAfterPanel(selectedId: Ref<string | undefined>, covering: Covering) {
    let position: number | undefined

    // a hidden view loses its scroll position
    function isCovering(): boolean {
        const hidden = covering.hidden?.() ?? covering.area()
        return !!hidden && getComputedStyle(hidden).display === 'none'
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
                covering.backButton()?.focus({ preventScroll: true })
            }
        // a panel of another log that is still open took the selection over, so the scroll position and the
        // focus are its business
        } else if (wasCovering && !covering.anotherPanelOpen()) {
            const scroller = covering.area()
            if (scroller && position !== undefined) {
                scroller.scrollTop = position
            }
            // what has the focus keeps it: the log from which the request was opened is beside the panel
            if (!document.activeElement || document.activeElement === document.body) {
                const attribute = covering.rowAttribute ?? 'data-event-id'
                const rows = [...covering.rows()?.querySelectorAll<HTMLElement>(`[${attribute}]`) ?? []]
                const rowId = previous && (covering.rowId ? covering.rowId(previous) : previous)
                const row = rows.find(r => r.getAttribute(attribute) === rowId)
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
        backButton: () => (document.querySelector<HTMLElement>(`#${panelSlotId}`) ?? log.value)?.querySelector<HTMLElement>('.log-detail-back'),
        anotherPanelOpen: logPanelOpen,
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
        backButton: () => frame.value?.querySelector<HTMLElement>('.detail-panel-place .log-detail-back'),
        anotherPanelOpen: logPanelOpen,
        // a click in the entry hides the row that has the focus, one in the log on the left doesn't
        takesFocus: scroller => !!scroller?.contains(document.activeElement),
    })
}

// The Timeline: the list on the left owns the selection, the chain on the right replaces it below 760 px, where the
// stylesheet hides the whole list side (a hidden element loses its scroll position). A row carries the id of the root
// of its chain, `rowId` maps the selected event, which can be an effect, to it. The chain is not a panel: its embedded
// detail panel (`.log-detail-panel`) is there whenever a chain is open, so it doesn't count as another open panel.
// `frame` is the frame with both sides: `.sides-left` is hidden, with the rows and the scroll area `.log-layout` inside,
// `.detail-side` has the button back (`.detail-back`).
export function useCoveredList(
    frame: Ref<HTMLElement | null>,
    selectedId: Ref<string | undefined>,
    rowId: (selectedId: string) => string | undefined,
) {
    const list = () => frame.value?.querySelector<HTMLElement>('.sides-left')
    restoreAfterPanel(selectedId, {
        mounted: () => !!frame.value,
        area: () => list()?.querySelector<HTMLElement>('.log-layout'),
        hidden: list,
        rows: list,
        rowId,
        backButton: () => frame.value?.querySelector<HTMLElement>('.detail-side .detail-back'),
        // a click in the list hides the row that has the focus, a direct link doesn't
        takesFocus: scroller => !!scroller?.contains(document.activeElement),
        anotherPanelOpen: () => false,
    })
}

// The search: like the Timeline the list on the left owns the selection, and below 760 px the result replaces it. The rows are the
// results, they carry their key in `data-search-key`, and the list scrolls in `.search-scroll`.
export function useCoveredResults(frame: Ref<HTMLElement | null>, selectedKey: Ref<string | undefined>) {
    const list = () => frame.value?.querySelector<HTMLElement>('.sides-left')
    restoreAfterPanel(selectedKey, {
        mounted: () => !!frame.value,
        area: () => list()?.querySelector<HTMLElement>('.search-scroll'),
        hidden: list,
        rows: list,
        rowAttribute: 'data-search-key',
        backButton: () => frame.value?.querySelector<HTMLElement>('.detail-side .detail-back'),
        // a click in the list hides the row that has the focus, a direct link doesn't
        takesFocus: scroller => !!scroller?.contains(document.activeElement),
        anotherPanelOpen: () => false,
    })
}
