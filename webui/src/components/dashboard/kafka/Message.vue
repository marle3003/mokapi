<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from '@/router'
import SourceView from '../SourceView.vue'
import Loading from '@/components/Loading.vue'
import DetailHeader from '../DetailHeader.vue'
import DetailNotFound from '../DetailNotFound.vue'
import DetailSection from '../DetailSection.vue'
import Actions from '../Actions.vue'
import MessageHeaderTable from './MessageHeaderTable.vue'
import MessageSummary from './message/MessageSummary.vue'
import MessageDetails from './message/MessageDetails.vue'
import MessageError from '../MessageError.vue'
import { useKafkaMessageEvent } from '@/composables/kafka-message-event'
import { eventBreadcrumb, useBreadcrumb } from '@/composables/breadcrumb'

const route = useRoute()
const { event, data, isLoading, message, hasActions, topicMissing } = useKafkaMessageEvent(() => route.params.id as string)
const hasHeaders = computed(() => Object.keys(data.value?.headers ?? {}).length > 0)
useBreadcrumb(() => event.value ? eventBreadcrumb('kafka', event.value.traits, route, 'Message', topicMissing.value) : [])
</script>

<template>
  <div v-if="event && data">
    <detail-header label="Meta">
      <message-summary :event="event" :data="data" :topic-missing="topicMissing" />
      <message-details :event="event" :data="data" :key-type="message?.keyType" :content-type="message?.contentTypeTitle" />
    </detail-header>

    <message-error v-if="data.error" :error="data.error" />

    <detail-section v-if="hasActions" title="Event Handlers">
      <actions :actions="data.actions" />
    </detail-section>

    <detail-section title="Value">
      <source-view v-if="message" :source="message.source" :content-type="message.contentType"
        :content-type-title="message.contentTypeTitle" />
    </detail-section>

    <detail-section title="Headers" :empty="hasHeaders ? undefined : 'This message has no headers.'">
      <message-header-table :headers="data.headers" />
    </detail-section>
  </div>
  <loading v-if="!event && isLoading"></loading>
  <detail-not-found v-else-if="!event && !isLoading" subject="Kafka Message" event />
</template>
