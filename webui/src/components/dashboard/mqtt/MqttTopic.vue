<script setup lang="ts">
import { computed } from 'vue'
import ChannelView from '@/components/dashboard/asyncapi/ChannelView.vue'
import ChannelInstanceView from '@/components/dashboard/asyncapi/ChannelInstanceView.vue'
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
const serviceRoute = computed(() => ({
  name: getRouteName('mqttService').value,
  params: { service: props.service?.name },
}))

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
    api-label="MQTT" service-label="Cluster"
    channel-label="Topic" template-label="Topic Template"
    :service-route="serviceRoute">
    <template #messages>
      <template v-if="data.channel.instances && !data.instance">
        <channel-instance-view v-if="data.channel.instances"
          :service-name="service.name" :channel="data.channel" :instances="data.channel.instances"
          instances-label="Topics" instance-label="Topic" channel-route="mqttTopic">
        </channel-instance-view>
        <div class="card-group">
          <messages :service="service" :address-name="channelName" />
        </div>
      </template>
      <div v-else class="card-group">
        <messages :service="service" :address-name="data.channel.name" :instance-name="data.instance?.name" />
      </div>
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
                <td>{{ formatBindings(operation.bindings) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
      <topic-config :topic="data.channel" />
    </template>
  </channel-view>
</template>