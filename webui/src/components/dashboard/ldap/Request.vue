<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import DetailLoadNotice from '../DetailLoadNotice.vue'
import { useRequestEvent } from '@/composables/request-event'
import RequestLayout from '../RequestLayout.vue'
import Actions from '../Actions.vue'
import RequestSummary from './RequestSummary.vue'
import { ldapRequestTypes } from './requests/request-types'
import { eventBreadcrumb, useBreadcrumb } from '@/composables/breadcrumb'

const route = useRoute()
const { event, data, state, retry } = useRequestEvent<LdapEventData>(() => route.params.id as string)
useBreadcrumb(() => event.value ? eventBreadcrumb('ldap', event.value.traits, route, 'Request') : [])
const type = computed(() => data.value ? ldapRequestTypes[data.value.request.operation] : undefined)
const hasActions = computed(() => (data.value?.actions?.length ?? 0) > 0)
</script>

<template>
    <detail-load-notice :state="state" subject="LDAP request" :has-data="!!event" event @retry="retry" />
    <div v-if="event && data">
        <request-layout>
            <template #head>
                <request-summary :event="event" :data="data" />
            </template>
            <template v-if="type?.request" #request>
                <component :is="type.request" :request="data.request" />
            </template>
            <template v-if="hasActions" #handlers>
                <actions :actions="data.actions" />
            </template>
            <template v-if="type?.response" #response>
                <component :is="type.response" :response="data.response" />
            </template>
        </request-layout>
    </div>

</template>
