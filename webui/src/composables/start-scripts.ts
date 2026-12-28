import { ref } from 'vue'
import type { ScriptSummary } from './playground-drafts'

const shownScripts = 5

// Whether the start page shows all scripts. In the module, because the view is mounted again on the way back from a script.
export const allScriptsShown = ref(false)

// Failed scripts first, then the newest. Up to 6 are shown in full, of a longer list the first 5, so the templates
// below stay in sight.
export function cutScripts(scripts: ScriptSummary[], opened: boolean): { shown: ScriptSummary[], expandable: boolean } {
    const newest = [...scripts].reverse()
    const ordered = [...newest.filter(s => s.status === 'error'), ...newest.filter(s => s.status !== 'error')]
    const expandable = ordered.length > shownScripts + 1
    return { shown: expandable && !opened ? ordered.slice(0, shownScripts) : ordered, expandable }
}
