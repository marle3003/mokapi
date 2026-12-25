import { computed, ref, toValue, watch, type MaybeRefOrGetter, type Ref } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import { usePrettyText } from '@/composables/usePrettyText'
import type { KafkaChannelResult, KafkaClientResult, KafkaGroupResult, KafkaTopicResult } from '@/types/dashboard'

export function useKafka() {

    function formatAddress(address: string): string {
        if (!address) {
            return address
        }
        return address.replace('[::1]', 'localhost')
    }

    return {
        formatAddress
    }
}

export function useChannel(service: MaybeRefOrGetter<KafkaService | undefined>, name: string) {
  const { dashboard } = useDashboard()

  const channelResult = ref<KafkaChannelResult | null>(null)
  const topicResult = ref<KafkaTopicResult | null>(null)

  const info = computed(() => {
    const s = toValue(service)
    if (!s || !name) {
        return null
    }
    for (const t of s.topics ?? []) {
        if (t.name === name) {
            return { channel: t }
        }
        const instance = t.instances?.find(x => x.name === name)
        if (instance) {
            return { 
                channel: t, instance
            }
        }
    }
    return null
  })

  watch([dashboard], ([db], _, onCleanup) => {
    channelResult.value = null
    topicResult.value = null

    const s = toValue(service)
    if (!name || !s || !info.value) {
        return
    }
    
    const res = db.getKafkaChannel(s.name, info.value.channel.name)
    channelResult.value = res

    const isTopic = info.value?.instance || (info.value?.channel.parameters?.length ?? 0) == 0
    if (isTopic) {
        const resTopic = db.getKafkaTopic(s.name, name)
        topicResult.value = resTopic
    }

    onCleanup(() => res.close())
  }, { immediate: true })
  

  const channel = computed(() => channelResult.value?.channel as KafkaChannel | undefined)
  const topic = computed(() => topicResult.value?.topic as KafkaTopic | undefined)

  return { channel, instance: info.value?.instance, topic }
}

// A record of the cluster that has a page of its own (group, client), with what the page needs to tell
// "not there yet" from "not there": `isLoading` is true until the answer has arrived.
function useKafkaRecord<T, R extends { isLoading: Ref<boolean>, close: () => void }>(
  open: (db: ReturnType<typeof useDashboard>['dashboard']['value']) => R,
  recordOf: (result: R) => Ref<T | null>,
) {
  const { dashboard } = useDashboard()
  const record = ref<T | null>(null)
  const isLoading = ref(true)

  watch(() => dashboard.value, (db, _, onCleanup) => {
    const result = open(db)
    const stop = watch(() => [recordOf(result).value, result.isLoading.value] as const, ([value, loading]) => {
      record.value = value as T | null
      isLoading.value = loading
    }, { immediate: true })
    onCleanup(() => {
      stop()
      result.close()
    })
  }, { immediate: true })

  return { record, isLoading }
}

export function useKafkaGroup(serviceName: string, groupName: string) {
  const { record, isLoading } = useKafkaRecord<KafkaGroup, KafkaGroupResult>(db => db.getKafkaGroup(serviceName, groupName), result => result.group)
  return { group: record, isLoading }
}

export function useKafkaClient(serviceName: string, clientId: string) {
  const { record, isLoading } = useKafkaRecord<KafkaClient, KafkaClientResult>(db => db.getKafkaClient(serviceName, clientId), result => result.client)
  return { client: record, isLoading }
}

export function formatKey(json: string | null | undefined): string {
  if (json == null) return 'null'
  try {
    const v = JSON.parse(json)
    if (typeof v === 'string') return v
    if (v === null) return 'null'
    if (typeof v === 'object') return JSON.stringify(v)
    return String(v)   // number, boolean
  } catch {
    return json
  }
}

// The key of a message as the log and the message view show it: a text value without JSON quotes,
// a binary key decoded as text, no key as an empty string.
export function messageKey(key: KafkaValue | null | undefined): string {
  if (!key) {
    return ''
  }
  if (key.value) {
    return formatKey(key.value)
  }
  if (key.binary) {
    return usePrettyText().fromBinary(key.binary)
  }
  return ''
}
