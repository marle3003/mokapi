<script setup lang="ts">
import { computed } from 'vue';
import DetailLoadNotice from '../DetailLoadNotice.vue'
import { useRoute } from '@/router';
import { useRequestEvent } from '@/composables/request-event';
import RequestLayout from '../RequestLayout.vue';
import RequestHead from './requests/RequestHead.vue';
import { kafkaRequestTypes } from './requests/request-types';
import { eventBreadcrumb, useBreadcrumb } from '@/composables/breadcrumb';

const route = useRoute();
const { event, data, state, retry } = useRequestEvent<KafkaRequestLog>(() => route.params.id as string)
useBreadcrumb(() => event.value ? eventBreadcrumb('kafka', event.value.traits, route, 'Request') : [])
const type = computed(() => data.value ? kafkaRequestTypes[data.value.header.requestKey] : undefined)
</script>

<template>
    <detail-load-notice :state="state" subject="Kafka request" :has-data="!!event" event @retry="retry" />
    <div v-if="event && data">
        <request-layout>
            <template #head>
                <request-head :header="data.header" :time="event.time" />
            </template>
            <template v-if="type" #request>
                <component :is="type.request" :version="data.header.version" :request="data.request" />
            </template>
            <template v-if="type" #response>
                <component :is="type.response" :version="data.header.version" :request="data.request" :response="data.response" />
            </template>
        </request-layout>
    </div>
</template>
