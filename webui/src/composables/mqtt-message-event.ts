import { computed, shallowRef, watch, type MaybeRefOrGetter } from 'vue'
import { findChannel } from '@/composables/channel'
import { useDashboard } from '@/composables/dashboard'
import { useRequestEvent } from '@/composables/request-event'
import { messageValue, unmatchedMessage } from '@/composables/message-value'

// A recorded MQTT message by id, with the value shown the way its message configuration (content
// type, Avro) says. Used by the full view of a message and by the detail panel of the message log.
export function useMqttMessageEvent(id: MaybeRefOrGetter<string>) {
    const { dashboard } = useDashboard()

    const { event, data, state, retry } = useRequestEvent<MqttMessageData>(id)

    const serviceRes = shallowRef<ReturnType<typeof dashboard.value.getService>>()
    watch(
        () => event.value?.traits.name,
        (serviceName, _, onCleanup) => {
            if (!serviceName) {
                serviceRes.value = undefined
                return
            }
            const r = dashboard.value.getService(serviceName, 'mqtt')
            serviceRes.value = r
            onCleanup(() => r.close())
        },
        { immediate: true }
    )
    // the topic of a template instance is the template: `traits.topic` is its name
    const topic = computed(() => {
        const service = serviceRes.value?.service.value as MqttService | null | undefined
        return service?.topics?.find(t => t.name === event.value?.traits.topic)
    })

    // only a rejected message can name a topic that doesn't exist, which then has no page to link to
    const topicMissing = computed(() => {
        const service = serviceRes.value?.service.value as MqttService | null | undefined
        return !!data.value?.error && !findChannel(service?.topics, event.value?.traits.topic)
    })

    // a rejected message without messageId belongs to no configuration, its topic may not even exist
    const isUnmatched = computed(() => !!data.value?.error && !data.value.messageId)

    const messageConfig = computed(() => {
        if (!topic.value || !data.value) {
            return undefined
        }
        const messageId = data.value.messageId
        if (!messageId) {
            console.error('missing messageId in MQTT event log')
            return undefined
        }
        return topic.value.messages[messageId]
    })

    const message = computed(() => {
        if (!data.value) {
            return undefined
        }
        if (isUnmatched.value) {
            return messageValue(unmatchedMessage, data.value.message)
        }
        if (!topic.value) {
            return undefined
        }
        if (!messageConfig.value) {
            console.error('resolve message failed')
            return undefined
        }
        return messageValue(messageConfig.value, data.value.message)
    })

    const hasActions = computed(() => (data.value?.actions?.length ?? 0) > 0)

    return { event, data, state, retry, topic, message, hasActions, topicMissing }
}
