<script setup lang="ts">
import SchemaExpand from '../../SchemaExpand.vue'
import SchemaValidate from '../../SchemaValidate.vue'
import ValidationErrors from '../../ValidationErrors.vue'

// A WebSocket message is invalid if it matches none of the messages of its channel: the violations per
// message id, all of them open. With the channel, each id has its expected schema and the validator.
defineProps<{
    errors: Record<string, ValidationError[]>
    // by message id, only for the ids whose list was cut
    counts?: Record<string, number>
    channel?: WebsocketChannel
    // the message as it was received, which the validator starts with
    value?: string
}>()
</script>

<template>
    <div class="message-validation-errors">
        <validation-errors v-for="(violations, messageId) in errors" :key="messageId" :heading="String(messageId)"
            :errors="violations" :total="counts?.[messageId]">
            <template v-if="channel?.messages[messageId]" #actions>
                <schema-expand label="Schema" :schema="channel.messages[messageId].payload" :title="'Value - ' + channel.name"
                    :source="{ filename: channel.name + '-message.json' }" />
                <schema-validate :title="'Value Validator - ' + channel.name" :schema="channel.messages[messageId].payload"
                    :source="{ preview: { content: value ?? '', contentType: channel.messages[messageId].contentType, contentTypeTitle: channel.messages[messageId].contentType, description: '' } }"
                    :example-enabled="false" />
            </template>
        </validation-errors>
    </div>
</template>

<style scoped>
.message-validation-errors {
    display: flex;
    flex-direction: column;
    gap: 0.9rem;
}
</style>
