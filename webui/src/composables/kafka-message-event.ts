import { computed, shallowRef, toValue, watch, type MaybeRefOrGetter } from 'vue'
import { findChannel } from '@/composables/channel'
import { useDashboard } from '@/composables/dashboard'
import { messageValue, rawValue, unmatchedMessage } from '@/composables/message-value'

// A recorded Kafka message by id, with the value shown the way its message configuration (content
// type, Avro) says. Used by the full view of a message and by the detail panel of the message log.
export function useKafkaMessageEvent(id: MaybeRefOrGetter<string>) {
    const { dashboard } = useDashboard()

    const res = shallowRef<ReturnType<typeof dashboard.value.getEvent>>()
    const event = computed(() => res.value?.event.value)
    const isLoading = computed(() => res.value?.isLoading.value ?? true)

    watch([dashboard, () => toValue(id)], ([db, eventId], _, onCleanup) => {
        const r = db.getEvent(eventId)
        res.value = r
        onCleanup(() => r.close())
    }, { immediate: true })

    const data = computed(() => event.value ? <KafkaMessageData>event.value.data : undefined)

    // a rejected message without messageId belongs to no configuration, its topic may not even exist
    const isUnmatched = computed(() => !!data.value?.error && !data.value.messageId)

    // only a rejected message can name a topic that doesn't exist, which then has no page to link to
    const serviceRes = shallowRef<ReturnType<typeof dashboard.value.getService>>()
    watch(
        () => data.value?.error ? event.value?.traits.name : undefined,
        (serviceName, _, onCleanup) => {
            if (!serviceName) {
                serviceRes.value = undefined
                return
            }
            const r = dashboard.value.getService(serviceName, 'kafka')
            serviceRes.value = r
            onCleanup(() => r.close())
        },
        { immediate: true }
    )
    const topicMissing = computed(() => {
        const service = serviceRes.value?.service.value as KafkaService | null | undefined
        return !!data.value?.error && !findChannel(service?.topics, event.value?.traits.topic)
    })

    const channelRes = shallowRef<ReturnType<typeof dashboard.value.getKafkaChannel>>()
    watch(
        () => event.value && !isUnmatched.value ? `${event.value.traits.name}::${event.value.traits.topic}` : undefined,
        (topicKey, _, onCleanup) => {
            if (!topicKey || !event.value) {
                channelRes.value = undefined
                return
            }
            const r = dashboard.value.getKafkaChannel(event.value.traits.name, event.value.traits.topic)
            channelRes.value = r
            onCleanup(() => r.close())
        },
        { immediate: true }
    )
    const channel = computed(() => channelRes.value?.channel.value as KafkaChannel | undefined)

    const messageConfig = computed(() => {
        if (!channel.value || !data.value) {
            return undefined
        }
        const messageId = data.value.messageId
        if (!messageId) {
            console.error('missing messageId in Kafka event log')
            return undefined
        }
        return channel.value.messages[messageId]
    })

    const message = computed(() => {
        if (!data.value) {
            return undefined
        }
        if (isUnmatched.value) {
            return { ...messageValue(unmatchedMessage, { value: rawValue(data.value.message) }), keyType: undefined }
        }
        if (!channel.value) {
            return undefined
        }
        if (!messageConfig.value) {
            console.error('resolve message failed')
            return undefined
        }
        return {
            ...messageValue(messageConfig.value, data.value.message),
            keyType: messageConfig.value.key?.schema.type,
        }
    })

    const hasActions = computed(() => (data.value?.actions?.length ?? 0) > 0)

    return { event, data, isLoading, message, hasActions, topicMissing }
}
