<script setup lang="ts">
import { usePrettyDates } from '@/composables/usePrettyDate'

// The time of the last request or message in a table: muted `never` if there was none yet,
// the full timestamp as tooltip. A narrow view leaves the column out (`col-last`, see dashboard.css).
defineProps<{
    // seconds since the epoch, 0 or missing: there was none yet
    timestamp?: number
}>()

const { formatLastOrNever, formatLastTitle } = usePrettyDates()
</script>

<template>
    <td class="num col-last" :class="{ 'num-muted': !timestamp }" :title="formatLastTitle(timestamp)">{{ formatLastOrNever(timestamp) }}</td>
</template>
