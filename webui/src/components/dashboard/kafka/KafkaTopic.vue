<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import KafkaGroups from './KafkaGroups.vue'
import KafkaMessages from './KafkaMessages.vue'
import KafkaPartition from './KafkaPartition.vue'
import TopicConfig from './TopicConfig.vue'
import DetailHeader from '../DetailHeader.vue'
import DetailNotFound from '../DetailNotFound.vue'
import ServiceTabs from '../ServiceTabs.vue'
import TemplateName from '../TemplateName.vue'
import { getRouteName } from '@/composables/dashboard';
import ChannelInstanceView from '@/components/dashboard/asyncapi/ChannelInstanceView.vue'
import { findChannel } from '@/composables/channel'
import { useBreadcrumb } from '@/composables/breadcrumb.ts'
import { useChannel } from '@/composables/kafka.ts'
import type { ServiceTab } from '@/composables/service-tabs'

const props = defineProps<{
    service: KafkaService,
}>()

const route = useRoute();

const topicName = route.params.topic?.toString()
const { channel, topic, instance } = useChannel(() => props.service, topicName)
// the service lists the topic as soon as it is loaded, the channel itself comes with its own request
const known = computed(() => findChannel(props.service.topics, topicName) !== null)

const tabs = computed<ServiceTab[]>(() => [
  { id: 'messages', label: 'Messages' },
  ...(topic.value ? [{ id: 'partitions', label: 'Partitions' }, { id: 'groups', label: 'Groups' }] : []),
  { id: 'configs', label: 'Configs' },
])

const isTemplate = computed(() => !instance && (channel.value?.instances?.length ?? -1) >= 0)
useBreadcrumb(() => {
  if (!channel.value) return []
  return instance
    ? [
        {
          text: channel.value.name, to: {
            name: getRouteName('kafkaTopic').value,
            params: { service: props.service.name, topic: channel.value.name }
          }
        },
       { text: instance.name }
      ]
    : [{ text: channel.value.name }]
})
</script>

<template>
  <div v-if="channel">
    <detail-header :kind="isTemplate ? 'Topic Template' : 'Topic'" :name="isTemplate ? channel.name : topicName" type="Kafka"
      :title="channel.title" :summary="channel.summary" :description="channel.description">
      <template v-if="isTemplate" #name>
        <template-name :name="channel.name" />
      </template>
    </detail-header>

    <service-tabs :tabs="tabs" selection-key="message" label="Topic Data">
      <template #messages>
        <template v-if="channel.instances && !instance">
          <channel-instance-view
            :service-name="service.name" :channel="channel" :instances="channel.instances"
            instances-label="Topics" instance-label="Topic" channel-route="kafkaTopic" />
          <kafka-messages :service="service" :address-name="channel.name" />
        </template>
        <kafka-messages v-else :service="service" :address-name="channel.name" :instance-name="instance?.name ?? ''" />
      </template>
      <template #partitions>
        <kafka-partition v-if="topic" :topic="topic" />
      </template>
      <template #groups>
        <kafka-groups v-if="topic" :service="service" :topic="topic" />
      </template>
      <template #configs>
        <topic-config :channel="channel" />
      </template>
    </service-tabs>
  </div>
  <detail-not-found v-else-if="!known" :subject="`Kafka topic &quot;${topicName}&quot;`" />
</template>
