import { computed } from 'vue'
import { useLogRole } from '@/composables/log-role'
import { useOpenAsTab } from '@/composables/use-open-as-tab'
import { useRemoveEntry } from '@/composables/use-remove-entry'

// The entry (path, webhook, topic, channel) that the log of a service is filtered by
export interface LogEntry {
  // the chip: "Path: POST /pet"
  chip: string
  // what the button back above the request is called
  name: string
}

// What the log of a tab of a service adds in the frame of the service (see `LogRole`), the same for every protocol: the
// chip of the entry that filters it with its x, Open as tab, and the button back above the request. Only the log on the left
// has them, the others are logs of an entry that only open a request, or logs outside of the frame.
export function useServiceLog(options: {
  type: ServiceType
  serviceName: () => string | undefined
  // the tab of the log in the frame
  tab: string
  // the page of the log of the service behind Open as tab
  pageRoute: string
  // a log without entries (LDAP, mails) has none
  entry?: () => LogEntry | undefined
  // what the button back is called while no entry filters the log
  back: string
}) {
  const owner = useLogRole() === 'owner'
  const entry = computed(() => owner ? options.entry?.() : undefined)

  return {
    owner,
    entry: computed(() => entry.value?.chip),
    removeEntry: options.entry ? useRemoveEntry(options.type, options.serviceName, options.tab) : undefined,
    openAsTab: useOpenAsTab(options.pageRoute, options.serviceName),
    back: computed(() => entry.value?.name ?? options.back),
    // beside the log the panel needs no way back, unless it leads to the entry
    backNarrowOnly: computed(() => owner && !entry.value),
  }
}
