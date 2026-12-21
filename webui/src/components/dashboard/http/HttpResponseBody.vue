<script setup lang="ts">
import { computed, ref } from 'vue'
import HttpBody from './HttpBody.vue'
import HttpStreamMessages from './HttpStreamMessages.vue'
import { streamFormat } from '../../../../lib/http-stream'

const props = defineProps<{
  // the id of the request event, which is the stream id of the messages
  requestId: string
  contentType: string
  response?: HttpEventResponse
  compact?: boolean
}>()

const tabs = ['Events', 'Raw'] as const
const activeTab = ref<typeof tabs[number]>('Events')

const isStream = computed(() => streamFormat(props.contentType) !== undefined)
</script>

<template>
  <p v-if="!response">No response was received.</p>
  <template v-else-if="isStream">
    <div class="nav card-tabs" role="tablist">
      <button v-for="tab in tabs" :key="tab" type="button" role="tab" :class="{ active: activeTab === tab }"
        :aria-selected="activeTab === tab" @click="activeTab = tab">
        {{ tab }}
      </button>
    </div>
    <div role="tabpanel" :class="{ 'tab-pane': !compact }">
      <http-stream-messages v-if="activeTab === 'Events'" :key="requestId" :request-id="requestId" :content-type="contentType"
        :event-count="response.eventCount" :compact="compact" />
      <http-body v-else :content-type="contentType" :body="response.body" :size="response.size" />
    </div>
  </template>
  <http-body v-else :content-type="contentType" :body="response.body" :size="response.size" />
</template>
