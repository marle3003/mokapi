<script setup lang="ts">
import { onUnmounted } from 'vue';
import { useRouter } from 'vue-router';
import { usePrettyDates } from '@/composables/usePrettyDate';
import { getRouteName, useDashboard } from '@/composables/dashboard';
import Loading from '@/components/Loading.vue'
import { useMarkdown } from '@/composables/markdown';

const { dashboard } = useDashboard();
const { services, isLoading, close } = dashboard.value.getServices('ldap')
const {format, formatShort} = usePrettyDates()
const router = useRouter()

function lastRequest(service: Service){
    const n = service.metrics.request_timestamp
    if (n == 0){
        return '-'
    }
    return formatShort(n)
}
function lastRequestTitle(service: Service): string | undefined {
    const n = service.metrics.request_timestamp
    return n == 0 ? undefined : format(n)
}

function goToService(service: Service, openInNewTab = false){
    if (getSelection()?.toString()) {
        return
    }

    const to = {
        name: getRouteName('ldapService').value,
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
    <div class="card" data-testid="smtp-service-list">
        <div class="card-body">
            <h2 id="ldap-servers-title" class="card-title text-center">LDAP Servers</h2>
            <table class="table dataTable selectable" aria-labelledby="ldap-servers-title">
                <thead>
                    <tr>
                        <th scope="col" class="text-left w-25">Name</th>
                        <th scope="col" class="text-left w-50">Description</th>
                        <th scope="col" class="text-center" style="width:15%">Last Request</th>
                        <th scope="col" class="text-center">Requests</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="service in services" :key="service.name" @mouseup.left="goToService(service)" @mousedown.middle="goToService(service, true)">
                        <td>
                            <router-link @click.stop class="row-link" :to="{ name: getRouteName('ldapService').value, params: {service: service.name} }">
                                {{ service.name }}
                            </router-link>
                        </td>
                        <td><div v-html="useMarkdown(service.description).content" class="table-markdown"></div></td>
                        <td class="text-center text-nowrap" :title="lastRequestTitle(service)">{{ lastRequest(service) }}</td>
                        <td class="text-center">{{ service.metrics.requests_total }}</td>
                    </tr>
                </tbody>
            </table>
            <loading v-if="isLoading && services.length === 0" />
        </div>
    </div>
</template>