<script setup lang="ts">
import LogDetailPanel from '../../log/LogDetailPanel.vue'
import LogTabs from '../../log/LogTabs.vue'
import SourceView from '../../SourceView.vue'
import Actions from '../../Actions.vue'
import MessageSummary from '../message/MessageSummary.vue'
import MessageDetails from '../message/MessageDetails.vue'
import MessageValidationErrors from '../message/MessageValidationErrors.vue'
import FailureBox from '../../log/FailureBox.vue'
import { getRouteName } from '@/composables/dashboard'
import { useMessageTabs } from '@/composables/message-tabs'
import { summarizedFailure } from '@/composables/validation-errors'
import { useWebsocketMessageEvent } from '@/composables/websocket-message-event'

const props = defineProps<{ messageId: string }>()
defineEmits<{ close: [] }>()

const { event, data, state, retry, channel, message: messageConfig, value, hasActions, isClientAvailable } = useWebsocketMessageEvent(() => props.messageId)

const { tabs, activeTab } = useMessageTabs(['Value', 'Details'], () => !!data.value?.validationErrors)
</script>

<template>
    <log-detail-panel label="Message details" :full-view="{ name: getRouteName('websocketMessage').value, params: { id: messageId } }"
        :state="state" subject="WebSocket message" :has-data="!!event" @retry="retry"
        @close="$emit('close')">
        <template v-if="event && data">
            <failure-box v-if="event.failure" :failure="summarizedFailure(event)!" />

            <div class="card">
                <div class="card-body">
                    <message-summary :event="event" :data="data" in-panel />
                </div>
            </div>

            <log-tabs v-model="activeTab" :tabs="tabs" />
            <div class="log-detail-content" role="tabpanel">
                <template v-if="activeTab === 'Value'">
                    <source-view v-if="value" :source="value.source" :content-type="value.contentType"
                        :content-type-title="value.contentTypeTitle" :hide-content-type="value.hideContentType" />
                </template>
                <template v-else-if="activeTab === 'Details'">
                    <div class="card">
                        <div class="card-body">
                            <message-details :event="event" :data="data" :content-type="messageConfig?.contentTypeTitle"
                                :client-known="!!data.client && isClientAvailable(data.client.id)" in-panel />
                        </div>
                    </div>
                    <template v-if="hasActions">
                        <p class="label mt-3">Event Handlers</p>
                        <actions :actions="data.actions" />
                    </template>
                </template>
                <message-validation-errors v-else-if="data.validationErrors" :errors="data.validationErrors"
                    :counts="data.validationErrorCount" :channel="channel" :value="data.message.value" />
            </div>
        </template>
    </log-detail-panel>
</template>
