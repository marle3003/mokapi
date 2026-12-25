import { computed, onMounted, onUnmounted, ref, type Ref } from 'vue'

// The room of the service frame is the area right of the sidebar. From 760 px the list and the entry
// are side by side, below it only one of them is shown.
export const sideBySideRoom = 760

const listShare = 0.38
const listMinWidth = 320
const listMaxWidth = 520

export function isSideBySide(room: number): boolean {
  return room >= sideBySideRoom
}

// The left side takes 38 % of the room, but never less than the tabs of a service need to stay readable
// and never more than a list needs for long names.
export function listWidth(room: number): number {
  return Math.min(Math.max(room * listShare, listMinWidth), listMaxWidth)
}

// Measures the body of the dashboard in script and not in a container query, because in browsers
// that give a container layout containment it would hold the dialogs inside the view within itself.
// `room` is unknown until the frame is mounted.
export function useSidesRoom(frame: Ref<HTMLElement | null>) {
  const room = ref<number>()
  let observer: ResizeObserver | undefined

  function measure() {
    const body = frame.value?.closest<HTMLElement>('.dashboard-body') ?? frame.value
    if (body) {
      room.value = body.clientWidth
    }
  }

  onMounted(() => {
    measure()
    // jsdom has none
    if (typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(measure)
      observer.observe(frame.value?.closest('.dashboard-body') ?? frame.value!)
    }
  })
  onUnmounted(() => observer?.disconnect())

  const sideBySide = computed(() => room.value !== undefined && isSideBySide(room.value))
  return { room, sideBySide }
}
