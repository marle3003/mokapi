<script setup lang="ts">
import { getRouteName } from '@/composables/dashboard'
import ScriptName from '../../ScriptName.vue'

// The script file of a job. It links to the config of the script through the tag `fileKey`, a script without one (a playground
// script that was removed) is only named.
defineProps<{
    file: string
    fileKey?: string
}>()
</script>

<template>
    <router-link v-if="fileKey" :to="{ name: getRouteName('config').value, params: { id: fileKey } }"><script-name :name="file" /></router-link>
    <script-name v-else :name="file" />
</template>
