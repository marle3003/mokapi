import { onBeforeUpdate, onMounted, onUnmounted, onUpdated, type Ref } from 'vue'

// Marks the entries of the list that the position is kept by, the value is their key.
const keyAttribute = 'data-scroll-key'

// What was read: the entry that is first in view with its distance from the top of the container, and the scroll position in pixels
// for when there is no such entry (at the top, or it is gone).
export interface ReadingPlace {
    top: number
    anchor?: { key: string, offset: number }
}

const isSamePlace = (a: ReadingPlace, b: ReadingPlace) =>
    a.top === b.top && a.anchor?.key === b.anchor?.key && a.anchor?.offset === b.anchor?.offset

// A list that grows at the top (the newest first) while the user reads further down: what is read stays where it is, the scroll
// position moves by the height of what arrived, or of what above it changed its height. At the top it stays at the top, where
// the newest is.
//
// The browser can do that itself (`overflow-anchor`), but not in every browser, and not when the list is hidden and shown again,
// so the container sets `overflow-anchor: none` and this does it in one way everywhere.
//
// `saved` is where the place is kept for the next time the list is built, entries that arrived in between are above it then. A hidden
// list (display: none) has no height and its scroll position is 0: it never overwrites `saved`, and what was read is put back when it
// is shown again.
export function useKeptScroll(container: Ref<HTMLElement | null>, saved: Ref<ReadingPlace>) {
    // A v-model only has a new value once the parent has rendered, so `saved` is read when the list is built and only written after that.
    let current = saved.value
    // false from when the list is hidden until `place` has put back what was read. In between the browser already shows it at its old
    // position, which the user didn't choose.
    let placed = false
    let observer: ResizeObserver | undefined

    const isVisible = () => !!container.value && container.value.clientHeight > 0
    const entries = () => [...container.value!.querySelectorAll<HTMLElement>(`[${keyAttribute}]`)]
    const offsetOf = (entry: HTMLElement) => entry.getBoundingClientRect().top - container.value!.getBoundingClientRect().top

    function remember() {
        if (!placed || !isVisible()) {
            return
        }
        const list = container.value!
        const first = list.scrollTop > 0 ? entries().find(e => offsetOf(e) + e.getBoundingClientRect().height > 0) : undefined
        const read: ReadingPlace = { top: list.scrollTop, anchor: first && { key: first.getAttribute(keyAttribute)!, offset: offsetOf(first) } }
        // a new object every time would update whoever shows `saved`, and its update this again
        if (!isSamePlace(read, current)) {
            current = read
            saved.value = read
        }
    }

    // The entry is at its old place again. Without one (at the top, or it is gone) the position is the one that was kept.
    function place() {
        const list = container.value!
        const { top, anchor } = current
        const entry = anchor && entries().find(e => e.getAttribute(keyAttribute) === anchor.key)
        list.scrollTop = entry ? list.scrollTop + offsetOf(entry) - anchor!.offset : top
        placed = true
        remember()
    }

    onMounted(() => {
        if (isVisible()) {
            place()
        }
        // jsdom has none
        if (typeof ResizeObserver !== 'undefined') {
            observer = new ResizeObserver(() => {
                if (!isVisible()) {
                    placed = false
                } else if (!placed) {
                    place()
                }
            })
            observer.observe(container.value!)
        }
    })
    onUnmounted(() => observer?.disconnect())

    onBeforeUpdate(remember)
    onUpdated(() => isVisible() && place())

    return { onScroll: remember }
}
