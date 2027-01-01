import { computed, ref } from 'vue'

// The sub tabs of the panel of a Kafka, MQTT or WebSocket message. A message with validation errors has the
// tab "Errors" and opens on it. Once the user picks a tab, the next messages open on that one, if they have it.
export function useMessageTabs<T extends string>(usualTabs: readonly T[], hasErrors: () => boolean) {
    const tabs = computed<(T | 'Errors')[]>(() => hasErrors() ? [...usualTabs, 'Errors'] : [...usualTabs])
    const picked = ref<T | 'Errors'>()
    const activeTab = computed<T | 'Errors'>({
        get() {
            const tab = picked.value as T | 'Errors' | undefined
            if (tab && tabs.value.includes(tab)) {
                return tab
            }
            return hasErrors() ? 'Errors' : usualTabs[0]
        },
        set(tab) {
            picked.value = tab
        }
    })
    return { tabs, activeTab }
}
