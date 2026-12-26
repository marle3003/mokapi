<script setup lang="ts">
import { computed } from 'vue';
import DetailLoadNotice from '../DetailLoadNotice.vue'
import { useRoute } from '@/router';
import { useRequestEvent } from '@/composables/request-event';
import RequestLayout from '../RequestLayout.vue';
import RequestHead from './requests/RequestHead.vue';
import { mqttRequestTypes } from './requests/request-types';
import { eventBreadcrumb, useBreadcrumb } from '@/composables/breadcrumb';

const route = useRoute();
const { event, data, state, retry } = useRequestEvent<MqttRequestLog>(() => route.params.id as string)
useBreadcrumb(() => event.value ? eventBreadcrumb('mqtt', event.value.traits, route, 'Request') : [])
const type = computed(() => data.value ? mqttRequestTypes[data.value.type] : undefined)
</script>

<template>
    <detail-load-notice :state="state" subject="MQTT request" :has-data="!!event" event @retry="retry" />
    <div v-if="event && data">
        <request-layout>
            <template #head>
                <request-head :type="data.type" :time="event.time" />
            </template>
            <template v-if="type" #request>
                <component :is="type.request" :request="data.request" />
            </template>
            <template v-if="type?.response" #response>
                <component :is="type.response" :response="data.response" />
            </template>
        </request-layout>
    </div>
</template>
