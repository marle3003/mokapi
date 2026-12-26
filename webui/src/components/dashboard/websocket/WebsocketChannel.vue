<script setup lang="ts">
import ChannelView from '@/components/dashboard/asyncapi/ChannelView.vue'
import ChannelInstanceView from '@/components/dashboard/asyncapi/ChannelInstanceView.vue'
import DetailNotFound from '../DetailNotFound.vue'
import WebsocketMessages from './WebsocketMessages.vue'
import WebsocketChannelConfig from './WebsocketChannelConfig.vue'
import { getRouteName } from '@/composables/dashboard'
import { useChannel } from '@/composables/channel.ts'

const props = defineProps<{
  service?: WebsocketService,
  // the name of the channel, or of an instance of a template
  name: string,
}>()

const { data } = useChannel<WebsocketChannel, WebsocketService>(() => props.service, () => props.name)
</script>

<template>
  <channel-view v-if="service && data"
    :channel="data.channel" :instance="data.instance"
    :pin-to="{ name: getRouteName('websocketChannel').value, params: { service: service.name, channel: name } }"
    api-label="WebSocket" channel-label="Path" template-label="Path Template">
    <template #messages>
      <template v-if="data.channel.instances && !data.instance">
        <channel-instance-view v-if="data.channel.instances"
          :service-name="service.name" :channel="data.channel" :instances="data.channel.instances"
          instances-label="Paths" instance-label="Path" channel-route="websocketChannel">
        </channel-instance-view>
        <websocket-messages :service="service" :address-name="name" />
      </template>
      <websocket-messages v-else :service="service" :address-name="data.channel.name" :instance-name="data.instance?.name" />
    </template>
    <template #config>
      <websocket-channel-config :channel="data.channel" />
    </template>
  </channel-view>
  <detail-not-found v-else-if="service" :subject="`WebSocket channel &quot;${name}&quot;`" />
</template>