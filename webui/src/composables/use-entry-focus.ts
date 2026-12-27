import { onMounted, watch, type Ref } from 'vue'
import { revealOffset } from '@/composables/entry-list'
import { listKeyAction, stepIndex } from '@/composables/list-keys'

// Keys, focus and scroll position of a list of entries on the left side, one `a.entry-link` per entry with the key of the
// entry in `data-entry`, and `aria-current` on the one that the right side shows. The frame keeps `scrollTop` and `focused`
// (the list is mounted again when the left side comes back), the list restores them and writes them back.
export function useEntryFocus(
    scroller: Ref<HTMLElement | null>,
    scrollTop: Ref<number | undefined>,
    focused: Ref<string | undefined>,
    // the key of the entry that the right side shows
    current: () => string | undefined,
) {
    function entryLinks(): HTMLElement[] {
        return [...scroller.value?.querySelectorAll<HTMLElement>('a.entry-link') ?? []]
    }

    function onScroll() {
        scrollTop.value = scroller.value!.scrollTop
    }

    function onKeydown(event: KeyboardEvent) {
        const action = listKeyAction(event)
        const link = (event.target as Element).closest<HTMLElement>('a.entry-link')
        if (!action || !link) {
            return
        }
        event.preventDefault()
        if (action === 'open') {
            link.click()
            return
        }
        const links = entryLinks()
        links[stepIndex(links.length, links.indexOf(link), action)]?.focus()
    }

    // A list that goes away loses its focus without a target. Only a move to something else is forgotten.
    function onFocusout(event: FocusEvent) {
        const target = event.relatedTarget as Node | null
        if (target && !scroller.value?.contains(target)) {
            focused.value = undefined
        }
    }

    function focus() {
        (entryLinks().find(l => l.tabIndex === 0) ?? entryLinks()[0])?.focus()
    }

    // An entry can be in several groups: one of them in view is enough, otherwise a click in a
    // lower group would scroll up to the first one.
    function revealCurrent() {
        const view = scroller.value
        if (!view) {
            return
        }
        const area = view.getBoundingClientRect()
        const offsets = [...view.querySelectorAll('[aria-current]')].map(item => revealOffset(item.getBoundingClientRect(), area))
        if (offsets.length > 0 && !offsets.includes(0)) {
            view.scrollTop += offsets[0]!
        }
    }

    onMounted(() => {
        if (!scroller.value) {
            return
        }
        // not scrolled yet: a list that opens on a selected entry scrolls to it
        if (scrollTop.value === undefined) {
            revealCurrent()
        } else {
            scroller.value.scrollTop = scrollTop.value
        }
        entryLinks().find(l => l.dataset.entry === focused.value)?.focus({ preventScroll: true })
    })

    // another entry (Back, a link elsewhere) can be out of view
    watch(current, revealCurrent, { flush: 'post' })

    return { onScroll, onKeydown, onFocusout, focus, revealCurrent }
}
