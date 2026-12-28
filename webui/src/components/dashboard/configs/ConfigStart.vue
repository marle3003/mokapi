<script setup lang="ts">
import { computed } from 'vue'
import { providerName, type ConfigSource } from '@/composables/config-provider'
import { changedLast, configEntries } from '@/composables/config-tree'
import ConfigFiles from './ConfigFiles.vue'
import ConfigName from './ConfigName.vue'

// The right side without a selection: what changed last and where the files come from
const props = defineProps<{ sources: ConfigSource[] }>()

const last = computed(() => changedLast(configEntries(props.sources)))
</script>

<template>
    <div class="config-start">
        <h3 class="config-section">Changed last</h3>
        <config-files label="Changed last" :entries="last" />

        <h3 class="config-section">Sources</h3>
        <table class="table dataTable config-files" aria-label="Sources">
            <thead>
                <tr>
                    <th scope="col">Source</th>
                    <th scope="col">Location</th>
                    <th scope="col" class="num">Files</th>
                </tr>
            </thead>
            <tbody>
                <tr v-for="source in sources" :key="source.key">
                    <td>{{ providerName(source.provider) }}</td>
                    <td class="config-location">
                        <config-name :name="source.location" />
                        <template v-if="source.branch">{{ ' ' }}<span class="config-meta">branch {{ source.branch }}</span></template>
                    </td>
                    <td class="num">{{ source.files.length }}</td>
                </tr>
            </tbody>
        </table>
    </div>
</template>
