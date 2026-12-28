import { nextTick, onMounted, onUnmounted, ref } from 'vue'

// The behavior of a menu that opens below a button: the arrow keys move through the entries, Escape closes it and puts the
// focus back on the button, a click outside or the focus leaving the menu close it. `root` holds the button
// (`aria-haspopup`) and the entries (`role="menuitem"`), the keys and `focusout` of the root go to `onKeydown` and `onFocusOut`.
export function usePopupMenu() {
    const open = ref(false)
    const root = ref<HTMLElement | null>(null)

    const button = () => root.value?.querySelector<HTMLElement>('[aria-haspopup]')
    const entries = () => [...(root.value?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])].filter(e => !e.hasAttribute('disabled'))

    // The focus starts on the entry that stands for the current state (`aria-current`), the first one otherwise.
    async function show() {
        open.value = true
        await nextTick()
        const list = entries()
        const start = list.find(e => e.getAttribute('aria-current') === 'true') ?? list[0]
        start?.focus()
    }

    function close(focusButton = false) {
        open.value = false
        if (focusButton) {
            button()?.focus()
        }
    }

    const toggle = () => open.value ? close() : show()

    function move(step: number | 'first' | 'last') {
        const all = entries()
        const current = all.indexOf(document.activeElement as HTMLElement)
        const next = step === 'first' ? 0 : step === 'last' ? all.length - 1 : (current + step + all.length) % all.length
        all[next]?.focus()
    }

    const moves: Record<string, number | 'first' | 'last'> = { ArrowDown: 1, ArrowUp: -1, Home: 'first', End: 'last' }

    function onKeydown(e: KeyboardEvent) {
        if (e.key === 'Escape' && open.value) {
            e.stopPropagation()
            close(true)
        } else if (e.key === 'ArrowDown' && !open.value) {
            e.preventDefault()
            show()
        } else if (open.value && e.key in moves) {
            e.preventDefault()
            move(moves[e.key])
        }
    }

    // A click on something that takes no focus ends in the handler below, a focus that goes to another element ends here.
    function onFocusOut(e: FocusEvent) {
        if (e.relatedTarget && !root.value?.contains(e.relatedTarget as Node)) {
            close()
        }
    }

    function closeOnOutsideClick(e: MouseEvent) {
        if (!root.value?.contains(e.target as Node)) {
            close()
        }
    }
    onMounted(() => document.addEventListener('mousedown', closeOnOutsideClick))
    onUnmounted(() => document.removeEventListener('mousedown', closeOnOutsideClick))

    return { open, root, toggle, close, onKeydown, onFocusOut }
}
