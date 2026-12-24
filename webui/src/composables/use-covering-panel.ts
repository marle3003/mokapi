import { nextTick, watch, type Ref } from 'vue'

// Where there is too little room for a log and its detail panel side by side, the stylesheet hides
// the log behind the panel. The panel is then shown from its top, and closing it leads back to the
// scroll position and the row the user came from. `log` contains both, `selectedId` opens the panel.
export function useCoveringPanel(log: Ref<HTMLElement | null>, selectedId: Ref<string | undefined>) {
    let position: number | undefined

    // the new layout scrolls its view, the Classic view the window
    const scroller = () => log.value?.closest('.dashboard-view') ?? document.scrollingElement ?? document.documentElement

    function isCovering(): boolean {
        const card = log.value?.querySelector('.log-layout > .card')
        return !!card && getComputedStyle(card).display === 'none'
    }

    watch(selectedId, async (id, previous) => {
        // the DOM still shows the previous selection
        const wasCovering = isCovering()
        if (id && !previous) {
            position = scroller().scrollTop
        }
        await nextTick()
        if (!log.value) {
            return
        }
        if (id) {
            if (isCovering()) {
                showFromTop(scroller(), log.value)
                if (!previous) {
                    log.value.querySelector<HTMLElement>('.log-detail-back')?.focus({ preventScroll: true })
                }
            }
        // two logs can share a view: a panel that is still open took the selection over, so the
        // scroll position and the focus are its business
        } else if (wasCovering && !document.querySelector('.log-detail-panel')) {
            if (position !== undefined) {
                scroller().scrollTop = position
            }
            const rows = [...log.value.querySelectorAll<HTMLElement>('[data-event-id]')]
            const row = rows.find(r => r.dataset.eventId === previous)
            // the row itself can't have the focus, its link or button can
            row?.querySelector<HTMLElement>('a, button')?.focus({ preventScroll: true })
        }
    })
}

function showFromTop(scroller: Element, log: HTMLElement) {
    scroller.scrollTop = 0
    // a log below other content of its view, such as the one of an operation
    if (log.getBoundingClientRect().top > window.innerHeight / 2) {
        log.scrollIntoView({ block: 'start' })
    }
}
