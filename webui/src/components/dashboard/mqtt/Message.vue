<script setup lang="ts">
import { useRoute } from '@/router'
import SourceView from '../SourceView.vue'
import Loading from '@/components/Loading.vue'
import DetailHeader from '../DetailHeader.vue'
import DetailNotFound from '../DetailNotFound.vue'
import DetailSection from '../DetailSection.vue'
import Actions from '../Actions.vue'
import MessageSummary from './message/MessageSummary.vue'
import MessageDetails from './message/MessageDetails.vue'
import MessageError from '../MessageError.vue'
import { useMqttMessageEvent } from '@/composables/mqtt-message-event'
import { eventBreadcrumb, useBreadcrumb } from '@/composables/breadcrumb'

const route = useRoute()
const { event, data, isLoading, message, hasActions, topicMissing } = useMqttMessageEvent(() => route.params.id as string)
useBreadcrumb(() => event.value ? eventBreadcrumb('mqtt', event.value.traits, route, 'Message', topicMissing.value) : [])
</script>

<template>
  <div v-if="event && data">
    <detail-header label="Meta">
      <message-summary :event="event" :data="data" :topic-missing="topicMissing" />
      <message-details :event="event" :data="data" :content-type="message?.contentTypeTitle" />
    </detail-header>

    <message-error v-if="data.error" :error="data.error" />

    <detail-section v-if="hasActions" title="Event Handlers">
      <actions :actions="data.actions" />
    </detail-section>

    <detail-section title="Value">
      <source-view v-if="message" :source="message.source" :content-type="message.contentType"
        :content-type-title="message.contentTypeTitle" />
    </detail-section>
  </div>
  <loading v-if="!event && isLoading"></loading>
  <detail-not-found v-else-if="!event && !isLoading" subject="MQTT Message" event />
</template>
