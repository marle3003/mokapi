import { useRoute, useRouter } from 'vue-router'
import { serviceRoute } from '@/composables/breadcrumb'
import { stayInTab } from '@/composables/dashboard-tabs'
import { tabHash } from '@/composables/service-tabs'
import { useTabs } from '@/composables/use-tabs'

// × on the chip of the entry that the log of a service is filtered by: the log of the whole service, with the same
// request selected and the same filters. The log stays mounted, so its rows and the request beside it don't flicker.
// The step is replaced, not added: Back leads to the entry where the request was opened. The dashboard tab stays,
// also if another tab shows the service.
export function useRemoveEntry(type: ServiceType, serviceName: () => string | undefined, logTab: string) {
    const route = useRoute()
    const router = useRouter()

    return () => router.replace(stayInTab(
        { ...serviceRoute(type, serviceName()!), query: route.query, hash: tabHash(logTab) },
        useTabs().activeId.value,
    ))
}
