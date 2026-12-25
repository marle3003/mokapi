<script setup lang="ts">
import { useRouter } from 'vue-router'
import { onUnmounted } from 'vue'
import { getRouteName, useDashboard } from '@/composables/dashboard';
import Loading from '@/components/Loading.vue'
import NumberCell from '@/components/dashboard/NumberCell.vue'
import LastCell from '@/components/dashboard/LastCell.vue'
import { useMarkdown } from '@/composables/markdown'

const router = useRouter()
const { dashboard } = useDashboard();
const { services, isLoading, close } = dashboard.value.getServices('websocket');

function goToService(service: Service, openInNewTab = false){
    if (getSelection()?.toString()) {
        return
    }

    const to = {
        name: getRouteName('websocketService').value,
        params: {service: service.name},
    };
    if (openInNewTab) {
        const routeData = router.resolve(to);
        window.open(routeData.href, '_blank')
    } else {
        router.push(to)
    }
}

onUnmounted(() => {
    close()
})
</script>

<template>
    <section aria-labelledby="websocket-services-title">
        <h2 id="websocket-services-title" class="log-heading">Websocket Services</h2>
        <div class="table-responsive-sm">
            <table class="table dataTable selectable" aria-labelledby="websocket-services-title">
                <thead>
                    <tr>
                        <th scope="col" class="text-left w-25">Name</th>
                        <th scope="col" class="text-left w-50">Description</th>
                        <th scope="col" class="num">Messages</th>
                            <th scope="col" class="num" title="Messages that failed">Failed</th>
                        <th scope="col" class="num" title="Time of the last message">Last</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="service in services" :key="service.name" @mouseup.left="goToService(service)" @mousedown.middle="goToService(service, true)">
                        <td>
                            <router-link @click.stop class="row-link" :to="{ name: getRouteName('websocketService').value, params: {service: service.name} }">
                                {{ service.name }}
                            </router-link>
                        </td>
                        <td><div v-html="useMarkdown(service.description).content" class="table-markdown"></div></td>
                        <number-cell :value="service.metrics.messages_total" />
                            <number-cell :value="service.metrics.messages_error_total" failure />
                        <last-cell :timestamp="service.metrics.message_timestamp" />
                    </tr>
                </tbody>
            </table>
        </div>
        <loading v-if="isLoading && services.length === 0" />
    </section>
</template>
