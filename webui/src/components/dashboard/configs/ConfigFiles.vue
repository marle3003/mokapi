<script setup lang="ts">
import { computed } from 'vue'
import { useConfigLinks } from '@/composables/config-links'
import { configError } from '@/composables/config-error'
import type { ConfigEntry } from '@/composables/config-provider'
import { ambiguousSources } from '@/composables/config-tree'
import { usePrettyDates } from '@/composables/usePrettyDate'
import ConfigName from './ConfigName.vue'

// A list of files with path, reason of an error and age
const props = defineProps<{
    // names the table
    label: string
    entries: ConfigEntry[]
}>()

const links = useConfigLinks()
const { fromNow, format } = usePrettyDates()

const rows = computed(() => {
    const sourceNames = ambiguousSources(props.entries)
    return props.entries.map(entry => ({
        id: entry.config.id,
        path: entry.path,
        source: sourceNames.get(entry.config.id),
        reason: configError(entry, Date.now())?.summary,
        age: fromNow(Date.parse(entry.config.time) / 1000),
        time: format(entry.config.time),
    }))
})

// The whole row opens the file, like its link. Ctrl/Cmd and middle click are handled by the layout.
function open(event: MouseEvent) {
    const target = event.target as Element
    if (!target.closest('a') && !getSelection()?.toString()) {
        target.closest('tr')!.querySelector('a')!.click()
    }
}
</script>

<template>
    <table class="table dataTable selectable config-files" :aria-label="label">
        <thead>
            <tr>
                <th scope="col">File</th>
                <th scope="col" class="num">Last update</th>
            </tr>
        </thead>
        <tbody>
            <tr v-for="row in rows" :key="row.id" @click="open">
                <td>
                    <router-link class="row-link" :to="links.file(row.id)"><config-name :name="row.path" /></router-link>
                    <div v-if="row.source" class="config-source"><config-name :name="row.source" /></div>
                    <div v-if="row.reason" class="config-reason">{{ row.reason }}</div>
                </td>
                <td class="num config-age" :title="row.time">{{ row.age }}</td>
            </tr>
        </tbody>
    </table>
</template>
