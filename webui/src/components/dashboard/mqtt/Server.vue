<script setup lang="ts">
import Loading from '@/components/Loading.vue';
import Message from '@/components/Message.vue';
import { getRouteName, useDashboard } from '@/composables/dashboard';
import { useMarkdown } from '@/composables/markdown';
import { usePrettyBytes } from '@/composables/usePrettyBytes';
import { usePrettyDates } from '@/composables/usePrettyDate';
import { useRoute } from '@/router';
import type { ServiceResult } from '@/types/dashboard';
import { computed, ref, watch } from 'vue';
import { useBreadcrumb } from '@/composables/breadcrumb';
import { formatBindingValue, sortedEntries } from '@/composables/mqtt-bindings';

const route = useRoute();
const { dashboard } = useDashboard()
const serviceName = route.params.service?.toString();
const serverName = route.params.server?.toString();
const data = ref<ServiceResult | null>(null);
const { format: formatBytes } = usePrettyBytes();
const { duration } = usePrettyDates();

const service = computed(() => {
    if (!data.value) {
        return undefined;
    }
    return data.value.service as MqttService
})

const server = computed(() => {
    if (!service.value) {
        return undefined;
    }
    for (const server of service.value.servers) {
        if (server.name === serverName) {
            return server;
        }
    }
    return undefined;
})

useBreadcrumb(() => route.params.server ? [{ text: route.params.server.toString() }] : [])

watch(() => dashboard.value,
    (db, _, onCleanup) => {
        if (!serviceName) {
            return;
        }
        const res = db.getService(serviceName, 'mqtt');
        data.value = res;

        onCleanup(() => res.close());
    },
    { immediate: true }
);

function formatValue(value: unknown, key: string) {
  switch (key) {
    case 'log.segment.bytes':
    case 'log.retention.bytes':
        return formatBytes(value);
    case 'log.retention':
    case 'log.retention.check.interval.ms':
    case 'log.segment.delete.delay.ms':
    case 'log.roll':
    case 'group.initial.rebalance.delay.ms':
    case 'group.min.session.timeout.ms':
        return duration(value as number);
    default: 
        return formatBindingValue(value);
  }
}
</script>

<template>
    <div v-if="server">
        <div class="card-group">
            <div class="card">
                <div class="card-body">
                    <div class="row mb-2">
                        <div class="col header">
                            <p id="name" class="label">Server Name</p>
                            <p aria-labelledby="name">{{ server.name }}</p>
                        </div>
                        <div class="col">
                            <p id="cluster" class="label">Cluster</p>
                            <p>
                                <router-link :to="{
                                    name: getRouteName('mqttService').value,
                                    params: { service: serviceName },
                                }" aria-labelledby="cluster">
                                    {{ serviceName }}
                                </router-link>
                            </p>
                        </div>
                    </div>
                    <div class="row mb-2">
                        <div class="col-2" v-if="server.protocol">
                            <p id="protocol" class="label">Protocol</p>
                            <p aria-labelledby="protocol">{{ server.protocol }}</p>
                        </div>
                        <div class="col">
                            <p id="host" class="label">Host</p>
                            <p aria-labelledby="host">{{ server.host }}</p>
                        </div>
                    </div>
                    <div class="row mb-2" v-if="server.title">
                        <div class="col">
                            <p id="title" class="label">Title</p>
                            <p aria-labelledby="title">{{ server.title }}</p>
                        </div>
                    </div>
                    <div class="row mb-2" v-if="server.summary">
                        <div class="col">
                            <p id="summary" class="label">Summary</p>
                            <p aria-labelledby="summary">{{ server.summary }}</p>
                        </div>
                    </div>
                    <div class="row mb-2" v-if="server.description">
                        <div class="col">
                            <p id="description" class="label">Description</p>
                            <div v-html="useMarkdown(server.description).content" aria-labelledby="description"></div>
                        </div>
                    </div>
                </div>
            </div>
        </div>

        <div class="card-group" v-if="server.configs && Object.keys(server.configs).length > 0">
            <section class="card" aria-labelledby="configs">
                <div class="card-body">
                    <h2 id="configs" class="card-title text-center">Bindings</h2>

                    <div class="table-responsive-sm mt-4">
                        <table class="table dataTable" aria-labelledby="configs">
                            <thead>
                                <tr>
                                    <th scope="col" class="text-left col-4">Name</th>
                                    <th scope="col" class="text-left col">Value</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="[key, value] in sortedEntries(server.configs)" :key="key">
                                    <td>{{ key }}</td>
                                    <td>{{ formatValue(value, key) }}</td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </div>
            </section>
        </div>

        <div class="card-group" v-if="server.tags && server.tags.length > 0">
            <section class="card" aria-labelledby="tags">
                <div class="card-body">
                    <h2 id="tags" class="card-title text-center">Tags</h2>

                    <div class="table-responsive-sm mt-4">
                        <table class="table dataTable" aria-labelledby="tags">
                            <thead>
                                <tr>
                                    <th scope="col" class="text-left col-4">Name</th>
                                    <th scope="col" class="text-left col">Description</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="tag in server.tags" :key="tag.name">
                                    <td>{{ tag.name }}</td>
                                    <td>
                                        <div v-html="useMarkdown(tag.description).content"></div>
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </div>
            </section>
        </div>
    </div>
    <loading v-if="!data || data.isLoading"></loading>
    <div v-if="data && !server && !data.isLoading">
        <message message="MQTT server not found"></message>
    </div>
</template>