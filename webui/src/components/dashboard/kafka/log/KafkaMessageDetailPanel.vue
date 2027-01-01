<script setup lang="ts">
import { computed } from 'vue'
import LogDetailPanel from '../../log/LogDetailPanel.vue'
import LogTabs from '../../log/LogTabs.vue'
import ValidationErrors from '../../ValidationErrors.vue'
import SourceView from '../../SourceView.vue'
import Actions from '../../Actions.vue'
import MessageHeaderTable from '../MessageHeaderTable.vue'
import MessageSummary from '../message/MessageSummary.vue'
import MessageDetails from '../message/MessageDetails.vue'
import FailureBox from '../../log/FailureBox.vue'
import { getRouteName } from '@/composables/dashboard'
import { useMessageTabs } from '@/composables/message-tabs'
import { errorTabCounts, summarizedFailure } from '@/composables/validation-errors'
import { useKafkaMessageEvent } from '@/composables/kafka-message-event'

const props = defineProps<{ messageId: string }>()
defineEmits<{ close: [] }>()

const { event, data, state, retry, message: value, hasActions, topicMissing } = useKafkaMessageEvent(() => props.messageId)

const { tabs, activeTab } = useMessageTabs(['Value', 'Headers', 'Details'], () => !!data.value?.validationErrors)
const tabCounts = computed(() => errorTabCounts(data.value))
</script>

<template>
    <log-detail-panel label="Message details" :full-view="{ name: getRouteName('kafkaMessage').value, params: { id: messageId } }"
        :state="state" subject="Kafka message" :has-data="!!event" @retry="retry"
        @close="$emit('close')">
        <template v-if="event && data">
            <failure-box v-if="event.failure" :failure="summarizedFailure(event)!" />

            <div class="card">
                <div class="card-body">
                    <message-summary :event="event" :data="data" :topic-missing="topicMissing" />
                </div>
            </div>

            <log-tabs v-model="activeTab" :tabs="tabs" :counts="tabCounts" />
            <div class="log-detail-content" role="tabpanel">
                <template v-if="activeTab === 'Value'">
                    <source-view v-if="value" :source="value.source" :content-type="value.contentType"
                        :content-type-title="value.contentTypeTitle" />
                </template>
                <template v-else-if="activeTab === 'Headers'">
                    <message-header-table :headers="data.headers" />
                </template>
                <validation-errors v-else-if="activeTab === 'Errors'" :errors="data.validationErrors!" :total="data.validationErrorCount" />
                <template v-else>
                    <div class="card">
                        <div class="card-body">
                            <message-details :event="event" :data="data" :key-type="value?.keyType" :content-type="value?.contentTypeTitle" />
                        </div>
                    </div>
                    <template v-if="hasActions">
                        <p class="label mt-3">Event Handlers</p>
                        <actions :actions="data.actions" />
                    </template>
                </template>
            </div>
        </template>
    </log-detail-panel>
</template>
