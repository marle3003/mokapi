<script setup lang="ts">
import { useMarkdown } from '@/composables/markdown';
import { type PropType, computed } from 'vue';

const props = defineProps({
    servers: { type: Array as PropType<Array<HttpServer>>, required: true },
})

const sortedServers = computed(() => {
    return [...props.servers].sort(comparePath)
})

function comparePath(s1: HttpServer, s2: HttpServer) {
    const name1 = s1.url.toLowerCase()
    const name2 = s2.url.toLowerCase()
    return name1.localeCompare(name2)
}

</script>

<template>
    <div class="table-responsive-sm">
        <table class="table dataTable" data-testid="servers" aria-label="Servers">
            <thead>
                <tr>
                    <th scope="col" class="text-left">Url</th>
                    <th scope="col" class="text-left">Description</th>
                </tr>
            </thead>
            <tbody>
                <tr v-for="server in sortedServers" :key="server.url">
                    <td>{{ server.url }}</td>
                    <td>
                        <div v-if="server.description" v-html="useMarkdown(server.description).content" class="description"></div>
                        <p v-else>-</p>
                    </td>
                </tr>
            </tbody>
        </table>
    </div>
</template>
