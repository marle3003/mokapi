<script setup lang="ts">
import { onUnmounted } from 'vue';
import { useRouter } from 'vue-router';
import { getRouteName, useDashboard } from '@/composables/dashboard';
import Loading from '@/components/Loading.vue'
import NumberCell from '@/components/dashboard/NumberCell.vue'
import LastCell from '@/components/dashboard/LastCell.vue'
import { useMarkdown } from '@/composables/markdown';

const { dashboard } = useDashboard();
const { services, isLoading, close } = dashboard.value.getServices('ldap')
const router = useRouter()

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
    <section aria-labelledby="ldap-servers-title" data-testid="smtp-service-list">
        <h2 id="ldap-servers-title" class="log-heading">LDAP Servers</h2>
        <div class="table-responsive-sm">
            <table class="table dataTable selectable" aria-labelledby="ldap-servers-title">
                <thead>
                    <tr>
                        <th scope="col" class="text-left w-25">Name</th>
                        <th scope="col" class="text-left w-50">Description</th>
                        <th scope="col" class="num">Requests</th>
                        <th scope="col" class="num" title="Time of the last request">Last</th>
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
                        <number-cell :value="service.metrics.requests_total" />
                        <last-cell :timestamp="service.metrics.request_timestamp" />
                    </tr>
                </tbody>
            </table>
        </div>
        <loading v-if="isLoading && services.length === 0" />
    </section>
</template>
