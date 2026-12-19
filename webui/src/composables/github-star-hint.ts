import { computed, type Ref } from 'vue'
import { useLocalStorage } from '@/composables/local-storage'

const storageKey = 'dashboard-github-star-hint'

// The hint appears on the 3rd distinct day of use, so more days are not needed for the decision.
const daysUntilHint = 3

export type HintState = { days: string[], dismissed: boolean }

// The local calendar day as YYYY-MM-DD. toISOString would give the UTC day.
export function localDay(date: Date): string {
    const month = String(date.getMonth() + 1).padStart(2, '0')
    const day = String(date.getDate()).padStart(2, '0')
    return `${date.getFullYear()}-${month}-${day}`
}

// Saved in localStorage, so it may be anything.
export function restoreHintState(saved: unknown): HintState {
    if (typeof saved !== 'object' || saved === null || Array.isArray(saved)) {
        return { days: [], dismissed: false }
    }
    const { days, dismissed } = saved as { days?: unknown, dismissed?: unknown }
    return {
        days: Array.isArray(days) ? days.filter((d): d is string => typeof d === 'string') : [],
        dismissed: dismissed === true,
    }
}

export function recordDay(state: HintState, today: string): HintState {
    if (state.days.includes(today) || state.days.length >= daysUntilHint) {
        return state
    }
    return { ...state, days: [...state.days, today] }
}

export function shouldShow(state: HintState): boolean {
    return state.days.length >= daysUntilHint && !state.dismissed
}

// Blocked storage throws on access: the hint is then never shown.
function openStorage(): Ref<unknown> | undefined {
    try {
        return useLocalStorage<unknown>(storageKey, undefined)
    } catch {
        return undefined
    }
}

export function useGithubStarHint() {
    const storage = openStorage()
    const state = computed(() => restoreHintState(storage?.value))

    return {
        visible: computed(() => shouldShow(state.value)),
        record: () => {
            if (storage) {
                storage.value = recordDay(state.value, localDay(new Date()))
            }
        },
        dismiss: () => {
            if (storage) {
                storage.value = { ...state.value, dismissed: true }
            }
        },
    }
}
