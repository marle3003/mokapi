<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import { sitePath } from '@/composables/site-base'

// The shell of the detail panel beside a log: the protocol puts its content into the slot.
defineProps<{
    // the accessible name of the panel, e.g. "Request details"
    label: string
    // the full view of the selected row, left out for a row that has none
    fullView?: RouteLocationRaw
    // the subject of the selected row when its event is gone, e.g. "HTTP request"
    notFound?: string
}>()
defineEmits<{ close: [] }>()
</script>

<template>
    <section class="log-detail-panel" :aria-label="label">
        <div class="log-detail-actions">
            <router-link v-if="fullView && !notFound" :to="fullView">Full details</router-link>
            <button type="button" class="btn-close" aria-label="Close" @click="$emit('close')"></button>
        </div>
        <div v-if="notFound" class="log-detail-not-found">
            <h2>{{ notFound }} not found</h2>
            <p>
                Mokapi keeps only the latest events and loses them when it restarts.
                <a :href="sitePath('/docs/configuration/static/mokapi#event-store-default-size')">Event store size</a>
            </p>
        </div>
        <slot v-else />
    </section>
</template>
