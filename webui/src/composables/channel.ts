import { computed, type MaybeRefOrGetter, toValue } from 'vue'
import { useRoute } from 'vue-router'
import { useRouter } from '@/router'

export function useChannel<C extends BaseChannel, S extends BaseChannelService<C> | BaseTopicService<C>>(
  service: MaybeRefOrGetter<S | undefined>
) {
  const route = useRoute()
  const channelName = computed(() => route.params.channel?.toString() ?? route.params.topic?.toString() )

  const channels = computed<C[]>(() => {
    const s = toValue(service)
    if (!s) {
      return []
    }
    if ('channels' in s) {
      return s.channels ?? []
    }
    if ('topics' in s) {
      return s.topics ?? []
    }
    return []
  })

  const data = computed(() => findChannel(channels.value, channelName.value))

  return { data, channelName }
}

// The channel or topic that has a page under `name`: its own or that of an instance of a template.
export function findChannel<C extends { name: string, instances?: ChannelInstance[] }>(
  channels: C[] | undefined, name: string | undefined
): { channel: C, instance?: ChannelInstance } | null {
  for (const channel of channels ?? []) {
    if (channel.name === name) return { channel }
    const instance = channel.instances?.find(x => x.name === name)
    if (instance) return { channel, instance }
  }
  return null
}

export function splitTemplate(name: string) {
  return name.split(/(\{[^}]+\})/).filter(Boolean)
    .map(text => ({ text, param: text.startsWith('{') }))
}

export function instanceCount(channel: { instances?: ChannelInstance[] }) {
  return channel.instances?.length ?? 0
}

export function useHashTab(defaultTab: string) {
  const route = useRoute()
  const router = useRouter()
  const activeTab = computed(() => route.hash ? route.hash.slice(1) : defaultTab)
  const setTab = (tab: string) => router.replace({ hash: `#${tab}` })
  return { activeTab, setTab }
}