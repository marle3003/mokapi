<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import DetailFact from '../DetailFact.vue'
import DetailHeader from '../DetailHeader.vue'
import DetailSection from '../DetailSection.vue'
import { useMarkdown } from '@/composables/markdown'

// The page of an AsyncAPI server (Kafka, MQTT, WebSocket): what it is, the service it belongs to, its
// bindings and tags. The protocol loads the server and says how its bindings read.
defineProps<{
    server: {
        name: string
        host: string
        protocol?: string
        title?: string
        summary?: string
        description?: string
        tags?: { name: string, description: string }[]
    }
    // the badge: "Kafka"
    type: string
    // what the service is called in this protocol: "Cluster", "Service"
    serviceLabel: string
    serviceName: string
    serviceRoute: RouteLocationRaw
    // the bindings as the protocol shows them: name and value
    bindings: [string, unknown][]
}>()
</script>

<template>
    <detail-header kind="Server Name" :name="server.name" :type="type"
        :title="server.title" :summary="server.summary" :description="server.description">
        <detail-fact :label="serviceLabel">
            <router-link :to="serviceRoute">{{ serviceName }}</router-link>
        </detail-fact>
        <detail-fact v-if="server.protocol" label="Protocol">{{ server.protocol }}</detail-fact>
        <detail-fact label="Host">{{ server.host }}</detail-fact>
    </detail-header>

    <detail-section v-if="bindings.length > 0" title="Bindings">
        <div class="table-responsive-sm">
            <table class="table dataTable" aria-label="Bindings">
                <thead>
                    <tr>
                        <th scope="col" class="text-left col-4">Name</th>
                        <th scope="col" class="text-left col">Value</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="[name, value] in bindings" :key="name">
                        <td>{{ name }}</td>
                        <td>{{ value }}</td>
                    </tr>
                </tbody>
            </table>
        </div>
    </detail-section>

    <detail-section v-if="server.tags && server.tags.length > 0" title="Tags">
        <div class="table-responsive-sm">
            <table class="table dataTable" aria-label="Tags">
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
    </detail-section>
</template>
