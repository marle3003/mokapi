<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from '@/router'
import { getRouteName } from '@/composables/dashboard'
import { failureText, type OutputLine } from '@/composables/playground-entries'
import type { PlaygroundScriptError } from '@/composables/playground-drafts'
import { formatLineTime, type ShownEntry } from '@/composables/playground-output'
import { useTabs } from '@/composables/use-tabs'

// One load, request, message or job run with what the script logged for it. Its title is the event: it is only there once Mokapi
// has it, until then the entry shows its time and lines.
const props = defineProps<{
    entry: ShownEntry
    // the load error of the script, for the newest failed load: only the script knows its line
    loadError?: PlaygroundScriptError
}>()
defineEmits<{ toggle: [key: string] }>()

const router = useRouter()
const { openInNewTab } = useTabs()

const isFailedLoad = computed(() => props.entry.kind === 'failed')

// A real link that the layout can open in a new tab with Ctrl and the middle button. A plain click opens one too, so the
// script, its editor and its output stay as they are.
const location = computed(() => {
    const view = props.entry.event?.view
    return view && router.resolve({ name: getRouteName(view.route).value, params: view.params })
})

function openAsNewTab(e: MouseEvent) {
    e.preventDefault()
    void openInNewTab(location.value!.fullPath)
}

// An HTTP request is its method and what was sent after the host, everything else has the label of its protocol.
const badge = computed(() => {
    const { method, label } = props.entry.event!
    return method ? { text: method, classes: ['operation', method.toLowerCase()] } : { text: label, classes: ['bg-secondary'] }
})
// the method is the badge, the title of a request is what follows it
const title = computed(() => props.entry.event!.method ? props.entry.event!.target : props.entry.event!.title)
const tooltip = computed(() => `${props.entry.event!.url ?? props.entry.event!.title}, opens in a new tab`)

const levels: Record<string, string> = { error: 'error', warn: 'warn' }
// The level is said in a word, the color only helps. A failed load needs none: its title says it.
// No whitespace around the text in the template: the lines keep their blanks, a leading one would indent the line.
const wordOf = (line: OutputLine) => line.kind === 'failed' ? undefined : levels[line.level]
</script>

<template>
    <li class="output-entry" :data-scroll-key="entry.key" data-testid="output-entry">
        <div class="output-entry-head">
            <span v-if="entry.kind !== 'event'" class="output-entry-title is-load" :class="{ 'is-error': isFailedLoad }">{{ isFailedLoad ? 'Script failed' : 'Script loaded' }}</span>
            <template v-else-if="entry.event">
                <component :is="location ? 'a' : 'span'" class="output-entry-target" v-bind="location && { href: location.href, title: tooltip, onClick: openAsNewTab }">
                    <span class="badge" :class="badge.classes">{{ badge.text }}</span>{{ ' ' }}
                    <span class="output-entry-title">{{ title }}</span>
                    <span v-if="location" class="visually-hidden"> (opens in a new tab)</span>
                </component>
                <span v-if="entry.event.status" class="output-entry-status" :class="entry.event.tone && `is-${entry.event.tone}`">{{ entry.event.status.text }}</span>
            </template>
            <span v-else-if="entry.gone" class="output-entry-muted">Event no longer available</span>
            <time class="output-entry-time" :datetime="entry.time">{{ formatLineTime(entry.time) }}</time>
        </div>
        <ol v-if="entry.cut.rows.length" class="output-lines">
            <template v-for="row in entry.cut.rows" :key="row.line.seq">
                <li v-if="row.hiddenBefore" class="output-gap">{{ row.hiddenBefore }} {{ row.hiddenBefore === 1 ? 'line' : 'lines' }} hidden</li>
                <li class="output-line" :class="levels[row.line.level] && `is-${row.line.level}`" data-testid="output-line"><template v-if="wordOf(row.line)"><span class="output-level">{{ wordOf(row.line) }}</span>{{ ' ' }}</template>{{ row.line.kind === 'failed' ? failureText(row.line, loadError) : row.line.message }}</li>
            </template>
        </ol>
        <p v-else-if="entry.kind === 'event'" class="output-none">No output</p>
        <button v-if="entry.cut.expandable" type="button" class="output-more" :aria-expanded="entry.opened" @click="$emit('toggle', entry.key)">
            {{ entry.opened ? 'Show less' : `Show ${entry.cut.hidden} more` }}
        </button>
    </li>
</template>
