import type { SearchResults } from './search'

// What a Search tab shows survives a switch to another tab, which unmounts the view: the results with the loaded pages
// and the scroll position. It lives here, per tab id, and is used while the address of the tab asks for the same
// results (`addressKey`). A reload of the page starts empty, the first page is loaded again.
export interface SearchMemory {
    addressKey: string
    results: SearchResults
    scrollTop: number
}

const memories = new Map<number, SearchMemory>()

export function rememberSearch(tab: number, memory: SearchMemory) {
    memories.set(tab, memory)
}

export function recallSearch(tab: number, addressKey: string): SearchMemory | undefined {
    const memory = memories.get(tab)
    return memory?.addressKey === addressKey ? memory : undefined
}

export function rememberScroll(tab: number, addressKey: string, scrollTop: number) {
    const memory = recallSearch(tab, addressKey)
    if (memory) {
        memories.set(tab, { ...memory, scrollTop })
    }
}

// The memory is dropped with its tab.
export function forgetClosedTabs(openTabs: number[]) {
    for (const tab of [...memories.keys()]) {
        if (!openTabs.includes(tab)) {
            memories.delete(tab)
        }
    }
}

export function resetSearchMemory() {
    memories.clear()
}
