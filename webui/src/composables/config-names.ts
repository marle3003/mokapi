import type { RouteLocationResolved } from 'vue-router'
import { useLocalStorage } from '@/composables/local-storage'
import type { ConfigEntry } from '@/composables/config-provider'

// The names of the files, for the titles of their dashboard tabs and pinned entries. They are kept in the storage, because
// a tab that isn't shown has no view that loads the files, also after a reload of the page.
function names() {
    return useLocalStorage<Record<string, string>>('dashboard-config-names', {})
}

// Takes the whole list: a file that is gone has no name anymore.
export function rememberConfigNames(entries: readonly ConfigEntry[]) {
    names().value = Object.fromEntries(entries.map(e => [e.config.id, e.name]))
}

// The name of the file that a route shows, undefined for another page and while the name is not known
export function configName({ name, params }: Pick<RouteLocationResolved, 'name' | 'params'>): string | undefined {
    return typeof name === 'string' && name.replace(/-demo$/, '') === 'config' ? names().value[String(params.id)] : undefined
}
