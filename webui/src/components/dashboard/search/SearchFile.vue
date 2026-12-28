<script setup lang="ts">
import { useConfigFiles } from '@/composables/use-config-files'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import ConfigDetail from '../configs/ConfigDetail.vue'

// A file among the results of the search: the right side of the Configs view, which needs the list of all files
// for the references of the file. Another file is mounted again.
defineProps<{ id: string }>()

const { entries, loaded, loadState, retry } = useConfigFiles()
</script>

<template>
    <service-load-notice v-if="loadState.status !== 'ready'" :state="loadState" subject="configs" :has-service="loaded" @retry="retry" />
    <config-detail v-if="loaded" :id="id" :entries="entries" />
</template>
