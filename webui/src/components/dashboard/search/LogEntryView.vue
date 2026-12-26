<script setup lang="ts">
import { computed } from 'vue'
import { usePrettyDates } from '@/composables/usePrettyDate'

// A log entry of a script or of Mokapi as the search shows it on the right: the whole text (the title of the result is cut), the
// level and the time. It has no page of its own and so no Open as tab.
const props = defineProps<{ event: ServiceEvent }>()

const { format } = usePrettyDates()
const log = computed(() => props.event.data as LogMessage)
const level = computed(() => log.value.level || props.event.traits.level || 'info')
const levelClass = computed(() => ({ error: 'error', warn: 'warn', warning: 'warn', info: 'info' })[level.value.toLowerCase()] ?? 'other')
// the service of a script, none for the log of Mokapi itself
const service = computed(() => props.event.traits.name)
</script>

<template>
    <section class="log-entry-view" aria-label="Log entry">
        <header class="log-entry-head">
            <span class="badge" :class="levelClass">{{ level.toUpperCase() }}</span>
            <time :datetime="event.time">{{ format(event.time) }}</time>
            <span v-if="service">{{ service }}</span>
        </header>
        <pre class="log-entry-message">{{ log.message }}</pre>
    </section>
</template>

<style scoped>
.log-entry-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: .25rem .75rem;
    margin-bottom: .75rem;
    color: var(--layout-text-muted);
    font-size: .85rem;
}
.log-entry-head time {
    font-variant-numeric: tabular-nums;
}
/* the level is a word as well as a color */
.log-entry-head .badge {
    color: #fff;
    background-color: var(--badge-bg-grey);
}
.log-entry-head .badge.error {
    background-color: var(--badge-bg-red);
}
.log-entry-head .badge.warn {
    background-color: var(--badge-bg-amber);
}
.log-entry-head .badge.info {
    background-color: var(--badge-bg-blue);
}
.log-entry-message {
    margin: 0;
    padding: .75rem;
    border-radius: 6px;
    background-color: var(--code-background);
    color: var(--code-color);
    font-size: .85rem;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
}
</style>
