<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { useConfigLinks } from '@/composables/config-links'
import { configError } from '@/composables/config-error'
import type { ConfigSource } from '@/composables/config-provider'
import { ambiguousSources, configEntries, configRows, configTree, filterConfigSources, foldersTo, type ConfigRow } from '@/composables/config-tree'
import { tabbablePath, treeKeyAction } from '@/composables/faker-tree'
import { listKeyAction, stepIndex } from '@/composables/list-keys'
import { useEntryFocus } from '@/composables/use-entry-focus'
import { useNow } from '@/composables/use-now'
import { usePrettyDates } from '@/composables/usePrettyDate'
import TableFilter from '../TableFilter.vue'
import TableNoMatch from '../TableNoMatch.vue'
import ConfigName from './ConfigName.vue'

// The left side of the Configs view: the failed files and below them the tree of all files by source. The view keeps
// the open folders, the filter, the scroll position and the row with the focus (`v-model`), because this list is
// mounted again when the left side comes back.
const props = defineProps<{
    sources: ConfigSource[]
    // which folders are open, by their path
    open: ReadonlyMap<string, boolean>
    // the id of the file that the right side shows
    current?: string
}>()
const emit = defineEmits<{ toggle: [path: string] }>()

const text = defineModel<string>('text', { required: true })
const scrollTop = defineModel<number>('scrollTop')
const focused = defineModel<string | undefined>('focused')

const links = useConfigLinks()
const { fromNow } = usePrettyDates()
const now = useNow(60_000)

const icons: Record<string, string> = {
    file: 'bi-folder2', git: 'bi-git', http: 'bi-globe2', npm: 'bi-box', playground: 'bi-terminal', cli: 'bi-command',
}

const entries = computed(() => configEntries(props.sources))
const failed = computed(() => {
    const list = entries.value.flatMap(entry => {
        const error = configError(entry, now.value)
        return error ? [{ entry, id: entry.config.id, summary: error.summary, age: fromNow(Date.parse(entry.config.time) / 1000) }] : []
    })
    const sourceNames = ambiguousSources(list.map(f => f.entry))
    return list.map(f => ({ ...f, source: sourceNames.get(f.id) }))
})
const count = computed(() => `${entries.value.length} ${entries.value.length === 1 ? 'file' : 'files'}`)

const filtering = computed(() => text.value.trim() !== '')
// all folders of a filtered tree are open, so they can't be toggled
const rows = computed(() => configRows(configTree(filterConfigSources(props.sources, text.value)), props.open, filtering.value))
const tabStop = computed(() => tabbablePath(rows.value, focused.value ?? props.current))
// one Tab stop for the group as well
const failedFocus = ref<string>()
const failedTabStop = computed(() => (failed.value.find(f => f.id === failedFocus.value)
    ?? failed.value.find(f => f.id === props.current) ?? failed.value[0])?.id)

function failedLabel({ errors, config }: ConfigRow['node']): string {
    return config ? 'failed' : `${errors} failed`
}

const scroller = useTemplateRef<HTMLElement>('scroller')
const failures = useTemplateRef<HTMLElement>('failures')
const { onScroll, onFocusout } = useEntryFocus(scroller, scrollTop, focused, () => props.current)

// the matches of a new filter start at the top, wherever the list was scrolled to
watch(text, () => {
    scrollTop.value = 0
    if (scroller.value) {
        scroller.value.scrollTop = 0
    }
})

function treeItems(): HTMLElement[] {
    return [...scroller.value?.querySelectorAll<HTMLElement>('[role="treeitem"]') ?? []]
}

async function onTreeKeydown(event: KeyboardEvent) {
    if (event.altKey || event.ctrlKey || event.metaKey) {
        return
    }
    const path = (event.target as Element).closest<HTMLElement>('[role="treeitem"]')?.dataset.entry
    const row = rows.value.find(r => r.node.path === path)
    // Up leads from the first row back to the failed files above the tree
    if (event.key === 'ArrowUp' && row === rows.value[0]) {
        const last = failures.value?.querySelector<HTMLElement>('li:last-child a')
        if (last) {
            event.preventDefault()
            last.focus()
            return
        }
    }
    // Enter follows the link of a file by itself, a folder has none
    if (event.key === 'Enter' && row?.hasChildren) {
        event.preventDefault()
        toggle(row)
        return
    }
    const action = treeKeyAction(rows.value, path, event.key, !filtering.value)
    if (!action) {
        return
    }
    event.preventDefault()
    if (action.type !== 'select') {
        emit('toggle', action.path)
        return
    }
    await nextTick()
    treeItems().find(item => item.dataset.entry === action.path)?.focus()
}

