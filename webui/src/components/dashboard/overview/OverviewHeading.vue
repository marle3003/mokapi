<script setup lang="ts">
import type { OverviewState } from '@/composables/overview'

defineProps<{
    state: OverviewState
    heading: string
    // missing until the metrics are there
    runtime?: { uptime: string, since: string, sinceTitle: string, memory: string }
}>()
</script>

<template>
    <div class="overview-head">
        <h2 v-if="state !== 'loading'">
            <i v-if="state === 'problems'" class="bi bi-exclamation-triangle-fill overview-icon-problem" aria-hidden="true"></i>
            <i v-else-if="state === 'none'" class="bi bi-check-circle-fill overview-icon-ok" aria-hidden="true"></i>
            {{ heading }}
        </h2>
        <dl v-if="runtime" class="overview-runtime">
            <div>
                <dt>Uptime</dt>
                <dd><strong>{{ runtime.uptime }}</strong> since <span :title="runtime.sinceTitle">{{ runtime.since }}</span></dd>
            </div>
            <div>
                <dt>Memory</dt>
                <dd><strong>{{ runtime.memory }}</strong></dd>
            </div>
        </dl>
    </div>
</template>
