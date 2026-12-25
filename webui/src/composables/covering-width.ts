import { onMounted, onUnmounted, ref, type Ref } from 'vue'

// Room that a log and its detail panel need side by side. Below it the panel covers the view.
const listAndPanelWidth = 860

// Whether the body of the dashboard (the view and the place of the panel) is too narrow for the list and
// the panel beside each other. It is measured in script and not in a container query, because in
// browsers that give a container layout containment it would hold the dialogs inside the view (position: fixed)
// within itself.
export function useCoveringWidth(body: Ref<HTMLElement | null>): Ref<boolean> {
    const covers = ref(false)
    let observer: ResizeObserver | undefined

    function measure() {
        const view = body.value?.querySelector('.dashboard-view')
        if (!body.value || !view) {
            return
        }
        const { paddingLeft, paddingRight } = getComputedStyle(view)
        covers.value = body.value.clientWidth - parseFloat(paddingLeft) - parseFloat(paddingRight) < listAndPanelWidth
    }

    onMounted(() => {
        measure()
        observer = new ResizeObserver(measure)
        observer.observe(body.value!)
    })
    onUnmounted(() => observer?.disconnect())

    return covers
}
