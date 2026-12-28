<script setup lang="ts">
import { getRouteName } from '@/composables/dashboard'
import type { OverviewState } from '@/composables/overview'

// Uptime and memory lead to the System view, which tells more of both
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
                <dd>
                    <router-link :to="{ name: getRouteName('system').value }" class="overview-runtime-link"
                        :aria-label="`Uptime ${runtime.uptime} since ${runtime.since}, open System`">
                        <strong>{{ runtime.uptime }}</strong> since <span :title="runtime.sinceTitle">{{ runtime.since }}</span>
                    </router-link>
                </dd>
            </div>
            <div>
                <dt>Memory</dt>
                <dd>
                    <router-link :to="{ name: getRouteName('system').value }" class="overview-runtime-link"
                        :aria-label="`Memory ${runtime.memory}, open System`">
                        <strong>{{ runtime.memory }}</strong>
                    </router-link>
                </dd>
            </div>
        </dl>
    </div>
</template>
