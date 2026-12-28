import { computed, onUnmounted } from 'vue'
import { configSources } from '@/composables/config-provider'
import { configEntries } from '@/composables/config-tree'
import { useDashboard } from '@/composables/dashboard'
import { loadStateOf } from '@/composables/service'

// All files that Mokapi uses, by source and as one list, with the state of their request
export function useConfigFiles() {
    const { data, error, retry, close } = useDashboard().dashboard.value.getConfigs()
    onUnmounted(close)

    const sources = computed(() => configSources(data.value ?? []))
    const entries = computed(() => configEntries(sources.value))
    const loaded = computed(() => data.value !== null)
    const loadState = computed(() => loadStateOf({ error: error.value }, loaded.value))

    return { sources, entries, loaded, loadState, retry }
}
