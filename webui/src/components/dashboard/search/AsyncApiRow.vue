<script setup lang="ts">
import SearchResultRow from '@/components/dashboard/layout/SearchResultRow.vue'

// The row of an MQTT or Websocket service, topic or channel. The title of a topic or channel says which it is.
defineProps<{
    item: SearchItem
}>()
</script>

<template>
    <search-result-row :item="item" :badge="item.type" />
</template>
