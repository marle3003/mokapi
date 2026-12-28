<script setup lang="ts">
import { computed } from 'vue'
import { usePrettyDates } from '@/composables/usePrettyDate'
import { useRouter } from '@/router'
import { getRouteName } from '@/composables/dashboard'
import ScriptName from './ScriptName.vue'

const { format } = usePrettyDates()

// The files of a service. The API leaves the field out for a service without one.
const props = defineProps<{
    configs?: Config[] | ConfigRef[] | null,
}>()

const configs = computed(() => [...props.configs ?? []].sort(compareConfig))

function compareConfig(c1: Config | ConfigRef, c2: Config | ConfigRef) {
    const url1 = c1.url.toLowerCase()
    const url2 = c2.url.toLowerCase()
    return url1.localeCompare(url2)
}

function gotToConfig(config: Config | ConfigRef, openInNewTab = false){
  const selection = getSelection()?.toString()
  if (selection) {
    return
  }

  const router = useRouter();
  const to = {
    name: getRouteName('config').value,
    params: { id: config.id }
  }

  if (openInNewTab) {
    const routeData = router.resolve(to);
    window.open(routeData.href, '_blank')
  } else {
    router.push(to)
  }
}
function formatProvider(config: ConfigRef) {
    if (!config) {
        return '';
    }
    switch (config.provider.toLocaleLowerCase()) {
        case 'file': return 'File';
        case 'http': return 'HTTP';
        case 'git': return 'GIT';
        case 'npm': return 'NPM';
    }
    return '';
}
</script>

<template>
  <div class="table-responsive-sm">
    <table class="table dataTable selectable" aria-label="Configs">
            <thead>
                <tr>
                    <th scope="col" class="text-left">URL</th>
                    <th scope="col" class="text-left">Provider</th>
                    <th scope="col" class="text-left">Last Update</th>
                </tr>
            </thead>
            <tbody>
                <tr scope="row" v-for="config in configs" :key="config.url" @mouseup.left="gotToConfig(config)" @mousedown.middle="gotToConfig(config, true)">
                    <td>
                        <router-link @click.stop class="row-link" :to="{ name: getRouteName('config').value, params: { id: config.id } }">
                            <script-name :name="config.url" />
                        </router-link>
                    </td>
                    <td>{{ formatProvider(config) }}</td>
                    <td class="text-nowrap">{{ format(config.time) }}</td>
                </tr>
            </tbody>
    </table>
  </div>

</template>