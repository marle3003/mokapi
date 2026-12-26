import { watch } from 'vue'
import { useRoute } from 'vue-router'
import { selectedLogId } from '@/composables/log-selection'
import { useLogRole } from '@/composables/log-role'

// The log of an entry stays mounted behind its request, and the log on the left, which uses the same saved filter, may change
// the filter meanwhile (see `LogRole`). When the request goes away the log that only opens shows the saved filter again.
// A filter that did not change is left alone, so that the rows keep their scroll position and focus. Logs outside of the
// frame have no role and don't share a filter live.
export function takeOverSavedFilterAfterSelection(selectionKey: string, filter: object, loadSaved: () => object) {
    const route = useRoute()
    if (useLogRole() !== 'opener') {
        return
    }
    watch(() => selectedLogId(route.query, selectionKey) !== undefined, (selected, wasSelected) => {
        if (!wasSelected || selected) {
            return
        }
        const saved = loadSaved()
        if (JSON.stringify(saved) !== JSON.stringify(filter)) {
            Object.assign(filter, saved)
        }
    })
}
