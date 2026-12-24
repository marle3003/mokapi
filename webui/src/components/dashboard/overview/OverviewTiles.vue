<script setup lang="ts">
import { getRouteName } from '@/composables/dashboard'
import { formatAgo, type ProtocolTile } from '@/composables/overview'
import { usePrettyDates } from '@/composables/usePrettyDate'

defineProps<{ tiles: ProtocolTile[], now: number }>()
const { formatLastTitle } = usePrettyDates()
</script>

<template>
    <nav class="overview-tiles" aria-label="Protocols">
        <router-link v-for="tile in tiles" :key="tile.type" class="overview-tile" :to="{ name: getRouteName(tile.type).value }">
            <span class="overview-tile-label">{{ tile.label }}</span>
            <span class="overview-tile-count metric-value">{{ tile.count.toLocaleString('en') }}</span>
            <span class="overview-tile-note metric-value"
                :title="formatLastTitle(tile.lastActivity)">
                <template v-if="tile.failed > 0"><span class="error">{{ tile.failed }} failed</span>, </template>
                {{ tile.lastActivity ? formatAgo(tile.lastActivity * 1000, now) : 'no activity' }}
            </span>
        </router-link>
    </nav>
</template>
