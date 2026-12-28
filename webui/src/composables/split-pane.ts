import { computed } from 'vue'
import { useLocalStorage } from './local-storage'

// The border between the script and its output. The output is on the right, its share of the width is what is kept.
export const splitLimits = { min: 25, max: 70, initial: 42 } as const

// percent of the width that one press of an arrow key moves
const keyStep = 3

export function clampShare(share: number): number {
  return Math.min(Math.max(share, splitLimits.min), splitLimits.max)
}

// A stored value that is not a number between the limits (edited by hand, from another version) is not used.
function validShare(value: unknown): number {
  return typeof value === 'number' && value >= splitLimits.min && value <= splitLimits.max ? value : splitLimits.initial
}

// The border moves to the left: the output grows. `undefined` for a key that doesn't move it.
export function shareAfterKey(share: number, key: string): number | undefined {
  if (key === 'ArrowLeft') {
    return clampShare(share + keyStep)
  }
  if (key === 'ArrowRight') {
    return clampShare(share - keyStep)
  }
}

// `room` is the area of both sides, the output gets what is right of the pointer.
export function shareAtPointer(clientX: number, room: { left: number, width: number }): number {
  return clampShare(((room.left + room.width - clientX) / room.width) * 100)
}

// One position for all scripts. The localStorage keeps it for the next visit, the module for the view that is mounted again.
export function useSplitShare() {
  const stored = useLocalStorage<unknown>('playground-split', splitLimits.initial)
  return {
    share: computed(() => validShare(stored.value)),
    set: (share: number) => { stored.value = clampShare(share) },
  }
}
