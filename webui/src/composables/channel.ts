import { computed, type MaybeRefOrGetter, toValue } from 'vue'
import type { ServiceTab } from '@/composables/service-tabs'

// The channel or topic of a service that has a page under `name` (see `findChannel`). The name comes from the view
// that shows it, so the view does not depend on a route.
export function useChannel<C extends BaseChannel, S extends BaseChannelService<C> | BaseTopicService<C>>(
  service: MaybeRefOrGetter<S | undefined>,
  name: MaybeRefOrGetter<string | undefined>
) {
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

  const data = computed(() => findChannel(channels.value, toValue(name)))

  return { data }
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

// What the message log of a topic or channel is told about its place (see `MessageLogProps`): an instance of a template
// is the instance of its template. None for a name that the service doesn't have.
export function logAddress(channels: { name: string, instances?: ChannelInstance[] }[] | undefined, name: string | undefined) {
  const found = findChannel(channels, name)
  return found ? { addressName: found.channel.name, instanceName: found.instance?.name } : undefined
}

export function splitTemplate(name: string) {
  return name.split(/(\{[^}]+\})/).filter(Boolean)
    .map(text => ({ text, param: text.startsWith('{') }))
}

// The sub tabs of the page of a topic or channel. They come from the service and not from what the page loads
// later, so that a link with `#tab-partitions` shows Partitions at once, and the list can tell whether the next
// topic has the tab that the open one shows.
export const channelTabs: ServiceTab[] = [{ id: 'messages', label: 'Messages' }, { id: 'config', label: 'Config' }]

// A Kafka topic has partitions and groups, a template of topics has neither. An instance is a topic.
export function kafkaTopicTabs(found: { channel: { name: string, parameters?: unknown[] }, instance?: unknown } | null): ServiceTab[] {
  const isTopic = !!found && (!!found.instance || !found.channel.parameters?.length)
  return [
    { id: 'messages', label: 'Messages' },
    ...(isTopic ? [{ id: 'partitions', label: 'Partitions' }, { id: 'groups', label: 'Groups' }] : []),
    { id: 'configs', label: 'Configs' },
  ]
}
