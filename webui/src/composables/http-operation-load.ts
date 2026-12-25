import { computed } from 'vue'
import type { HttpOperationsResult } from '@/types/dashboard'
import type { ServiceLoadState } from '@/composables/service'

// What the view of an operation shows while the operations of its path or webhook load: the state
// of the request (like a service view), the operation of the method, and whether the request
// succeeded without an operation for the method, e.g. because the specification changed meanwhile.
// A failed reload keeps the operations of the earlier load, the view shows them beside the failure.
export function useOperationLoad(result: HttpOperationsResult, method: () => string | undefined) {
    const operation = computed(() => {
        const wanted = method()
        return wanted ? result.operations.value?.find(o => o.method === wanted) : undefined
    })
    const hasData = computed(() => result.operations.value !== null)

    const state = computed<ServiceLoadState>(() => {
        if (result.error.value) {
            return { status: 'failed', reason: result.error.value }
        }
        return hasData.value ? { status: 'ready' } : { status: 'loading' }
    })

    const missing = computed(() => state.value.status === 'ready' && !!method() && !operation.value)

    return { operation, state, hasData, missing, retry: () => result.refresh() }
}
