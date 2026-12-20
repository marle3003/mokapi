<script setup lang="ts">
import { computed, ref } from 'vue'
import HttpBody from './HttpBody.vue'
import {
  expandedContentType,
  formatOffset,
  hasSseColumns,
  isStreamCutOff,
  oneLine,
  streamCutOffHint,
} from '@/composables/http-stream-events'

const props = defineProps<{
  contentType: string
  response?: HttpEventResponse
}>()

const tabs = ['Events', 'Raw'] as const
const activeTab = ref<typeof tabs[number]>('Events')
const expanded = ref(new Set<number>())

const events = computed(() => props.response?.events)
const showSseColumns = computed(() => hasSseColumns(events.value ?? []))
const cutOff = computed(() => props.response?.size !== undefined && isStreamCutOff(props.response.size, props.response.body))
const columnCount = computed(() => showSseColumns.value ? 5 : 3)

function toggle(index: number) {
  if (!expanded.value.delete(index)) {
    expanded.value.add(index)
  }
}
</script>

<template>
  <p v-if="!response">No response was received.</p>
  <template v-else-if="events">
    <div class="nav card-tabs" role="tablist">
      <button v-for="tab in tabs" :key="tab" type="button" role="tab" :class="{ active: activeTab === tab }"
        :aria-selected="activeTab === tab" @click="activeTab = tab">
        {{ tab }}
      </button>
    </div>
    <div role="tabpanel">
      <template v-if="activeTab === 'Events'">
        <div class="table-responsive">
          <table class="table dataTable selectable" aria-label="Events">
            <thead>
              <tr>
                <th scope="col" class="text-left">#</th>
                <th scope="col" class="text-left">Offset</th>
                <th scope="col" class="text-left" v-if="showSseColumns">Event</th>
                <th scope="col" class="text-left" v-if="showSseColumns">Id</th>
                <th scope="col" class="text-left col-6">Data</th>
              </tr>
            </thead>
            <tbody>
              <template v-for="(e, index) in events" :key="index">
                <tr :aria-expanded="expanded.has(index)" @click="toggle(index)">
                  <td>{{ index + 1 }}</td>
                  <td>{{ formatOffset(e.offset) }}</td>
                  <td v-if="showSseColumns">{{ e.event }}</td>
                  <td v-if="showSseColumns">{{ e.id }}</td>
                  <td class="data">{{ oneLine(e.data) }}</td>
                </tr>
                <tr v-if="expanded.has(index)">
                  <td :colspan="columnCount">
                    <template v-if="e.retry">
                      <p class="label">Retry</p>
                      <p>{{ e.retry }}</p>
                    </template>
                    <http-body :content-type="expandedContentType(e.data)" :body="e.data" />
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
        <p v-if="cutOff" class="mt-2 mb-0 text-secondary">{{ streamCutOffHint }}</p>
      </template>
      <http-body v-else :content-type="contentType" :body="response.body" :size="response.size" />
    </div>
  </template>
  <http-body v-else :content-type="contentType" :body="response.body" :size="response.size" />
</template>

<style scoped>
.data {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 0;
}
</style>
