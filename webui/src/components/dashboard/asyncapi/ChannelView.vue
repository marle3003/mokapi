<!-- components/dashboard/ChannelView.vue -->
<script setup lang="ts" generic="Channel extends BaseChannel">
import { computed } from 'vue'
import DetailHeader from '../DetailHeader.vue'
import ServiceTabs from '../ServiceTabs.vue'
import TemplateName from '../TemplateName.vue'
import type { ServiceTab } from '@/composables/service-tabs'

// The view of a topic or channel of an AsyncAPI service (MQTT, WebSocket): the header, then the tabs Messages
// and Config. The protocol fills the slots `messages` and `config`.
const props = withDefaults(defineProps<{
  channel: Channel
  instance?: ChannelInstance
  apiLabel: string                 // 'MQTT' | 'WebSocket'
  channelLabel?: string           // 'Topic' | 'Path'
  templateLabel?: string           // 'Topic Template' | 'Path Template'
}>(), {
  channelLabel: 'Channel',
  templateLabel: 'Channel Template',
})

const tabs: ServiceTab[] = [{ id: 'messages', label: 'Messages' }, { id: 'config', label: 'Config' }]

const isTemplate = computed(() => !props.instance && !!props.channel.parameters)
const label = computed(() => {
  const hasParams = (props.channel.parameters?.length ?? 0) > 0
  if (hasParams && !props.instance) {
    return props.templateLabel
  }
  return props.channelLabel
})
</script>

<template>
  <detail-header :kind="label" :name="instance?.name ?? channel.name" :type="apiLabel"
    :title="channel.title" :summary="channel.summary" :description="channel.description">
    <template v-if="isTemplate" #name>
      <template-name :name="channel.name" />
    </template>
  </detail-header>

  <service-tabs :tabs="tabs" selection-key="message" label="Channel Data">
    <template #messages><slot name="messages" /></template>
    <template #config><slot name="config" /></template>
  </service-tabs>
</template>
