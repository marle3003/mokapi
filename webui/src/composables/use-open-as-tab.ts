import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { getRouteName } from '@/composables/dashboard'
import { useLogRole } from '@/composables/log-role'

// Where Open as tab of a log in the frame of a service leads: the page of the log of the service, with the refresh
// interval of the address. Only the log on the left has it (see `LogRole`), and only for one service.
export function useOpenAsTab(logRoute: string, serviceName: () => string | undefined) {
  const route = useRoute()
  const owner = useLogRole() === 'owner'

  return computed(() => owner && serviceName()
    ? { name: getRouteName(logRoute).value, params: { service: serviceName() }, query: { refresh: route.query.refresh } }
    : undefined)
}