function toggle(row: ConfigRow) {
    if (row.hasChildren && !filtering.value) {
        emit('toggle', row.node.path)
    }
}

function onFailedKeydown(event: KeyboardEvent) {
    const action = listKeyAction(event)
    if (!action || action === 'open') {
        return
    }
    event.preventDefault()
    const items = [...(event.currentTarget as Element).querySelectorAll<HTMLElement>('a')]
    const current = items.indexOf(event.target as HTMLElement)
    if (action === 'next' && current === items.length - 1) {
        treeItems()[0]?.focus()
        return
    }
    items[stepIndex(items.length, current, action)]?.focus()
}

function toTree() {
    treeItems().find(item => item.tabIndex === 0)?.focus()
}

// The row of the file, or the closed folder that has it. A filter can hide both.
function focusFile(id: string) {
    const path = [...foldersTo(configTree(props.sources), id) ?? [], id].reverse()
        .find(p => rows.value.some(r => r.node.path === p))
    const item = treeItems().find(i => i.dataset.entry === path)
    if (item) {
        item.focus()
    } else {
        toTree()
    }
}
defineExpose({ focusFile })
</script>

<template>
    <section class="entry-list config-list">
        <div class="config-header">
            <h2><router-link :to="links.list()">Configs</router-link></h2>
            <span class="config-count">{{ count }}<template v-if="failed.length">, <b class="config-failed">{{ failed.length }} failed</b></template></span>
        </div>
        <div class="entry-toolbar" @keydown.down.prevent="toTree">
            <table-filter v-model="text" noun="configs" />
        </div>

        <table-no-match v-if="rows.length === 0" :text="text" @clear="text = ''" />

        <div v-else ref="scroller" class="entry-scroll" @scroll="onScroll" @focusout="onFocusout">
            <ul v-if="failed.length && !filtering" ref="failures" class="config-failures" aria-label="Failed" @keydown="onFailedKeydown">
                <li v-for="f in failed" :key="f.id">
                    <router-link class="config-failure" :to="links.file(f.id)" :class="{ current: f.id === current }"
                        :aria-current="f.id === current ? 'page' : undefined"
                        :tabindex="f.id === failedTabStop ? 0 : -1" @focus="failedFocus = f.id">
                        <span class="config-failure-line">
                            <span class="config-name"><config-name :name="f.entry.path" /></span>
                            {{ ' ' }}
                            <span class="config-age">{{ f.age }}</span>
                        </span>
                        <span v-if="f.source" class="config-source">{{ ' ' }}<config-name :name="f.source" /></span>
                        <span class="config-reason">{{ f.summary }}</span>
                    </router-link>
                </li>
            </ul>

            <ul class="config-tree" role="tree" aria-label="Configs" @keydown="onTreeKeydown">
                <li v-for="row in rows" :key="row.node.path" role="none">
                    <component :is="row.node.config ? 'router-link' : 'div'" v-bind="row.node.config ? { to: links.file(row.node.path) } : {}"
                        class="config-row" :class="{ 'entry-link': row.node.config, 'config-root': row.node.provider, current: row.node.path === current }"
                        :style="{ '--level': row.depth }" role="treeitem" :data-entry="row.node.path"
                        :aria-level="row.depth + 1" :aria-posinset="row.position" :aria-setsize="row.siblings"
                        :aria-expanded="row.node.config ? undefined : row.expanded" :aria-selected="row.node.path === current"
                        :aria-current="row.node.path === current ? 'page' : undefined"
                        :tabindex="row.node.path === tabStop ? 0 : -1" @focus="focused = row.node.path" @click="toggle(row)">
                        <span class="config-chevron" aria-hidden="true">
                            <i v-if="row.hasChildren" class="bi" :class="row.expanded ? 'bi-chevron-down' : 'bi-chevron-right'"></i>
                        </span>
                        <i v-if="row.node.provider" class="bi config-icon" :class="icons[row.node.provider]" aria-hidden="true"></i>
                        <span class="config-name"><config-name :name="row.node.name" /></span>
                        {{ ' ' }}
                        <span v-if="row.node.errors && !row.expanded" class="config-failed">{{ failedLabel(row.node) }}</span>
                        {{ ' ' }}
                        <span v-if="!row.node.config && (row.node.provider || !row.expanded)" class="config-meta">
                            <template v-if="row.node.branch">{{ row.node.branch }} · </template>{{ row.node.files }}<span class="visually-hidden">{{ row.node.files === 1 ? ' file' : ' files' }}</span>
                        </span>
                    </component>
                </li>
            </ul>
        </div>
    </section>
</template>
