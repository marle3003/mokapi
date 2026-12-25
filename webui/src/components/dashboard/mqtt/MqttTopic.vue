<script setup lang="ts">
import ChannelView from '@/components/dashboard/asyncapi/ChannelView.vue'
import ChannelInstanceView from '@/components/dashboard/asyncapi/ChannelInstanceView.vue'
import DetailNotFound from '../DetailNotFound.vue'
import Messages from './MqttMessages.vue'
import TopicConfig from './MqttTopicConfig.vue'
import { getRouteName } from '@/composables/dashboard'
import { useChannel } from '@/composables/channel.ts'
import { useBreadcrumb } from '@/composables/breadcrumb.ts'
import { formatBindings, sortOperations } from '@/composables/mqtt-bindings'

const props = defineProps<{
  service?: MqttService,
}>()

const { data, channelName } = useChannel<MqttTopic, MqttService>(() => props.service)

useBreadcrumb(() => {
  if (!data.value) return []
  const { channel, instance } = data.value
  return instance
    ? [
        { 
          text: channel.name, to: { 
            name: getRouteName('mqttTopic').value,
            params: { service: props.service?.name, topic: channel.name }
          }
        },
       { text: instance.name }
      ]
    : [{ text: channel.name }]
})
</script>

<template>
  <channel-view v-if="service && data"
    :channel="data.channel" :instance="data.instance"
    api-label="MQTT" channel-label="Topic" template-label="Topic Template">
    <template #messages>
      <template v-if="data.channel.instances && !data.instance">
        <channel-instance-view v-if="data.channel.instances"
          :service-name="service.name" :channel="data.channel" :instances="data.channel.instances"
          instances-label="Topics" instance-label="Topic" channel-route="mqttTopic">
        </channel-instance-view>
        <messages :service="service" :address-name="channelName" />
      </template>
      <messages v-else :service="service" :address-name="data.channel.name" :instance-name="data.instance?.name" />
    </template>
    <template #config>
      <section v-if="data.channel.operations?.length" class="mb-4" aria-labelledby="operations">
        <p id="operations" class="label">Operations</p>
        <div class="table-responsive-sm">
          <table class="table dataTable" aria-labelledby="operations">
            <thead>
              <tr>
                <th scope="col" class="text-left col-3">Name</th>
                <th scope="col" class="text-left col-2">Action</th>
                <th scope="col" class="text-left col">Bindings</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="operation in sortOperations(data.channel.operations)" :key="operation.name">
                <td>{{ operation.name }}</td>
                <td>{{ operation.action }}</td>
                <td class="text-break">{{ formatBindings(operation.bindings) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
      <topic-config :topic="data.channel" />
    </template>
  </channel-view>
  <detail-not-found v-else-if="service" :subject="`MQTT topic &quot;${channelName}&quot;`" />
</template>