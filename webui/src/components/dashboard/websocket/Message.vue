<script setup lang="ts">
import { useRoute } from "@/router";
import SourceView from '../SourceView.vue'
import DetailHeader from '../DetailHeader.vue'
import DetailLoadNotice from '../DetailLoadNotice.vue'
import DetailSection from '../DetailSection.vue'
import Actions from '../Actions.vue'
import WebsocketValidationErrors from "./WebsocketValidationErrors.vue";
import MessageSummary from './message/MessageSummary.vue'
import MessageDetails from './message/MessageDetails.vue'
import { useWebsocketMessageEvent } from '@/composables/websocket-message-event'
import { eventBreadcrumb, useBreadcrumb } from '@/composables/breadcrumb'

const route = useRoute();
const { event, data, state, retry, channel, message, value, hasActions, isClientAvailable } = useWebsocketMessageEvent(() => route.params.id as string)
useBreadcrumb(() => event.value ? eventBreadcrumb('websocket', event.value.traits, route, 'Message') : [])
</script>

<template>
  <detail-load-notice :state="state" subject="WebSocket message" :has-data="!!event" event @retry="retry" />
  <div v-if="event && data">
    <detail-header label="Meta">
      <message-summary :event="event" :data="data" />
      <message-details :event="event" :data="data" :content-type="message?.contentTypeTitle"
        :client-known="!!data.client && isClientAvailable(data.client.id)" />
    </detail-header>

    <websocket-validation-errors v-if="data.validationErrors" :validationErrors="data.validationErrors" :channel="channel" :value="data.message.value" />

    <detail-section v-if="hasActions" title="Event Handlers">
      <actions :actions="data.actions" />
    </detail-section>

    <detail-section v-if="value" title="Value">
      <source-view :source="value.source" :content-type="value.contentType"
        :content-type-title="value.contentTypeTitle" :hide-content-type="value.hideContentType" />
    </detail-section>
  </div>
</template>
