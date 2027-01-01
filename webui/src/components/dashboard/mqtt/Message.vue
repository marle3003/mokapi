<script setup lang="ts">
import { useRoute } from '@/router'
import SourceView from '../SourceView.vue'
import DetailHeader from '../DetailHeader.vue'
import DetailLoadNotice from '../DetailLoadNotice.vue'
import DetailSection from '../DetailSection.vue'
import Actions from '../Actions.vue'
import MessageSummary from './message/MessageSummary.vue'
import MessageDetails from './message/MessageDetails.vue'
import MessageError from '../MessageError.vue'
import ValidationErrorsSection from '../ValidationErrorsSection.vue'
import { useMqttMessageEvent } from '@/composables/mqtt-message-event'
import { eventBreadcrumb, useBreadcrumb } from '@/composables/breadcrumb'

const route = useRoute()
const { event, data, state, retry, message, hasActions, topicMissing } = useMqttMessageEvent(() => route.params.id as string)
useBreadcrumb(() => event.value ? eventBreadcrumb('mqtt', event.value.traits, route, 'Message', topicMissing.value) : [])
</script>

<template>
  <detail-load-notice :state="state" subject="MQTT message" :has-data="!!event" event @retry="retry" />
  <div v-if="event && data">
    <detail-header label="Meta">
      <message-summary :event="event" :data="data" :topic-missing="topicMissing" />
      <message-details :event="event" :data="data" :content-type="message?.contentTypeTitle" />
    </detail-header>

    <!-- the violations of a message rejected by its schema say more than the text of the error -->
    <validation-errors-section v-if="data.validationErrors" :errors="data.validationErrors" :total="data.validationErrorCount" />
    <message-error v-else-if="data.error" :error="data.error" />

    <detail-section v-if="hasActions" title="Event Handlers">
      <actions :actions="data.actions" />
    </detail-section>

    <detail-section title="Value">
      <source-view v-if="message" :source="message.source" :content-type="message.contentType"
        :content-type-title="message.contentTypeTitle" />
    </detail-section>
  </div>
</template>
