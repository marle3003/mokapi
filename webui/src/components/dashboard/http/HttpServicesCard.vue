<script setup lang="ts">
import { useRoute } from '@/router';
import { onUnmounted } from 'vue';
import { useDashboard } from '@/composables/dashboard';
import Loading from '@/components/Loading.vue'
import NumberCell from '@/components/dashboard/NumberCell.vue'
import LastCell from '@/components/dashboard/LastCell.vue'
import { useMarkdown } from '@/composables/markdown';

const { service: serviceRoute, router } = useRoute()
const { dashboard } = useDashboard()
const { services, isLoading, close } = dashboard.value.getServices('http')

function goToService(s: Service, openInNewTab = false) {
    if (getSelection()?.toString()) {
        return
    }

    const to = serviceRoute(s, 'http');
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
    <section aria-labelledby="http-apis-title" data-testid="http-service-list">
        <h2 id="http-apis-title" class="log-heading">HTTP APIs</h2>
        <div class="table-responsive-sm">
            <table class="table dataTable selectable" aria-labelledby="http-apis-title">
                <thead>
                    <tr>
                        <th scope="col" class="text-left w-25">Name</th>
                        <th scope="col" class="text-left w-50">Description</th>
                        <th scope="col" class="num" title="Total requests">Requests</th>
                        <th scope="col" class="num" title="Requests that failed">Failed</th>
                        <th scope="col" class="num" title="Time of the last request">Last</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="service in services" :key="service.name" @mouseup.left="goToService(service)"
                        @mousedown.middle="goToService(service, true)">
                        <td>
                            <router-link @click.stop class="row-link" :to="serviceRoute(service, 'http')">
                                <i class="bi bi-x-circle-fill red" style="vertical-align: middle;" v-if="service.status !== 'valid'" role="img" aria-label="Service status invalid"></i>
                                {{ service.name }}
                            </router-link>
                        </td>
                        <td>
                            <div v-html="useMarkdown(service.description).content" class="table-markdown"></div>
                        </td>
                        <number-cell :value="service.metrics.requests_total" />
                        <number-cell :value="service.metrics.requests_errors_total" failure />
                        <last-cell :timestamp="service.metrics.request_timestamp" />
                    </tr>
                </tbody>
            </table>
        </div>
        <loading v-if="isLoading && services.length === 0" />
    </section>
</template>
